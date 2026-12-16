# Where errand writes

errand writes in three kinds of directories, on every machine it works on:

| where | what | size |
|---|---|---|
| **per project**: in errand's store here, `projects/<project>/` ( over there, shared by the project's places ); never in the sources | every run's record, what was built, errand's bookkeeping | grows with use |
| **per user**: errand's store, `~/.cache/errand/`, or `errand.local_store` here, or a [`Store`](./layers/ssh#the-store-layer) layer after an `Ssh` | errand's program and its Python library, one per version; the agents and the runs they hold; warm allocations and virtual machines; the machines work was sent to; the environments and images no declaration puts elsewhere; the places the runs run in; the tools' caches | about 10 MB per version of errand, plus those environments, places and caches |
| **per machine**: `errand-queue-<uid>-<host>/` in `$XDG_RUNTIME_DIR`, else the temporary directory | the claims of [machine sharing](./machine) | a few files |

Then come the environments your layers build: a micromamba environment, a venv, a container
image. They go where the declaration says, and each layer has a parameter to choose that.

What grows is yours to put where there is room, in an `errand-conf.py`: errand's store here with
`errand.local_store`, over there with a `Store` layer. Besides the environments, the places and
the tools' caches, the store holds little but what is live, and that cleans itself up: each agent
removes, at its start and every hour, what nothing used for a week.

## The project: in the store

What errand writes for a project is in the store of the machine, by project, never in the tree of its sources
( ADR 0050 ): you browse the runs with [`errand web`](./web), and `errand runs path` says where they are.

```text
<store>/main/projects/<project>/      the project's root from the home, its directories joined by --: Projects--errand
  root        the project's root, which the name stands for
  runs/       the record of every run, and what it wrote with -o
  caches/     the caches of the libraries the runs use, one directory each ( $ERRAND_CACHES ),
              and the build directories errand gives ( build/<env>/ )
  builds/     the records of what was set up, and the images of the virtual machines errand boots
  state/      errand's bookkeeping: what the project declares, what was pushed where
```

What each holds is in [Results and records](./output).

Here, it follows the store: `errand.local_store = errand.Store( "/Volumes/Data/errand" )` in an `errand-conf.py` ( a path
alone says the same ) puts it, and everything errand writes for the project's runs, on that disk. `~` and `$NAME` are read
here. Unsaid, it is `~/.cache/errand`.

```bash
errand runs path                     # the project's tree of runs
errand runs path bench.py/latest     # a path in it
errand runs path 3f2a                # a run errand still knows, by its id
```

A file you want in the tree comes there on purpose: `--pull DIR`, or a `back` zone. An `errand-outputs/` a project had
before ADR 0050 stays where it is, read by nothing new: remove it when you no longer need it.
`configure( outputs_directory = … )` is gone.

Over there, `Ssh( errand_outputs_directory = … )` puts what the project's places share elsewhere ( `"/scratch/me/proj-out"` ):
each place holds a symlink `errand-outputs` to it.

The virtual machines' images can go somewhere else on their own, with
`errand.project( builds_directory = … )`: another disk, or a directory several projects share, so
that they share one image. It is the same path on every machine, so an absolute path must exist on
each of them.

## Over Ssh: a place per run

Over there, a run runs in a [place](./layers/ssh#where-the-runs-run) of its own: a copy of the sources
of its launch, in errand's store on that machine. `errand-outputs/` ( unless `errand_outputs_directory`
says otherwise ) and the `cache` zones are shared by the places of the project; the build directory is
one per place. The store is in the home by default. On a cluster, you will want it on a work or scratch
disk, and on a workstation, on its data disk:

```python
[ errand.Ssh( host = "cluster" ), errand.Store( "$WORK/errand" ) ]
[ errand.Ssh( host = "gpu-box" ), errand.Store( "/data/errand" ) ]
```

## Environments

Each layer that builds something says where it goes:

