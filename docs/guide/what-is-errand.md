# What errand is

An *errand* is a trip made on someone's behalf: go there, do the thing, come back with what it
produced.

## Who it is for

You write code that computes: research, simulation, HPC, machine learning. It runs on your laptop,
on a server or two at the lab, on a national cluster, and now and then in a virtual machine.
Each place has its own way in (ssh, `module load`, `sbatch`, a container, a conda env), and you
know all of them by heart.

errand is for that work. It is not a production orchestrator (no Kubernetes, no Ansible), and it
is not a new test runner.

What it takes off your hands, from the way in to what is left running, is on the [home page](/), one
use at a time. This page says what errand is not, and how a project is laid out.

## You stay in control

The usual objection is "I do this by hand, it works, and I don't want to lose control". errand
hides nothing:

- **What runs is your command.** What follows `errand run` is what you would have typed:
  `make check`, `python train.py`, `./bench`. errand does not need to know your language.
- **You can see every step.** `-v` prints every command errand starts, including the ssh, the
  `sbatch`, the `apptainer exec` and what it hands to an agent.
- **You can get in.** `errand shell --env cluster` is a real terminal in the allocation, in the
  container, in the env.
- **Nothing is changed behind your back.** What you only name, a conda environment by its name, a
  venv by its interpreter, is used as it is and never touched. What errand builds from a declaration
  is its own, kept apart and named by that declaration; `errand setup --dry-run` shows what it would run.
- **It is all plain files.** The places are Python, in `errand-envs.py`. The records are JSON and
  logs, in `errand-outputs/`. No database, no daemon to install, no account.
- **Nothing to install over there.** errand brings itself to the other machines: one program,
  which needs nothing there.
- **Stop means stop.** Ctrl-C reaches the work wherever it runs. What errand keeps warm stops on its
  own when unused, and `errand agents stop` stops it now.

## What it is not

**Not a scheduler.** `Slurm` is a layer that asks Slurm for an allocation on your behalf; Slurm
decides who gets the nodes. errand only shares out what it was given between your own commands.

**Not a build system.** errand compiles nothing itself. When a run needs a build, it runs the
command you already build with.

**Not a replacement for your test runner.** It can run a pytest, Catch2 or cargo suite, one run
of its tool per file, in every environment, and `pytest` keeps working as before. → [Running a suite](./runners/)

**Not a judge of what compares.** Numbers from a laptop and from a cluster are not comparable, and
errand will not stop you. It records where each one came from.

## The shape of a project

Nothing is required: `errand run make` works in an empty directory. Once you want to say *where*
things run, files at the project root say it. errand reads every `errand-*.py`:

```
errand-envs.py         the places: versioned when it names no machine   ← errand init
errand-project.py      settings, what a bare `errand run` runs          ← errand init
errand-vars.py         what only this machine knows (hosts, paths): never versioned
errand-outputs/        the runs: one directory each, with what it wrote and made
```

→ [Configuration](./configuration)

## Next

[Installing](./installing) · [Quickstart](./start) · [Four environments](/tutorials/environments)
