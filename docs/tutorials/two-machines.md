# 2 · Numbers over two machines

The goal: **numbers taken here and on another machine, in a form you can still compare a month from
now.** Timings are the obvious case; an error or a residual works the same way.

This one is not an example directory: do it in a project of your own. You need an ssh host you can
reach without a password. That is all.

## The work

```python
# bench/solvers.py
import time
from errand import bench, Param
from mypkg import solve, residual

if p := bench( "cost", n      = Param( 100_000, help = "number of unknowns" ),
                       method = Param( "newton", choices = [ "newton", "lbfgs" ] ) ):
    t = time.perf_counter( )
    x = solve( n = p.n, method = p.method )
    p.results[ "seconds" ]  = time.perf_counter( ) - t
    p.results[ "residual" ] = residual( x )
```

This uses errand's own entries. What `p.results` holds is kept with the run, and gathered with the
other runs' numbers. `bench` says what the entry is for; `track`, `test` and `experiment` declare
the same way. That these are timings is said on the command line, with `-x`: the run then has the
machine to itself. → [Writing entries](/guide/declaring-work)

`mypkg` is the project's own code, under `src/`. `errand-project.py`, versioned with it, says so:

```python
# errand-project.py
import errand

errand.configure( src = [ "src" ] )          # prepended to every child's PYTHONPATH
```

## The places

```python
# errand-envs.py
import errand

errand.default_env = "here"

errand.envs[ "here" ] = errand.Env( [ errand.Uv( requirements = "requirements.txt" ) ],
                                    driver = "cpu" )

errand.envs[ "there" ] = errand.Env( [ errand.Ssh( host = errand.value( "ssh_host", "gpu-box" ),
                                                   root = errand.value( "ssh_root", "/home/me/proj" ) ),
                                       errand.Uv( requirements = "requirements.txt" ) ],
                                     driver = "cpu", remote = True )
```

`Uv` is a venv that errand makes with uv, from `requirements.txt`, on each machine.

Two things to notice:

**`Ssh` comes first**, and everything after it happens over there. The `Uv` layer is the same in
both environments: they differ by one layer, not by two configurations. → [Ssh](/guide/layers/ssh)

**The host name is not committed.** `errand.value( "ssh_host", "gpu-box" )` reads a value another
`errand-*.py` defined, with a default for whoever wrote the file:

```python
# errand-vars.py -- not tracked: add it to .gitignore. errand reads it before the other files.
ssh_host = "bigbox.lab.example"
ssh_root = "/home/me/scratch/proj"
```

::: danger If you add Slurm later, the root must be shared
A batch job runs on a compute node, and `/tmp` there is not the `/tmp` you pushed to. The run then
stops on the node, saying that the project's root must be on a file system the nodes share. A home
or a `/scratch` is the right choice from the start.
:::

## Get the places ready

```bash
errand envs                        # what is declared, and the state of each
errand setup --dry-run here,there  # what building them would run
errand setup here,there            # build them, and nothing else
errand list bench/solvers.py::cost # what errand sees in the file, in `here`
```

Without names, `errand setup` builds the default environment only. For `there`, both commands ask
the other machine: the first time, errand puts its own program there, under `~/.cache/errand`.
Nothing is installed by hand. The first build also writes `errand-envs.lock`, what uv resolved: commit
it, and both machines install the same versions.

Then run something over there:

```bash
errand run --env there python -c "import sys; print( sys.version )"
```

Everything after errand's options is a command to run in the environment. The project is pushed,
the environment prepared if needed, the command run over there and its output shown here. Add `-v`
to see the commands errand starts.

## Take the number, in both places

```bash
errand run --grid=, -x --env here,there bench/solvers.py::cost --n=100000
```

`-x` gives each run its machine to itself: another errand there, from any terminal or project,
waits for it to end. The part of `there` reads:

```text
▸ bigbox.lab.example → uv                                        ↑ 14 files · 52 kB · 640 ms
  ▸ bench/solvers.py::cost --n=100000  · there
    ↗ file:///home/me/proj/errand-outputs/runs/bench/solvers.py/cost/2026-10-02_14h22m07-there@bigbox-n=100000/
    │ PASS bench/solvers.py::cost --n=100000  · there  7.5 s · residual 3.2e-09 · seconds 7.081
```

