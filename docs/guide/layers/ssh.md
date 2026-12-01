# Ssh: running elsewhere

```python
Ssh( host, root = None, python = "python3", options = [ ], also = [ ],
     errand_outputs_directory = None, cache = None, user = None, jump = None, shared = None )
```

Everything after it runs on `host`. The project is pushed there before the command, and what the
command wrote is brought back after it. Both go through errand's agent over there, so that
machine needs ssh, nothing else: errand sends its own program there.

```python
# errand-envs.py
import errand

errand.envs[ "box" ] = errand.Env( [ errand.Ssh( host = "gpu-box", root = "/home/me/proj" ),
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
| `root` | where the project goes over there. Default: the same path as here |
| `python` | what a command's first word `python` runs over there, when no later layer chooses the interpreter ( [below](#nothing-to-install-over-there) ) |
| `options` | passed to ssh: a port, an identity |
| `user` | the login over there, when `host` does not say it ( `User` in `~/.ssh/config` ) |
| `jump` | a gateway to go through, or a list of them in order ( `ProxyJump` in `~/.ssh/config` ): `"me@gate.example.org"`. See [below](#a-gateway-on-the-way) |
| `also` | sibling checkouts the work needs ( `[ "../loom" ]` ), pushed to the same relative place over there |
| `cache` | where errand keeps what is its own over there ( its program, its agent, what it downloads ), in place of `~/.cache/errand`: `"/workdir/me/errand"`, `"$SCRATCH/errand"`. See [below](#where-errand-keeps-its-own) |
| `shared` | a machine shared with others: what errand leaves there goes sooner, and no port is kept. `None`: as the machine says ( Slurm there: shared ). See [On a shared machine](../agents#on-a-shared-machine) |
| `errand_outputs_directory` | where errand writes for the project over there: runs, builds, state. Say `/scratch/me/proj-out`; the project's copy then holds a symlink `errand-outputs` to it. See [Where errand writes](../storage) |

## Nothing to install over there

errand needs nothing installed on the other machine, not even a Python:

- **Its program travels.** errand asks the machine what it is ( `uname` ), and sends it the errand
  built for that system, once per version, into `~/.cache/errand/main/bin/<hash>/errand`. The errand
  that answers is the one that asked.
- **A command's Python is the place's.** When a later layer chooses the interpreter ( `Venv`,
  `Uv`, `Micromamba`, a container ), that one. Otherwise a first word `python` is the first of the
  `python` named here, `python`, `python3` that the place has, after `Module`, `Nix` or `Vars`.
  errand itself runs on none.

The first command to reach a machine says it, under the line of where the run goes:

```text
▸ gpu-box → apptainer:cuda.sif                                  ↑ 214 files · 3.1 MB · 2.4 s
  ┆ errand: sending itself to gpu-box ( linux/amd64, 4.8 MB )
```

Under a scheduler, the command starts on a compute node. The node's agent is the same file, started
from the home the nodes share, or from the `cache` below, which must then be a directory they see too.

Everything errand made for itself is in `~/.cache/errand` ( `main/`, the errand in use, and an instance's beside it ):
removing that directory undoes it.

### Under a name that does not change

What is sent is named by its version ( `bin/<hash>/errand` ). For what must name errand on that machine and is not a client
of it -- the command a key forces, a cron line --, `~/.cache/errand/main/bin/errand` is a link to the one in use ( `main`,
the errand in use; another instance has its own, `~/.cache/errand/try/bin/errand` ). The machine's
agent points it at itself when it starts: a newer errand here moves it at its next command there, an older one does not move it
back, and the copy it leads to is never tidied away. With a `cache` of the place's own, the link is in it, and the line says
so: `ERRAND_CACHE_DIR=/workdir/me/errand /workdir/me/errand/main/bin/errand …`. On a home shared by machines of several kinds
( amd64, arm64 ) it is the first one's. Not on Windows.

### Where errand keeps its own

A home may be slow ( NFS ), or shared with machines that do not see the fast disk. A place says where
errand keeps what is its own there, for that place alone:

```python
errand.Ssh( host = "cluster", root = "/workdir/me/proj", cache = "/workdir/me/errand" )
```

`~` and `$NAME` are that machine's ( `cache = "$SCRATCH/errand"` ), read by your interactive shell there;
a variable it does not have is an error, and a relative path is from the home. The directory is made
if it is not there. It wins over `ERRAND_CACHE_DIR`, which a shell profile over there may set
( [Where errand writes](../storage#the-per-user-directory-cache-errand) ). Under `Slurm`, it must be a
directory the compute nodes see too.

Two `cache` on one machine are two places: each has its agent, and `errand status` lists both. The
machine's queue is one all the same.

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
Ssh( host = "gpu-box", root = "/home/me/proj",
     options = [ "-p", "2222", "-i", "~/.ssh/bench", "-J", "jump.example" ] )
```

A port, a jump host, a `StrictHostKeyChecking` you have decided about. They reach the agent over
there, which every push and pull goes through: nothing else logs in.

## A gateway on the way

A cluster is often reached through a gateway. `~/.ssh/config` can say so, but then an environment
file only works for whoever has the same entries. `user` and `jump` say it in the file itself:

```python
Ssh( host = "frontend", user = "me", jump = "me@gate.example.org", root = "/home/me/proj" )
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
# errand-envs.py
errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "login.hpc", root = "/home/me/proj" ),
                                         errand.Slurm( time = "2:00:00" ),
                                         errand.Apptainer( image = "containers/cuda.sif" ) ] )
```

## Results are pulled, not pushed

A finished remote run stays over there until something collects it: the command you wait for, as its
last step, else `errand attach` or `errand status`. → [What comes back](../sync#what-comes-back)

## What only this machine can supply

A host name you can reach, a partition you may submit to: none of it can be committed, none of it
can be invented. It goes in an untracked `errand-vars.py`, read first, and the files read after it
ask for it with `errand.value`, which takes a default:

```python
# errand-vars.py -- not tracked
ssh_host = "gpu-box"
ssh_root = "/home/me/proj"
```

```python
# errand-envs.py
import errand

errand.envs[ "box" ] = errand.Env( [ errand.Ssh( host = errand.value( "ssh_host", "gpu-box" ),
                                                 root = errand.value( "ssh_root", "/home/me/proj" ) ) ] )
```

See [What only this machine can supply](../configuration#what-only-this-machine-can-supply).
