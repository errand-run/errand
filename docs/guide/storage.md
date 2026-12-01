# Where errand writes

errand writes in three kinds of places, on every machine it works on:

| place | what | size |
|---|---|---|
| **the project**: `errand-outputs/` at its root ( over there, in the project's copy ) | every run's record, what was built, errand's bookkeeping | grows with use |
| **per user**: `~/.cache/errand/`, or `$ERRAND_CACHE_DIR` | errand's program and its Python library, one per version; the agents and the runs they hold; warm allocations and virtual machines; the machines work was sent to; the environments and images no declaration puts elsewhere | about 10 MB per version of errand, plus those environments |
| **per machine**: `errand-queue-<uid>-<host>/` in `$XDG_RUNTIME_DIR`, else the temporary directory | the claims of [machine sharing](./machine) | a few files |

Then come the environments your layers build: a micromamba environment, a venv, a container
image. They go where the declaration says, and each layer has a parameter to choose that.

Everything that grows belongs to a project, so you choose where it goes. The per-user directory holds
little besides what is live, and cleans itself up: each agent removes, at its start and every hour,
what nothing used for a week.

## The project: `errand-outputs/`

```text
errand-outputs/
  runs/       the record of every run, and what it wrote with -o
  caches/     the caches of the libraries the runs use, one directory each ( $ERRAND_CACHES ),
              and the build directories errand gives ( build/<env>/ )
  builds/     the records of what was set up, and the images of the virtual machines errand boots
  state/      errand's bookkeeping: what the project declares, what was pushed where
```

What each holds is in [Results and records](./output).

Three settings move it, from the broadest to the most specific:

| setting | scope | example |
|---|---|---|
| `errand.configure( outputs_directory = … )` | the project, on every machine | `"errand-outputs"` ( the default ), or `"/data/me/proj-out"` |
| `ERRAND_OUTPUTS_DIR` | one machine: an environment variable | `export ERRAND_OUTPUTS_DIR=/scratch/me/proj-out` |
| `Ssh( errand_outputs_directory = … )` | the project's copy on that host | `"/scratch/me/proj-out"` |

A relative path is from the project root. With `errand_outputs_directory`, the project's copy over
there holds a symlink `errand-outputs` to the directory, so nothing else changes. What the copy's
own `errand-outputs/` already held is moved there at the next push. The two other settings move
nothing: a run writes to the new place, and the old one stays as it was.

The virtual machines' images can go somewhere else on their own, with
`errand.configure( builds_directory = … )`: another disk, or a directory several projects share, so
that they share one image. It is the same path on every machine, so an absolute path must exist on
each of them.

## Over Ssh: the project's copy

`Ssh( root = … )` is where the project is copied over there. **Without it, the copy goes to the same
path as here**: `/home/me/proj` here means `/home/me/proj` over there. On a cluster, that is usually
the home directory, so you will want `root` to point at a work or scratch disk:

```python
errand.Ssh( host = "cluster", root = "/scratch/me/proj" )
```

The copy holds everything that follows from it: `errand-outputs/` ( unless
`errand_outputs_directory` says otherwise ), a [`Uv`](./layers/venv) venv, and a container image
declared with a relative path.

## Environments

Each layer that builds something says where it goes:

| layer | parameter | default |
|---|---|---|
| [`Micromamba`](./layers/micromamba), only named | `root_prefix`: where your environment is | `$MAMBA_ROOT_PREFIX`, else `~/.mamba` or `~/micromamba` |
| [`Uv`](./layers/venv), [`Micromamba`](./layers/micromamba) | the `cache` of the `Ssh` | `~/.cache/errand/main/envs/`, shared by the projects |
| [`Venv`](./layers/venv) | `python`: yours, errand builds nothing | — |
| [`Apptainer`](./layers/containers) | `image`: relative to the project, or absolute | without one, errand's cache: `~/.cache/errand/main/images/` |
| [`Apptainer`](./layers/containers) | `scratch`: where the build unpacks and downloads | apptainer's own: `/tmp` and `~/.apptainer/cache` |
| [`Windows`](./layers/windows) | the installed image: the `cache` of the `Ssh`; its data disk: `builds_directory` | `~/.cache/errand/main/windows/`; `errand-outputs/builds/windows/` |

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
a node. A place can have its own: [`Ssh( …, cache = "/workdir/me/errand" )`](./layers/ssh#where-errand-keeps-its-own),
which says nothing to the other machines that share the home. For every project at once, and for the
machine you type on, `ERRAND_CACHE_DIR` puts it elsewhere. Set it in your shell profile on that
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
`uv` in `~/.cache/uv`, apptainer in `~/.apptainer/cache`. errand leaves them alone. To move them,
set their variables in your account's environment over there ( `~/.bashrc`, say ):

```bash
export PIP_CACHE_DIR=/scratch/me/cache/pip
export UV_CACHE_DIR=/scratch/me/cache/uv
export APPTAINER_CACHEDIR=/scratch/me/cache/apptainer
```

For apptainer builds, [`Apptainer( scratch = … )`](./layers/containers) does that for you.

## A library's caches: `$ERRAND_CACHES`

Every run gets `ERRAND_CACHES`, the absolute path of `errand-outputs/caches/` on the machine it runs
on. A library that keeps a cache ( compiled kernels, say ) puts it in a directory named after itself,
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
            root = "/scratch/me/proj",                         # the project's copy
            errand_outputs_directory = "/scratch/me/proj-out",  # runs, builds, state
            cache = "/scratch/me/errand" )                     # errand's own
errand.Micromamba( "proj", root_prefix = "/scratch/me/mamba" )  # environments
errand.Apptainer( "proj.sif", recipe = "proj.def", scratch = "/scratch/me/tmp" )
```

And in your shell profile over there, the tools' cache variables:

```bash
export PIP_CACHE_DIR=/scratch/me/cache/pip UV_CACHE_DIR=/scratch/me/cache/uv
```
