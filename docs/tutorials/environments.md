# 1 · Four environments

Four places to run: here, in a container, on a GPU server over ssh, on a Slurm cluster. One file
declares them, and one benchmark names none of them.

```bash
cd examples/01-environments
```

```
errand-project.py      what the project does: where its code is
errand-envs.py         where and how things run
requirements.txt       what the local environment installs
containers/cuda.def    what the apptainer image is built from
containers/Dockerfile  the same, for docker
src/solver.py          the work; knows nothing about errand
bench_solver.py        the entries
```

::: info Most of these places do not exist on your machine
`gpu-box`, `login.hpc` and `lmo` are somebody else's machines, and the images need apptainer or
docker. `local` builds anywhere: errand fetches micromamba itself. Read the file, adapt it, and
`errand envs` tells you what is and is not built here. The file also declares a `windows`
environment, a virtual machine; [tutorial 3](./cluster-and-vm) walks through one.
:::

## Look first

```bash
errand envs
```

```text
  box              unreachable ( cannot reach gpu-box: ssh: Could not resolve hostname gpu-box: … ) ssh:gpu-box -> apptainer:cuda.sif -> vars  cuda,driver=cuda,remote
  boxed            not built    docker:errand-demo:1 -> vars  boxed,driver=cpu
  cluster          unreachable ( cannot reach login.hpc: … ) ssh:login.hpc -> slurm:gpu -> apptainer:cuda.sif -> vars  cuda,driver=cuda,fp=64,remote
  gpu              not built    apptainer:cuda.sif -> vars  cuda,driver=cuda
  local            not built    micromamba:demo -> vars  driver=cpu  <- default
  windows          unreachable ( cannot reach lmo: … ) windows on lmo  driver=msvc,remote
```

One line per environment: its name, its state, its stack from the outside in, its tags. The state
of an environment behind `Ssh` is asked of that machine, so a host that does not answer is
`unreachable`. Otherwise it is `ok`, `stale` ( its declaration changed since it was built ) or
`not built`.

You do not have to act on `stale` or `not built`. The next run that needs the environment builds it
first: a changed `requirements.txt`, a new pip spec, an edited `.def`, all the same.
`errand setup` builds the default environment now, and does nothing else; `errand setup gpu,boxed`
builds those. `errand setup --dry-run` says what it would run. `--no-setup` on a run skips the
check.

`local` is declared by its contents, so errand resolves it once and writes what it found in
`errand-envs.lock`, to commit: the next machine builds the same thing.

## The declaration

Shared pieces are shared with plain Python. A list is a list.

`errand-project.py` says what the project does. Here, only where its code is:

```python
# errand-project.py
import errand

errand.configure( src = [ "src" ] )          # prepended to every child's PYTHONPATH
```

`errand-envs.py` says where it runs:

```python
# errand-envs.py
import errand

CUDA = [
    errand.Apptainer( image  = "containers/cuda.sif",
                      recipe = "containers/cuda.def",   # what to (re)build the image from
                      flags  = [ "--nv" ],
                      pip    = [ "jax[cuda13]" ] ),     # installed INTO the container
]

FTYPE = [ errand.Vars( lambda t: { "DEMO_FTYPE": f"FP{ t.get( 'fp', '64' ) }" } ) ]
```

Then the environments, over the same pieces:

```python
# errand-envs.py, continued
errand.envs[ "local" ] = errand.Env(
     [ errand.Micromamba( "demo", python = "3.13", requirements = "requirements.txt" ) ] + FTYPE,
     driver = "cpu" )

errand.envs[ "gpu" ] = errand.Env( CUDA + FTYPE, driver = "cuda", cuda = True )

# The same idea where apptainer does not exist: a Mac, a laptop without root.
errand.envs[ "boxed" ] = errand.Env( [ errand.Docker( image = "errand-demo:1", recipe = "containers/Dockerfile" ) ] + FTYPE,
                                     driver = "cpu", boxed = True )

# A remote machine: Ssh first, then the same layers.
errand.envs[ "box" ] = errand.Env( [ errand.Ssh( host = "gpu-box", root = "/home/me/demo" ) ] + CUDA + FTYPE,
                                   driver = "cuda", cuda = True, remote = True )

# A batch system: one more layer.
errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "login.hpc", root = "/scratch/me/demo" ),
                                         errand.Slurm( partition = "gpu", gpus = 1, cpus = 16, time = "2:00:00" ) ]
                                       + CUDA + FTYPE,
                                       driver = "cuda", cuda = True, fp = "64", remote = True )
```

The first one declared, `local`, is the default. `errand.default_env = "gpu"` would say otherwise.

Read a stack from the outside in. `cluster` is: that machine, then an allocation on it, then the
container, then your command. → [Layers](/guide/layers/)

## The work names no machine

```python
# bench_solver.py
FTYPE = os.environ.get( "DEMO_FTYPE", "FP64" )

if p := bench( "solve", n = Param( 10_000, help = "number of unknowns" ),
                        method = Param( "cg", choices = [ "cg", "direct" ] ) ):
    t = time.perf_counter( )
    x = solve( n = p.n, method = p.method )
    p.results[ "seconds" ]  = time.perf_counter( ) - t
    p.results[ "residual" ] = residual( x )
    p.results[ "ftype" ]    = FTYPE          # recorded, so the rows say which is which
```