| layer | parameter | default |
|---|---|---|
| [`Micromamba`](./layers/micromamba), only named | `root_prefix`: where your environment is | `$MAMBA_ROOT_PREFIX`, else `~/.mamba` or `~/micromamba` |
| [`Uv`](./layers/venv), [`Micromamba`](./layers/micromamba) | the `Store` after the `Ssh` | `~/.cache/errand/main/envs/`, shared by the projects |
| [`Venv`](./layers/venv) | `python`: yours, errand builds nothing | — |
| [`Apptainer`](./layers/containers) | `image`: relative to the project, or absolute | without one, errand's cache: `~/.cache/errand/main/images/` |
| [`Apptainer`](./layers/containers) | `scratch`: where the build unpacks and downloads | `/tmp`, and the tools' caches of errand's store ( `caches/tools/apptainer` ) |
| [`Windows`](./layers/windows) | the installed image: the `Store` after the `Ssh`; its data disk: `builds_directory` | `~/.cache/errand/main/windows/`; the project's `builds/windows/` in the store |

## The per-user directory: `~/.cache/errand/`

It holds one directory per errand of yours on the machine, an **instance**: `main/`, the one in use, and others you make to
try a build ( `ERRAND_INSTANCE`, below ). Each has its stable name in it: `main/bin/errand`, the name a restricted key forces.

```text
~/.cache/errand/main/
  bin/               the programs, one directory per version, and `errand`, a link to the one in use
  binding/           errand's Python library, one directory per version: what a run imports as `errand`
  place/<host>/      the agents of this machine, one per version: socket, lock, log, and jobs/<id>/,
                     what each holds
  runs/              a note per run started from this machine, until it was followed to its end
  machines/          the machines this one sent work to: where `errand status` looks
  hosts/             what each machine reached is: its system, its home, errand's directory there
  history.jsonl      a line per run that ended here or came back here
  allocations/       the Slurm allocations kept warm, on a cluster
  vm/  windows/      the virtual machines booted from here, and their installed images
  envs/  images/     the environments and container images no declaration puts elsewhere
  micromamba/  uv/   the tools errand fetched to make them
  places/            the places the runs run in, one directory per project
  copies/  copied/   the copies of projects this machine holds ( each has its own id, `.errand-copy.id` ),
                     and those it made on other machines
  caches/            where the runs' library caches are, for `errand caches`
  held/data/         the copies `errand.local_path` made of data at an address, by hash: removed by hand only
  page/              `errand web`: its lock, its log, its token
  serving/ leases/ svc-envs/  repos/ tools/   the services: their keepers, their ports, their envs
                     ( one per version ), the code and the programs fetched for them
  kept.json          the ports the system keeps for errand ( `errand web keep` )
  dir.id             who this directory is ( `{ id, made, host }` ): the same id read from two machines, one directory
```

A program is about 10 MB, and its Python library a few hundred kB; one that nothing used for a week
is removed. The environments are the big part, and their size is yours. The rest is live and goes
away by itself: an agent with nothing to do stops, its directory a week later, a warm allocation is
released, a machine nobody sent work to for a day is no longer contacted, and one not reached for two
weeks is forgotten.

