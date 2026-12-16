# Environments

An environment is a name for a place to run: a stack of **layers**, read outside in, that takes a
command from "run this" to the process that actually runs it.

```python
# errand-envs.py
import errand

errand.envs[ "local" ] = errand.Env( [ errand.Micromamba( "myenv", python = "3.13", requirements = "requirements.txt" ) ] )

errand.envs[ "gpu" ] = errand.Env( [ errand.Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def",
                                                       pip = [ "jax[cuda13]" ] ) ] )

errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "login.hpc" ), errand.Store( "$WORK/errand" ),
                                         errand.Slurm( partition = "gpu", gpus = 1, time = "2:00:00" ),
                                         errand.Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def",
                                                           pip = [ "jax[cuda13]" ] ) ] )
```

```bash
errand run --env cluster python train.py
```

<Term scene="stack" caption="The cluster environment above, crossed by one run." />

`cluster` reads as *that machine*, then *an allocation on it*, then *the container*, then your
command. There is no separate remote mode, no host file, no second configuration: `Ssh` and `Slurm`
are layers like the others.

Nothing here is hidden from you. The stack is the list of things you would have typed: an ssh, an
`sbatch`, an `apptainer exec`. `errand run -v` prints the command a run starts, as its layers wrapped it
( [When something breaks](./upkeep#when-something-breaks) ), and `errand shell --env cluster` drops
you into the same place to look around.

## Where they are declared

Environments go in the project's `errand-*.py` files, at its root, conventionally
**`errand-envs.py`**. That file can be committed as long as it names no machine. What only this
machine knows — a host name, a scratch path — goes in an untracked **`errand-vars.py`**, read first,
and the other files ask for it with `errand.value`:

```python
# errand-vars.py -- not tracked
cluster_host = "login.hpc"
```

```python
# errand-envs.py -- tracked
errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = errand.value( "cluster_host", "login.hpc" ) ), … ] )
```

See [What only this machine can supply](./configuration#what-only-this-machine-can-supply).

## With nothing declared

Where no environment is declared, the project's own files say it: the nearest `uv.lock`, `environment.yml`, `pyproject.toml` or
`requirements.txt` above the directory you are in. errand builds that environment once, here or on the machine you name:

```bash
cd ~/code/waves                              # a pyproject.toml, no errand-*.py
errand run 'tests/**::*'                     # in the environment `waves`: its dependencies, and its extras and groups dev, test, tests
errand run --on lmo python train.py          # the same on a machine: `lmo-waves`
errand run --env local python train.py       # this machine as it is
```

`errand envs` shows it, and the file it comes from. Below a directory that declares environments, the project's own file is
nearer and wins, unless the default environment there already installs the project ( `develop` ). A project chooses in its
`pyproject.toml`:

```toml
[tool.errand]
env = "gpu"        # a declared environment, or "local"
```

What it resolved to is written beside the file, in `errand-envs.lock` ( a `uv.lock` is used as it is ).
[ADR 0054](/adr/0054-the-project-s-own-files-say-its-environment).

## The layers

Each layer has its page under [Layers](./layers/):

- reaching a machine: [`Ssh`](./layers/ssh), [`Slurm`](./layers/slurm), [`Windows`](./layers/windows),
  [`WindowsBox`](./layers/windows-box);
- what runs there: [`Apptainer`, `Docker`, `Podman`](./layers/containers),
  [`Micromamba`, `Conda`](./layers/micromamba), [`Venv`, `Uv`](./layers/venv),
  [`Nix`, `Guix`](./layers/nix-guix), [`Module`](./layers/module);
- around the command: [`Vars`](./layers/vars), [`Mpi`](./layers/mpi), [`Preload`](./layers/preload);
- and [`Missing`](./layers/missing), for a place this machine cannot reach.

## Looking at them

```bash
errand envs
```

```text
  boxed            not built    docker:errand-demo:1
  cluster          ok           ssh:login.hpc -> slurm:gpu -> apptainer:cuda.sif
  gpu              stale        apptainer:cuda.sif
  local            ok           micromamba:myenv  <- default
```

One line per environment, by name: its state, its stack, then its [tags](./tags) when it has some,
and `<- default` on the one `errand.default_env` names.

`stale` and `not built` need no action from you: the next command that uses the environment builds
it first. The state of an environment on another machine is asked of that machine; `unreachable`
says why it could not be. See [Keeping environments current](./upkeep).

## Choosing one

```bash
errand run --env gpu python train.py             # by name
errand run --grid=, --env local,gpu python train.py   # several: one run in each
errand run python train.py                       # the default
```

With no `--env`, `errand.default_env = "name"` decides; without it, the first environment the
project declared ( never one a [package provides](#environments-a-package-provides) ); with no
environment at all, this machine as it is: a `.py` runs on the `python` of its `PATH`.
[Several runs: grids](./matrices) covers `--grid`. Environments can also carry tags and be chosen by them: see
[Choosing among environments (tags)](./tags).

## Share pieces with plain Python

Project files are ordinary Python, and a stack is an ordinary list:

```python
# errand-envs.py
import errand

CUDA = [ errand.Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def",
                           flags = [ "--nvccli" ], pip = [ "jax[cuda13]" ] ) ]

errand.envs[ "gpu" ]     = errand.Env( CUDA )
errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "gpu-box" ) ] + CUDA )
```

`cluster` is `gpu` with a machine in front of it. The file says so, and the two cannot drift apart.

## Machines

Where work runs is written once, for whoever uses the machine, in an `errand-machines.py` in your configuration directory
( `~/.config/errand`, or `$ERRAND_CONFIG_DIR` ) or in any directory above the project, the nearest saying last:

```python
# ~/.config/errand/errand-machines.py
import errand

errand.machines[ "lmo" ] = [ errand.Ssh( host = "lmo" ), errand.Store( "/data/errand" ) ]
errand.machines[ "jz" ]  = [ errand.Ssh( host = "jean-zay" ), errand.Store( "$WORK/errand" ), errand.Slurm( partition = "gpu_p6" ) ]
```

A machine is how it is reached: an `Ssh` first, then a `Store`, a `Slurm`, a `Module`. What runs there is an environment's,
and a machine refuses a `Micromamba` or an image. Then the environment of the project, which does not say where it runs, goes
there:

```bash
errand run --env gpu --on lmo python train.py       # the machine's layers, then gpu's: the environment lmo-gpu
errand run --on lmo,jz --grid=, python train.py     # the default environment, on each
errand envs                                          # lists the machines too; `errand envs --on lmo` what is on it
```

The pair is named `<machine>-<env>`; an environment the project declared under that name is used as written. Only
`errand-machines.py` is read from above: the environments of a directory above are not merged into the projects below it, and a
directory with only that file is not a project. In a project's own files `errand.machines[ "lmo" ]` is there to build on:
`[ *errand.machines[ "lmo" ], errand.Micromamba( … ) ]`. [ADR 0052](/adr/0052-a-machine-is-declared-once-an-environment-runs-on-it).

## What goes where

**Requirements belong to the layer that installs them**: a `requirements.txt` for the conda
environment, a `pip` list for the container. That layer is what gets rebuilt when they change.

**Tags are keyword arguments of `Env`**, because they describe the environment as a whole, not one
layer of it.

## Preparing, then running

What a target means is for the place to say: a binary built over there exists only over there, and a
file that imports torch can only be read where torch is. So the machine you type on only chooses the
environments and hands the command over as typed. **Resolving the target, building, and expanding
the grid happen in the environment**, and a typo is reported from there.

That is a **preparation phase**, which writes a *plan* — what will run, what it asks of the machine,
the directories it will write — before a **run phase** runs it. The plan is what the results are
fetched back by, what [`errand status`](./status) reads, and what an allocation is sized from.

The preparation goes through the environment's layers, unless `prepare =` gives it its own. To
prepare in one allocation ( CPUs to compile ) and run in another ( a GPU ), write both lists, and
copy what they share:

```python
# errand-envs.py
login = [ errand.Ssh( host = "login.hpc" ), errand.Store( "$WORK/errand" ) ]
image = errand.Apptainer( image = "containers/cuda.sif" )   # both phases: same compiler, same libraries

errand.envs[ "cluster" ] = errand.Env(
    [ *login, errand.Slurm( partition = "gpu", gpus = 1, time = "2:00:00" ), image ],
    prepare = [ *login, errand.Slurm( cpus = 16, time = "0:30:00" ), image ],
)
```

At most one scheduler per list, and errand checks it.

The preparation can also be on **another machine**: a build server, or here when the run is over
there. Its list starts with its own `Ssh`, or none:

```python
errand.envs[ "gpu" ] = errand.Env(
    [ errand.Ssh( host = "gpu-box" ), errand.Apptainer( image = "cuda.sif" ) ],
    prepare = [ errand.Ssh( host = "build-box" ), errand.Apptainer( image = "cuda.sif" ) ],
)
```

- Each machine is set up with its own list: `errand setup` builds what each one declares, where it
  is used.
- The preparation compiles on its machine, into its build directory ( `errand build-dir` prints
  it ), which is then **carried** to the copy that runs, through here: the two machines need not
  reach each other. Only what changed crosses, and dates are kept.
- What runs there must be able to run what was built: the same image in both lists is the simplest
  way to make sure of it. A build tool that records absolute paths ( cargo ) may build again when
  run elsewhere; a binary ( Catch2 ) just runs. With a single `Slurm`, the
allocation is [held warm](./layers/slurm#held-warm-keep-alive) and the preparation and the run go
into the same job. With `keep_alive = 0`, the preparation is one task and the run a job of its own,
sized from the plan. When no layer is a scheduler, preparing and running are one pass, one process.

## Tools an environment names

What a runner starts has a name that depends on the place: `python3` here, `python` there, a cmake
that is not the system's. An environment says it once:

```python
errand.envs[ "old" ] = errand.Env( [ errand.Ssh( host = "old-box" ) ],
                                   tools = { "python": "python3.9", "cmake": "/opt/cmake/bin/cmake" } )
```

- The runners start what is named: the pytest runner and a `.py` target run on `tools[ "python" ]`,
  the cargo runner on `tools[ "cargo" ]`.
- A target whose first word is a named tool runs as named: `errand run --env old cmake --version`.
- A build line writes it in braces: `build = "{cmake} --build {build_dir}"`.

Without `tools`, `python` is the one the layers choose, else the `python` of the place's `PATH`, and
anything else is looked for on its `PATH` under its usual names.

## Environments a package provides

A library can declare environments for the projects that use it, so they have nothing to write. A
provider is a function taking the project root, which fills `errand.envs` as a project file does:

```python
# mylib/errand_envs.py
import errand

def provide( root ):
    errand.envs[ "mylib-linux" ] = errand.Env( [ errand.Apptainer( image = "mylib.sif", recipe = "…" ) ] )
```

An installed package declares it under the entry point group `errand.envs`:

```toml
[project.entry-points."errand.envs"]
mylib = "mylib.errand_envs:provide"
```

`ERRAND_PROVIDERS=mylib.errand_envs:provide` names one ( several, separated by commas ) of a package that is on the path without being
installed. A provider answers the paths of the files it read: errand reads the project again when one changes.

- A provider that finds no way to an environment from this machine declares it anyway, as a
  [`Missing`](./layers/missing) that says what to write where.
- A layer must be complete where it is written: an `Apptainer` with neither `image` nor `recipe`, a
  `Micromamba` with neither a `name` nor contents, is an error of the file that declares it.
- Providers run after `errand-vars.py`, so they can read `errand.value`, and before the project's
  other files, which have the last word: they can redefine an environment, or change it in place
  ( `errand.envs[ "mylib-linux" ].stack.append( … )` ).
- They run only for a project, a directory with an `errand-*.py` ( or `--root DIR` with
  `ERRAND_PROVIDERS` set ): elsewhere no Python is read. A provider that fails is reported and skipped.

## Next

[Keeping environments current](./upkeep): how an environment gets built, and what errand will not
touch.
