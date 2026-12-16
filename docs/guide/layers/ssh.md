# Ssh: running elsewhere

```python
Ssh( host, python = "python3", options = [ ], also = [ ],
     errand_outputs_directory = None, user = None, jump = None, shared = None )
```

Everything after it runs on `host`. The project is pushed there before the command, into a
[place](#where-the-runs-run) of the run's own, and what the command wrote is brought back after it.
Both go through errand's agent over there, so that machine needs ssh, nothing else: errand sends
its own program there.

```python
# errand-conf.py
import errand

errand.envs[ "box" ] = errand.Env( [ errand.Ssh( host = "gpu-box" ),
                                     errand.Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def" ) ] )
```

```bash
errand run --env box train.py
```

```text
▸ gpu-box → apptainer:cuda.sif                                  ↑ 214 files · 3.1 MB · 2.4 s
  ▸ train.py
    ↗ file:///home/me/proj/errand-outputs/runs/train.py/2026-11-30_14h02m11-box@gpu-box/
    │ epoch 1  loss 0.41
    │ PASS train.py  12 min
```

The first line says where the run goes. While the project is pushed, its right side says so
( `↑ push → gpu-box · 3 s` ), then what the push came to: files, bytes, seconds. The pull after
the run is said while it lasts, and on a line of its own when it took more than two seconds
( `↓ pull ← gpu-box: 3 files, 48 MB, 4.1 s` ). The run's directory, here, is the one it had over
there, brought back ( [Results and records](../output#on-the-terminal) ).

It **must be the first layer**: `errand.Env()` refuses a stack where it is not.

| | |
|---|---|
| `host` | what ssh reaches: a name from your `~/.ssh/config`, or `user@host` |
| `python` | what a command's first word `python` runs over there, when no later layer chooses the interpreter ( [below](#nothing-to-install-over-there) ) |
| `options` | passed to ssh: a port, an identity |
| `user` | the login over there, when `host` does not say it ( `User` in `~/.ssh/config` ) |
| `jump` | a gateway to go through, or a list of them in order ( `ProxyJump` in `~/.ssh/config` ): `"me@gate.example.org"`. See [below](#a-gateway-on-the-way) |
| `also` | directories beside the project the work needs ( `[ "../data-model" ]` ), pushed beside it over there, as here. The [checkouts](../environments#the-packages-you-work-on) an environment takes, and what is outside the project in its `develop`, are there without saying it |
| `shared` | a machine shared with others: what errand leaves there goes sooner, and no port is kept. `None`: as the machine says ( Slurm there: shared ). See [On a shared machine](../agents#on-a-shared-machine) |
| `errand_outputs_directory` | where errand writes for the project over there: runs, builds, state. Say `/scratch/me/proj-out`; each place then holds a symlink `errand-outputs` to it. See [Where errand writes](../storage) |

## Nothing to install over there

errand needs nothing installed on the other machine, not even a Python:

- **Its program travels.** errand asks the machine what it is ( `uname` ), and sends it the errand
  built for that system, once per version, into `~/.cache/errand/main/bin/<hash>/errand`. The errand
  that answers is the one that asked.
- **A command's Python is the machine's.** When a later layer chooses the interpreter ( `Venv`,
  `Uv`, `Micromamba`, a container ), that one. Otherwise a first word `python` is the first of the
  `python` named here, `python`, `python3` that the machine has, after `Module`, `Nix` or `Vars`.
  errand itself runs on none.

The first command to reach a machine says it, under the line of where the run goes:

```text
▸ gpu-box → apptainer:cuda.sif                                  ↑ 214 files · 3.1 MB · 2.4 s
  ┆ errand: sending itself to gpu-box ( linux/amd64, 4.8 MB )
```

Under a scheduler, the command starts on a compute node. The node's agent is the same file, started
from the home the nodes share, or from the `store` below, which must then be a directory they see too.

Everything errand made for itself is in its store, `~/.cache/errand` by default ( `main/`, the errand in use, and an
instance's beside it ): removing that directory undoes it.

### Under a name that does not change

What is sent is named by its version ( `bin/<hash>/errand` ). For what must name errand on that machine and is not a client
of it -- the command a key forces, a cron line --, `~/.cache/errand/main/bin/errand` is a link to the one in use ( `main`,
the errand in use; another instance has its own, `~/.cache/errand/try/bin/errand` ). The machine's
agent points it at itself when it starts: a newer errand here moves it at its next command there, an older one does not move it
back, and the copy it leads to is never tidied away. With a `store` of its own, the link is in it, and the line says
so: `ERRAND_CACHE_DIR=/workdir/me/errand /workdir/me/errand/main/bin/errand …`. On a home shared by machines of several kinds
( amd64, arm64 ) it is the first one's. Not on Windows.

## Where the runs run

Over there, a run runs in a **place** of its own: a copy of the sources of its launch, in errand's store on that machine
( `~/.cache/errand/main/places/` by default ). A run that waits in the queue reads the files it was launched with, even when
other launches push meanwhile, and two runs that write beside their sources write in two places. Where the disk can clone
( xfs, APFS ), a place is a clone; elsewhere, a copy. What `also` pushes is laid out beside the project in the place, as here.

A freed place is taken again by the next push, and keeps its path: a build in it stays incremental. A free place is kept:
`errand caches` lists the places, and `errand caches --unused DAYS` removes the free ones.

`errand-outputs` and the `cache` [zones](../sync#zones) are links from each place to directories all the places of the
project share: they stay shared, and live.

The path of the sources over there is the place's, and may change from one run to the next. A run finds it in
`$ERRAND_ROOT`, a [`Vars`](./vars) in `{root}`. → [Smart sync](../sync#how-the-project-crosses)

## Where errand keeps everything

errand keeps everything of its own on a machine in one directory, its **store**: the environments and images it builds,
the places the runs run in and their builds, the copies of data `errand.local_path` made, the caches of the tools it runs.
By default it is `~/.cache/errand`. A home may be slow ( NFS ), small, or shared with machines that do not see the fast
disk; a [`Store`](#the-store-layer) layer after the `Ssh` puts it on a disk with room:

```python
[ errand.Ssh( host = "cluster" ), errand.Store( "$WORK/errand" ) ]        # a cluster's work disk
[ errand.Ssh( host = "gpu-box" ), errand.Store( "/data/errand" ) ]        # a workstation's data disk
[ errand.Ssh( host = "hpc" ), errand.Store( "/workdir/$USER/errand" ) ]   # whoever runs it
```

`~` and `$NAME` are that machine's, read by your interactive shell there, for your account: a project shared by several
people writes `$USER` rather than a login. A variable the machine does not have is an error, and a relative path is from the
home. The directory is made if it is not there. It wins over `ERRAND_CACHE_DIR`, which a shell profile over there may set
( [Where errand writes](../storage#the-per-user-directory-cache-errand) ). Under `Slurm`, it must be a directory the compute
nodes see too.

Write it once, in a list the environments of that machine share ( `LMO = [ errand.Ssh( … ), errand.Store( … ) ]`, then
`errand.Env( [ *LMO, … ] )` ): two environments, or two projects, that give one machine two stores build everything twice.

### The Store layer

```python
Store( first, *more, fast = False, purged = False, max = None )
StoreDir( path, fast = False, purged = False, max = None )
```

It applies to the machine the layers before it reach: after an `Ssh`, that machine, and the nodes a `Slurm` placed after
it submits to. Each argument is a `StoreDir`, and a plain path is one with no quality. Here, the store is
`errand.local_store` ( [Where errand writes](../storage) ), not a layer. A store of several directories, by their
qualities ( `fast`, `purged`, `max` ), comes later ( ADR 0050 ): one for now.

`Ssh( store = … )` is gone: errand refuses it and says the layer to write.

The tools errand runs keep their caches in it too, in `caches/tools/`: errand sets `XDG_CACHE_HOME` ( uv, pip, torch,
Hugging Face… ), `APPTAINER_CACHEDIR` and `SINGULARITY_CACHEDIR` for them, unless your profile over there sets them.

## One connection, kept

The first command to reach a host starts errand's **agent** there, through one ssh. This machine's
agent keeps that connection open between commands: every later command goes through it, the pushes
and pulls included, and nothing logs in again. A container gets an agent of its own inside it, so
that it is entered once, not once per command; a venv or a micromamba environment needs none. All
of them stop on their own after 15 minutes unused ( 2 on a shared machine ).

What the agents start writes its output to disk over there, so a dropped connection or a closed
laptop loses nothing: [`errand attach`](../detached#close-the-laptop) follows the work again.

→ [Agents and keeping warm](../agents)

## Only this command's runs come back

Over there, a run's directory is named before it starts, and said back here. Only it comes back,
with the directories asked for with `--pull` and the `back` [zones](/guide/sync#what-gets-pushed).
The rest of the remote tree, which holds other runs from other days, stays where it is.

A [grid](../matrices) is expanded here: one run per combination, each sent over there.

## Through an interactive shell

ssh runs commands non-interactively, and so never reads the rc file that puts micromamba, cargo or
nvm on the `PATH`. errand starts its agent over there through an interactive shell ( `$SHELL -ic` ),
which reads it. That is the difference between `micromamba run -n myenv` working over there and not.

## options go to ssh

```python
Ssh( host = "gpu-box",
     options = [ "-p", "2222", "-i", "~/.ssh/bench", "-J", "jump.example" ] )
```

A port, a jump host, a `StrictHostKeyChecking` you have decided about. They reach the agent over
there, which every push and pull goes through: nothing else logs in.

## A gateway on the way

A cluster is often reached through a gateway. `~/.ssh/config` can say so, but then an environment
file only works for whoever has the same entries. `user` and `jump` say it in the file itself:

```python
Ssh( host = "frontend", user = "me", jump = "me@gate.example.org" )
```

is `ssh -J me@gate.example.org me@frontend`. `jump` takes a list for several gateways, gone through in
order. Names are resolved from the last gateway: `frontend` may be a name only the inside knows.

## The project crosses by sync

The project is pushed by a **sync by manifest**, through errand's agent over there: only what changed
crosses ( 0.7 s when nothing did ), what a run made over there is never deleted, and what a run writes
into the copy is declared once as a zone ( `back`, `build`, `cache` ). → [Smart sync](../sync)

## Building over there

An [image is built where it is used](../upkeep#where-an-image-gets-built): the recipe is a file
here, it is copied over, and `apptainer build` runs on that host with `fakeroot` and `scratch` as
declared. Where that host has no internet, `build_on = "builder"` ( the name of an environment on a machine
that has some ) builds it there, and copies the image over ( see [Apptainer](./containers#a-cluster-without-internet) ).

## Adding an allocation

[`Slurm`](./slurm) goes between the machine and the container, in the order you would say it: that
machine, an allocation on it, the container inside it.

```python
# errand-conf.py
errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "login.hpc" ),
                                         errand.Slurm( time = "2:00:00" ),
                                         errand.Apptainer( image = "containers/cuda.sif" ) ] )
```

## Results are pulled, not pushed

A finished remote run stays over there until something collects it: the command you wait for, as its
last step, else `errand attach` or `errand status`. → [What comes back](../sync#what-comes-back)

## What only this machine can supply

A host name you can reach, a partition you may submit to: none of it can be committed, none of it
can be invented. It goes in your own file, `~/.errand/errand-conf.py`, read first, and the project's
asks for it with `errand.value`, which takes a default:

```python
# ~/.errand/errand-conf.py
ssh_host  = "gpu-box"
ssh_store = "/data/errand"   # or None
```

```python
# errand-conf.py of the project
import errand

store = errand.value( "ssh_store", None )
errand.envs[ "box" ] = errand.Env( [ errand.Ssh( host = errand.value( "ssh_host", "gpu-box" ) ),
                                     *( [ errand.Store( store ) ] if store else [ ] ) ] )
```

See [What only this machine can supply](../configuration#what-only-this-machine-can-supply).
