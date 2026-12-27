# 01 — environments and machines

What one benchmark needs, and where it may run, declared in one file. The benchmark mentions neither.

```
errand-conf.py       what the work needs, what the machines allow
src/solver.py        the work; knows nothing about errand
bench_solver.py      the entries
```

## Look before you leap

```bash
cd examples/01-environments

errand envs
```

On a Mac, before anything is built:

```
  gpu              goes to lmo  Python( '3.13' ) > Gpu( share = '75%' )  ( here, Gpu( share = '75%' ) needs `gpu` … )
  local            not built    uv:local  driver=cpu  <- default
  windows          goes to lmo  Python( '3.13' ) > Cpp( 23 )  ( here, Windows is booted by QEMU, on an x86-64 machine with kvm … )

  machines, for `--on NAME`:
  gpu-box          ssh:gpu-box
  hpc              ssh:login.hpc
  hpc-gpu          ssh:login.hpc -> slurm:gpu
```

`gpu-box`, `hpc` and `hpc-gpu` do not exist on your network: put your own in their place. Where this place cannot
take an environment, errand says why, and which machine of yours would ( `goes to lmo` above: a machine of the
author's own `~/.errand/errand-conf.py` ).

Nothing has to be done about `not built`: the next run that needs that environment builds it first, and again when
its declaration changes. `errand setup` does it now and nothing else.

## Choosing what and where

```bash
errand run "bench_solver.py::*"                               # the default environment, here
errand run --env gpu --on gpu-box "bench_solver.py::*"        # an environment, on a machine
errand run --driver cpu "bench_solver.py::*"                  # by tag; every tag name is a flag
errand run --env gpu --on gpu-box nvidia-smi                  # any command, in that place
errand run --env windows --on gpu-box python src/solver.py    # in a Windows that errand boots there
```

`bench_solver.py::*` is the entries of that file; `bench_solver.py` alone would be run as a plain script.

Tags are what is said of an environment beyond its modules ( `driver = "cuda"` ). Nothing declares them in advance,
and an environment that omits a name matches any value of it.

## A matrix

`--grid=,` makes the comma a matrix. It means the same thing on an environment, on a machine, on a tag and on a
declared parameter:

```bash
errand run --grid=, bench_solver.py::solve --fp=32,64
errand run --grid=, --env local,gpu --on gpu-box bench_solver.py::solve --n=10000,100000   # 4 runs
```

Each combination gets its own record, in a directory of its own under `errand-outputs/runs/`, named after the date,
the environment, the machine and what changes. A `summary.json` above them has one row per run: that is the
comparison.

## Leaving it to run

```bash
errand run --grid=, --batch --env gpu --on hpc-gpu bench_solver.py::solve --fp=32,64
errand watch
```

`--batch` is a mode, not an environment: here it means a detached session, on a machine reached by ssh it means
started and let go, and behind Slurm it is an `sbatch`. Nothing else about the run changes — same paths, same
queue, same output.

## Notice

- **`bench_solver.py` names no machine.** Where the work runs is a property of the invocation.
- **The environment says what the work needs, not how to get it.** `Python( pip = … )` is built by uv here, and in
  an image on a cluster that has no internet; `--via image` asks for that anywhere.
- **What depends on the machine is a condition.** `errand.when( "cuda >= 13", "jax[cuda13]", otherwise = "jax" )`.
- **A card is shared when the environment says so.** A run of `gpu` takes 75 % of one; `--gpu-ram` says otherwise.