Nothing here mentions a machine, a container or a precision. Where it runs is chosen on the command
line, which is what lets one command run it in four places at once.

`bench` and `Param` are errand's own entries, which are optional: a plain script or a pytest suite
works the same way. → [Writing entries](/guide/declaring-work)

The code reads `DEMO_FTYPE` like any environment variable. The [`Vars` layer](/guide/layers/vars)
puts the value there.

## Choosing where

```bash
errand run --env gpu "bench_solver.py::*"            # by name
errand run --env gpu --fp 32 "bench_solver.py::*"    # and a tag it leaves open: FP32
errand run -t 'cuda & !remote' "bench_solver.py::*"  # by expression: gpu
errand run --env gpu nvidia-smi                      # any command, in that place
```

`bench_solver.py::*` is every entry of that file, in one run. Without the `::`, `bench_solver.py`
would run as a plain script, which is what a `train.py` wants.

Tags are the keyword arguments of `errand.Env( … )`. Nothing declares them in advance, every tag
name is a flag ( `--driver`, `--fp` ), and an environment that omits a tag matches any value of it.
→ [Tags](/guide/tags)

## Several places at once

```bash
errand run --grid=, --env local,gpu "bench_solver.py::*"
errand run --grid=, --env gpu --fp 32,64 "bench_solver.py::*"
errand run --grid=, --env local,gpu "bench_solver.py::*" --n=10000,100000  # 4 runs
errand run --driver cuda "bench_solver.py::*"        # every environment it fits: gpu, box, cluster
errand run -t 'cuda=True' "bench_solver.py::*"       # the same, by expression
```

`--grid=,` says that a comma separates values. Without it, a value is one value.
→ [Grids](/guide/matrices)

A tag picks every environment it fits, grid or not: `--driver cuda` alone is three runs. errand
says how many before it starts.

Each run gets its own directory, side by side:

```text
errand-outputs/runs/bench_solver.py/
  2026-09-24_18h04m11-local@thishost-n=10000/
  2026-09-24_18h04m11-gpu@thishost-n=10000/
  2026-09-24_18h04m11-local@thishost-n=100000/
  2026-09-24_18h04m11-gpu@thishost-n=100000/
  latest -> the newest of them
  summary.json                        <- one row per run: the comparison
```

Each holds the run's `result.json` and `output.txt`, and one directory per entry ( `solve/`,
`convergence/`, … ) with what that entry wrote. The terminal shows the path of each as it starts,
and `errand web` shows them all. The runs of one command share a stamp. `{place}` is the
environment and the machine: the same environment on two machines gives two sets of numbers, and so
does one machine with two environments. → [Results and records](/guide/output)

## Letting it run

```bash
errand run --grid=, --batch --env gpu,cluster --fp 32,64 "bench_solver.py::*"
```

```text
  3 runs: env = gpu | cluster, fp = 32 | 64
5d1c2e7a90b3f468  bench_solver.py::*  · gpu fp=32
  launched: errand attach 5d1c2e7a90b3f468 to follow it, errand status to see how it goes
a07f3b19c4e2d685  bench_solver.py::*  · gpu fp=64
  launched: errand attach a07f3b19c4e2d685 to follow it, errand status to see how it goes
e93b0c5d71a8f246  bench_solver.py::*  · cluster fp=64
  launched on login.hpc: errand attach e93b0c5d71a8f246 to follow it, errand status to see how it goes
```

Three runs, not four: `cluster` pins `fp = "64"`, so `--fp 32` does not select it. Each line is a
run's id and what it is; `errand status` lists them, `errand watch` says when each starts and ends.

`--batch` is a mode, not an environment. Here, errand's agent on this machine holds the run, and
the terminal is free. Over `Ssh`, the agent over there holds it. On `cluster` it is an `sbatch`,
which returns once the job is queued. Paths, records and output stay the same.
→ [Let it run](/guide/detached)

## What to notice

- **A tag selects, a layer acts, and a layer may read the selection.** No environment mentions `fp`
  except `cluster`, so the others cover every precision. `Vars( lambda t: … )` turns the selected
  value into what the child sees. Without it you would need a `local32` beside every `local`.
- **Saying nothing means every value; saying one means only that one.** That is why `cluster` drops
  out of `--fp 32`.
- **`Ssh` and `Slurm` are layers like the others.** No remote mode, no host file, no second config.
- **`boxed` is a container where apptainer does not exist.** The same idea as `gpu`, through
  docker, because a Mac has docker and not apptainer.
- **Requirements live in the layer that installs them.** `requirements.txt` on the micromamba
  layer, `pip = [ … ]` on the container: whichever changes is rebuilt.

## Next

[2 · Numbers over two machines](./two-machines) puts this to work on a real server.
[3 · A cluster, a virtual machine, and what is running](./cluster-and-vm) goes further: an
allocation kept warm, a build in a virtual machine, and `errand status`.