By default it is in the home directory, on purpose: on a cluster, the home is what the login node
and the compute nodes share, so what errand finds or makes on the login node is what a job uses on
a node. A machine reached by `Ssh` can have it elsewhere: [`errand.Store( "$WORK/errand" )`](./layers/ssh#the-store-layer)
after the `Ssh`, which says nothing to the other machines that share the home; here, `errand.local_store`. Outside any
project, `ERRAND_CACHE_DIR` puts it elsewhere. Set it in your shell profile on that
machine ( `~/.bashrc`, `~/.zshrc` ):

```bash
export ERRAND_CACHE_DIR=/work/me/errand-cache
```

### Another errand beside the one in use: `ERRAND_INSTANCE`

```bash
ERRAND_INSTANCE=try errand run …      # or export it in one terminal, to try a build there
errand instances                      # those of this account here, their size, whether they run
errand instances remove try           # its agents, page and units stopped, here and where it went; its directories gone
```

Everything of errand's has the instance's name: its directory ( `~/.cache/errand/try` ), its configuration
( `~/.config/errand/try` ), its sockets, its units, its page ( on a port of its own ), and the same on the machines it
reaches: an instance never replaces the agent, the services, nor the stable name of another. The machine's queue stays one: a
card is one. The projects do not change: a run made by an instance is a run of the project, and its `result.json` says the
instance. Any command typed in a terminal says it first, when it is not main ( `errand [try]: ~/.cache/errand/try` ), and so
does the page's header: a variable left in a terminal never changes errand without a word.

The directory of before instances moves into `main/` by itself, the first time no agent nor page of it runs; a rename,
nothing copied.

The variable is a setting of the machine, not of a project: the agents on a machine serve every project that
reaches it. errand reads it over there through the same interactive shell it runs every remote
command in, so the profile is enough, even if it stops early for non-interactive shells. On a
cluster, pick a directory that the compute nodes also see. Sockets in a deep directory are fine:
when their path is too long for the system, errand reaches them through a short link in
`/tmp/errand-<uid>/`.

Removing this directory is always safe when nothing is running: it undoes everything errand made
for itself. Moving it is the same: errand remakes what it needs at the new place.

## Which machines share what

Machines share some directories and not others: a cluster's home is the same for all its nodes, each
node's `/scratch` is its own. So errand decides per directory: each directory it makes or uses holds a
small id file, and two machines that read the same id share it. The mount that holds a directory
( read from `/proc/self/mountinfo` on Linux, `mount` on macOS ) only groups them, and guesses before an
id confirms: the same network export seen from two machines is "probably shared", a local disk never is.
The [storage tab](./web#storage) of `errand web` shows it all by mount: errand's directories, the copies,
the services' versions, the dev sources, the caches.

## The tools' own caches

Some tools that errand runs keep caches of their own in the home directory: `pip` in `~/.cache/pip`,
`uv` in `~/.cache/uv`, apptainer in `~/.apptainer/cache`. For what it runs, errand puts them in its
store, `caches/tools/`, shared by the projects of the machine: it sets `XDG_CACHE_HOME` ( uv, pip,
torch, Hugging Face… ), `APPTAINER_CACHEDIR` and `SINGULARITY_CACHEDIR`. A variable you set yourself,
in your account's environment over there ( `~/.bashrc`, say ), is left as it is:

```bash
export UV_CACHE_DIR=/scratch/me/cache/uv
export APPTAINER_CACHEDIR=/scratch/me/cache/apptainer
```

For apptainer builds, [`Apptainer( scratch = … )`](./layers/containers) sets them for the build.

## A library's caches: `$ERRAND_CACHES`

Every run gets `ERRAND_CACHES`, the absolute path of the project's `caches/` in the store of the machine it
runs on. A library that keeps a cache ( compiled kernels, say ) puts it in a directory named after itself,
`$ERRAND_CACHES/<name>`, and uses its own default when the variable is not set -- a run by hand.
An explicit setting of the library wins over both: loom reads `LOOM_CACHE_DIR`, then
`$ERRAND_CACHES/loom`, then `~/.cache/loom`. Each machine keeps its own; nothing there is synced.

A cache that keeps the format `errand-cache/1` at its root ( `errand-cache.json`, and a journal per process ) is
tidied by errand: the first run of a command, at most once a day, removes the entries a dependency of which changed or
went, then the shared ones nothing left needs ( ADR 0020 ). `errand caches` does it at once and says what each cache
holds; `--dry-run` only says it. A cache without the format is never touched.

## A directory tagged as a cache

A directory that holds a [`CACHEDIR.TAG`](https://bford.info/cachedir/) ( first line
`Signature: 8a477f597d28d172789f06886806bc55` ) is a zone wherever it is, on either side: never sent,
never removed, never reported as a change, as a `build` zone. pytest, cargo and ruff write that tag;
loom writes it in a package's catalogue and in its caches. A library that writes a directory inside
the project, at run time, tags it, and errand leaves it alone without being told.

A directory that a run made, that the project does not have, and that is not tagged nor in a zone, is
not errand's to remove: a push says it once, with what it holds, and then leaves it ( ADR 0019 ).

## A small home, in short

```python
errand.Ssh( host = "cluster",
            errand_outputs_directory = "/scratch/me/proj-out" ) # runs, builds, state
errand.Store( "/scratch/me/errand" )                            # errand's store: places, environments, tools' caches
errand.Micromamba( "proj", root_prefix = "/scratch/me/mamba" )  # environments
errand.Apptainer( "proj.sif", recipe = "proj.def", scratch = "/scratch/me/tmp" )
```