The first line is where it runs, and what pushing the project there took. The `↗` line is the run's
own directory, here: once the run ends over there, its directory is brought back to that path.
`errand web` shows the same runs in a browser.

The comma makes a [grid](/guide/matrices): two runs, one per place, sharing one timestamp. The grid
is expanded here, so the paths to bring back are known before anything starts. Every run is
recorded here, in `errand-outputs/runs/`:

```text
errand-outputs/runs/bench/solvers.py/cost/
  2026-10-02_14h22m07-here@laptop-n=100000/
  2026-10-02_14h22m07-there@bigbox-n=100000/
  latest -> the newest of them
  summary.json
```

Each directory holds the run's `result.json`, its output, and whatever the entry wrote in
`p.out_dir`.

```bash
cat errand-outputs/runs/bench/solvers.py/cost/summary.json
```

One row per run, and each number across them. It is recomputed from the `result.json` files beside
it on every run, so it is always right. → [Results and records](/guide/output)

## Make it a sweep, and let go of it

```bash
errand run --grid=, --batch -x --env here,there bench/solvers.py::cost --n=100000,200000 --method=newton,lbfgs
```

```text
  8 runs: env = here | there
fe717041804417b9  bench/solvers.py::cost --n=100000 --method=newton  · here
  launched: errand attach fe717041804417b9 to follow it, errand status to see how it goes
55a0202e1e5fdcfd  bench/solvers.py::cost --n=100000 --method=lbfgs  · here
  launched: errand attach 55a0202e1e5fdcfd to follow it, errand status to see how it goes
…
8e01b7d45a6c9f32  bench/solvers.py::cost --n=200000 --method=lbfgs  · there
  launched on bigbox: errand attach 8e01b7d45a6c9f32 to follow it, errand status to see how it goes
```

Eight runs, and your shell back: each line is a run's id and what it is. Here, each run is held by
errand's agent on this machine; over there, by the agent on that one. They wait their turn, since
each has its machine to itself. Nothing else about the runs changes. → [Let it run](/guide/detached)

```bash
errand watch
```

```text
  this machine  fe717041  running  bench/solvers.py::cost --n=100000 --method=newton  · here
  this machine  55a0202e  waiting: room on laptop: the machine to itself (1 running)  bench/solvers.py::cost --n=100000 --method=lbfgs  · here
  bigbox.lab.example  3c9d27e1  running  bench/solvers.py::cost --n=100000 --method=newton  · there
  this machine  fe717041  ended: PASS  bench/solvers.py::cost --n=100000 --method=newton  · here
  this machine  55a0202e  running  bench/solvers.py::cost --n=100000 --method=lbfgs  · here
  …
```

A line each time a run starts, waits, or ends, until Ctrl-C. `errand watch` keeps nothing of its
own: stop it, restart it, run two.

Close the terminal and come back tomorrow: `errand status` says what still runs, on every machine
work was sent to, and what ended since. `errand attach ID` shows a run's output from the start, and
brings its directory back from over there. → [What is running](/guide/status)

## A month later

```bash
errand run --grid=, -x --env here,there bench/solvers.py::cost --n=100000
cat errand-outputs/runs/bench/solvers.py/cost/summary.json
```

Same command, new rows. The old runs are still there: only a run's own directory is cleared,
everything above it accumulates. Each run records its `date`, its `place`, its `host` and the
`commit` it was taken at, with `dirty: true` if the tree was not clean.

::: warning What errand will not decide for you
A grid that spans your laptop and a cluster partition produces numbers that are not comparable, and
errand will not stop you. It runs what you ask where you ask, and records where each number came
from. Deciding what may be compared is yours.
:::

## What you have now

- A number declared next to the code that produces it, and nowhere else.
- Two places that differ by one layer, each built from its own declaration.
- A path per run that you could have written down in advance, which is why the remote ones could be
  brought back.
- With `-x`, a queue that keeps a second terminal from spoiling the measurement.

## Next

- [3 · A cluster, a virtual machine, and what is running](./cluster-and-vm): the same over Slurm,
  plus a build in a virtual machine.
- [Sharing the machine](/guide/machine): what `-x`, `--cpus` and `--gpus` do.
- [Adopting a suite](/guide/runners/adopting): the same treatment for a pytest, Catch2 or cargo suite.
