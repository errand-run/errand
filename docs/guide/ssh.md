# Over ssh

```python
add_machine( "gpu-box", access = Ssh() )                       # `ssh gpu-box` works: nothing else to say
add_machine( "front", access = Ssh( hostname = "login.lab", user = "me", jump = "me@gate.example.org" ) )
```

```bash
errand run --env train --on gpu-box train.py
```

The project is pushed there before the command, into a [place](#where-the-runs-run) of the run's own,
and what the command wrote is brought back after it. Both go through errand's agent over there, so
that machine needs ssh, nothing else: errand sends its own program there.

The first line of a run says where it goes. While the project is pushed, its right side says so
( `↑ push → gpu-box · 3 s` ), then what the push came to: files, bytes, seconds. The pull after the
run is said while it lasts, and on a line of its own when it took more than two seconds
( `↓ pull ← gpu-box: 3 files, 48 MB, 4.1 s` ). The run's directory, here, is the one it had over
there, brought back ( [Results and records](./output#on-the-terminal) ).

## `Ssh`

```python
Ssh( hostname = None, user = None, jump = None, options = [ ], also = [ ],
     errand_outputs_directory = None, shared = None, python = "python3" )
```

| | |
|---|---|
| `hostname` | what ssh reaches: a name from your `~/.ssh/config`, or a full one. Unsaid: the machine's name |
| `user` | the login over there, when the host does not say it |
| `jump` | a gateway to go through, or a list of them in order ( `ProxyJump` ), which may be one of your machines |
| `options` | passed to ssh: a port, an identity |
| `also` | directories beside the project the work needs ( `[ "../data-model" ]` ), pushed beside it over there, as here. The [checkouts](./environments#the-packages-you-work-on) an environment takes, and what is outside the project in its `develop`, are there without saying it |
| `shared` | a machine shared with others: what errand leaves there goes sooner, and no port is kept. `None`: as the machine says ( Slurm there: shared ). See [On a shared machine](./agents#on-a-shared-machine) |
| `errand_outputs_directory` | where errand writes for the project over there: runs, builds, state. See [Where errand writes](./storage) |
| `python` | what a command's first word `python` runs over there, when its environment brings no Python |

## Nothing to install over there

errand needs nothing installed on the other machine, not even a Python:

- **Its program travels.** errand asks the machine what it is ( `uname` ), and sends it the errand
  built for that system, once per version, into its store.
- **The environment brings its own.** A first word `python` is the Python the environment has; a
  machine run as it is takes its own.

The first command to reach a machine says it, under the line of where the run goes:

```text
  ┆ errand: sending itself to gpu-box ( linux/amd64, 4.8 MB )
```

Under a scheduler, the command starts on a compute node. The node's agent is the same file, started
from the home the nodes share, or from the `store`, which must then be a directory they see too.
Everything errand made for itself is in its store, `~/.cache/errand` by default: removing that
directory undoes it.

### A name that does not change

What is sent is named by its version ( `bin/<hash>/errand` ). For what must name errand on that machine
and is not a client of it ( the command a key forces, a cron line ),
`~/.cache/errand/main/bin/errand` is a link to the one in use. The machine's agent points it at itself
when it starts: a newer errand here moves it at its next command there, an older one does not move it
back. With a `store` of its own, the link is in it. On a home shared by machines of several kinds it
is the first one's. Not on Windows.

## Where the runs run

Over there, a run runs in a **place** of its own: a copy of the sources of its launch, in errand's
store on that machine ( `~/.cache/errand/main/places/` by default ). A run that waits in the queue
reads the files it was launched with, even when other launches push meanwhile, and two runs that write
beside their sources write in two places. Where the disk can clone ( xfs, APFS ), a place is a clone;
elsewhere, a copy.

A freed place is taken again by the next push, and keeps its path: a build in it stays incremental.
`errand caches` lists the places, and `errand caches --unused DAYS` removes the free ones.

`errand-outputs` and the `cache` [zones](./sync#zones) are links from each place to directories all the
places of the project share: they stay shared, and live. The path of the sources may change from one
run to the next: a run finds it in `$ERRAND_ROOT`, a variable of an environment in `{root}`.

## Where errand keeps everything

errand keeps everything of its own on a machine in one directory, its **store**: the environments and
images it builds, the places the runs run in and their builds, the copies of data
`errand.local_path` made, the caches of the tools it runs. A home may be slow ( NFS ), small, or shared
with machines that do not see the fast disk; `store` puts it on a disk with room:

```python
add_machine( "gpu-box", access = Ssh(), store = "/data/errand" )
add_machine( "hpc", access = Ssh( hostname = "login.hpc" ), store = "/workdir/$USER/errand" )
```

`~` and `$NAME` are that machine's, read by your interactive shell there, for your account. A variable
the machine does not have is an error, and a relative path is from the home. The directory is made if
it is not there. It wins over `ERRAND_CACHE_DIR`, which a shell profile over there may set
( [Where errand writes](./storage#the-per-user-directory-cache-errand) ). Behind Slurm, it must be a
directory the compute nodes see too.

The tools errand runs keep their caches in it too, in `caches/tools/`: errand sets `XDG_CACHE_HOME`
( uv, pip, torch, Hugging Face… ), `APPTAINER_CACHEDIR` and `SINGULARITY_CACHEDIR` for them, unless
your profile over there sets them.

## One connection, kept

The first command to reach a host starts errand's **agent** there, through one ssh. This machine's
agent keeps that connection open between commands: every later command goes through it, the pushes
and pulls included, and nothing logs in again. All of them stop on their own after 15 minutes unused
( 2 on a shared machine ). What the agents start writes its output to disk over there, so a dropped
connection or a closed laptop loses nothing: [`errand attach`](./detached#close-the-laptop) follows
the work again. → [Agents and keeping warm](./agents)

## Only this command's runs come back

Over there, a run's directory is named before it starts, and said back here. Only it comes back, with
the directories asked for with `--pull` and the `back` [zones](./sync#what-gets-pushed). The rest of
the remote tree, which holds other runs from other days, stays where it is. A [grid](./matrices) is
expanded here: one run per combination, each sent over there. A finished run stays over there until
something collects it: the command you wait for, else `errand attach` or `errand status`.
→ [What comes back](./sync#what-comes-back)

## Through an interactive shell

ssh runs commands non-interactively, and so never reads the rc file that puts micromamba, cargo or
nvm on the `PATH`. errand starts its agent over there through an interactive shell ( `$SHELL -ic` ),
which reads it.

## A gateway on the way

A cluster is often reached through a gateway. `~/.ssh/config` can say so, but then the file only works
for whoever has the same entries. `user` and `jump` say it in the file itself:

```python
Ssh( hostname = "frontend", user = "me", jump = "me@gate.example.org" )
```

is `ssh -J me@gate.example.org me@frontend`. `jump` takes a list for several gateways, gone through in
order. Names are resolved from the last gateway: `frontend` may be a name only the inside knows.

## The project crosses by sync

The project is pushed by a **sync by manifest**, through errand's agent over there: only what changed
crosses ( 0.7 s when nothing did ), what a run made over there is never deleted, and what a run writes
into the copy is declared once as a zone ( `back`, `build`, `cache` ). → [Smart sync](./sync)
