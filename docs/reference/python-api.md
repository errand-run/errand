# Python API

Every public name is in `errand.__all__`. A file of work needs these:

```python
from errand import entry, test, bench, track, experiment, Param, Args
from errand import has_tag, tag, out_dir
from errand import step, view, Static, row, result
from errand import need, have, skip, Skipped
```

A project file needs `import errand`, then:

| | |
|---|---|
| declaring | `project`, `machines`, `checkout`, `uses`, `envs`, `Env`, `default_env`, `default_run`, `local_store`, `runners`, `providers`, `value` |
| layers | `Vars` `Venv` `Micromamba` `Conda` `Uv` `Nix` `Guix` `Module` `Apptainer` `Docker` `Podman` `Ssh` `Slurm` `Mpi` `Preload` `Windows` `WindowsBox` `Missing` |
| runners | `Runner` `Errand` `Pytest` `Catch2` `Cargo` `Python` `Executable` |
| servers | `serve`, `http`, `Server`, `ServeError` |
| the command line | `main` |

::: tip The import surface is cheap
Finding entries means importing **every** candidate file, so `import errand` loads only the
standard library. Everything else is reached lazily, on first use.
:::

## Declaring work

::: warning Being reworked
errand's own entries are becoming a protocol any program can follow; see
[Writing entries](/guide/declaring-work).
:::

### entry

```python
entry( name, tags = None, /, **kw ) -> Args | False
```

`name` and `tags` are positional-only; `tags = [ … ]` is accepted as a keyword too. Every other
keyword is a **parameter** ( a `Param` ), or `ranks`: MPI processes, each running the body,
overridden by `--ranks` ( see [Several processes](/guide/mpi) ). Anything else is a `TypeError`
that says which, and where what it meant went: `exclusive`, `cpus`, `ram`, `gpus` are the
command's ( `-x`, `--cpus`… ), `bulk` is `default_run`.

```python
if p := entry( "solve", n = Param( 1000 ), ranks = 4 ):
    ...
```

Returns `False` while the file is read to find its entries, and while another entry of the file is
the one running. Returns an `Args` for the entry that is running.

### test, track, bench, experiment

```python
test( name, tags = None, /, **kw )
track( name, tags = None, /, **kw )
bench( name, tags = None, /, **kw )
experiment( name, tags = None, /, **kw )
```

`entry` under four names, so that the file says what the work is. They behave the same: which
ones run is the target's to say, and the machine to itself is `-x`.

### Param

```python
Param( default, *, help = "", choices = None )
```

The type comes from the default: `Param( 1000 )` reads its flag as an int. `help` is for whoever
reads the file: `errand list` shows each parameter with its default only. `choices` is checked in the
entry's process, before its body: a value outside them fails that entry, saying which values are
allowed. Several values make a grid only under [`--grid`](/guide/matrices).

### Args

What the guard hands back:

| | |
|---|---|
| `p.<name>` | each declared parameter, resolved |
| `p.out_dir` | `Path` to this run's own directory, already created |
| `p.results` | a dict; it ends up in `result.json`. When a run holds several entries, each one's line shows its numbers short ( about four digits ); the record keeps them whole |

## Reading the environment

### has_tag

```python
has_tag( expr: str ) -> bool
```

Does the selected environment satisfy the [expression](./expressions)? Outside errand, a file run
by hand, it answers **yes to everything**: a file that silently disappears is worse than an import
that fails loudly. So does it in an environment that has no tag at all ( `$ERRAND_TAGS` empty ),
inside errand too.

A file that leaves with `sys.exit( 0 )` while errand reads it for its entries holds no entry in that
environment: a run that asked for it is a skip, not a failure.

```python
import sys
from errand import has_tag
if not has_tag( "driver=torch" ):
    sys.exit( 0 )
import torch
```

### tag

```python
tag( name: str, default = None )
```

The value of one tag of the selected environment, or `default`.

### out_dir

```python
out_dir( ) -> Path
```

This run's own directory, the one `p.out_dir` gives. Outside errand it answers `./out`.

### local_path

```python
local_path( address: str, sha256: str | None = None, name: str | None = None ) -> Path
```

The path of the data at `address` on the machine this runs on: a file or a directory, read-only. An address is
`errand://MACHINE/abs/path` ( a machine of `errand machines`; `here` is this one ), `http(s)://…` or `file:///abs/path`
( this machine's path, as it is ). Where this machine sees the source itself ( the same file system ), its path as it
is; else its copy in errand's cache of this file system ( `<errand's directory>/held/data/<sha256>/<name>`, outside
any project, never pushed ), made when it is not there yet. The copy is named by the sha256 the source machine's agent
computed ( a directory: of its manifest ); `sha256` is a check, never required, and a copy with that hash serves with
no way to the source. `name` is what a file at a URL is called ( default: from the URL ). See
[Data at an address](/guide/caching#data-at-an-address).

The bytes go from agent to agent: straight from the source's machine when this one reaches it, else through the
machine that follows the run, which only passes them on. A cut is taken up where it stopped; a file that changes while
it is copied is read again, three times, then it is an error that names it. With no way to the source and a copy here,
that copy is given, and said so. What was given ( address, path, the hash served ) goes into the run's `result.json`,
under `data`. A run nobody follows waits for somebody with a way; a script run by hand with no way fails and says so.

`errand run --data ADDRESS` makes the copy before the run takes its turn; `errand local-path ADDRESS` prints the path
from a shell, and `eval "$ERRAND_STEPS_SH"` gives a `local_path ADDRESS` function. Without errand's program, errand's
Python fetches an `http(s)` address itself, to the same place, and gives a `file://` path as it is; an `errand://`
address needs the program.

### download

```python
download( url: str, sha256: str | None = None, name: str | None = None ) -> Path
```

`local_path`, by its name of before ( [ADR 0013](https://github.com/errand-run/errand/blob/main/docs/adr/0013-download.md) ),
kept so that what calls it goes on working. What it put in a project's `errand-cache/downloads/` is still read, and
that directory is no longer filled.

### memo

```python
@errand.memo
@errand.memo( version = 0, key = None, ignore = ( ), save = None, load = None, source = False )
```

The function's result, kept by its arguments in `errand-cache/memo/`, the project's
[cache zone](/guide/sync#a-cache-zone): computed once, then read back, on this machine and on
every machine the cache reaches. A result computed on lmo comes back here after the command, and
goes to the next machine with its push.

The key hashes the function ( its file from the project root and its name ), `version`, and its
arguments bound to its signature, defaults included, by what they hold: numbers, strings, containers,
dataclasses, enums, numpy, jax and torch arrays ( dtype, shape, bytes ), a `Path` by its file's
contents. Anything else is an error that says what to do: `key = lambda *args, **kw: …`,
`ignore = [ "verbose" ]`, or a `__errand_key__()` method on the class. The function's code is not
part of the key: raise `version` when what it computes changes ( `source = True` adds its own source ).

Arrays, and tuples, lists or dicts of arrays, are kept as a `.npz`; the rest is pickled.
`save( value, directory )` and `load( directory )` replace that. Two runs that want one result
compute it once. A kept value that does not load is computed again. `errand.memo.mode = "off"`
( or `ERRAND_MEMO=off` ) computes and keeps nothing; `"refresh"` computes and replaces. Outside a
project, the function runs and nothing is kept. `f.memo_dir( *args )` says where a result is.

### cache_dir

```python
cache_dir( zone: str ) -> Path
```

Where a [cache zone](/guide/sync#a-cache-zone) is: `zone` ( `"/data-cache"` ), a path from the
project root, joined to the root, and created if missing. The root is the nearest project from the
current directory up ( [A project](/guide/configuration#a-project) ), so the answer is the same in a run over there
and in a script run by hand here; outside a project, the current directory stands for it. Pass it down to the library that downloads or memoizes: errand sets
no variable for it.

### library_cache

```python
library_cache( name: str ) -> Path
```

Where the library `name` keeps what it makes, created if missing: `$ERRAND_CACHES/<name>` in a run, else the user's own cache directory, else
a temporary directory only the user can write in ( one another may write in is refused: what it holds may be run ). A `$ERRAND_CACHES` that
cannot be written is said on the error output. → [A library's caches](/guide/caching#a-library-s-caches-kept-tidy)

### DirLock

```python
from errand.dirlock import DirLock

with DirLock( cache / "locks" / name, "building " + name ):      # one at a time, on every machine that sees the directory
    ...
lock = DirLock( path, "a kernel" )
if lock.acquire( until = made.exists, waiting = lambda s: print( f"waiting for {lock.holder()} ({s:.0f} s)" ) ):
    try: ...
    finally: lock.release()
with DirLock( path ).shared(): ...                                   # with others that read; one alone waits for them
```

A lock that is a directory: `mkdir` is atomic on NFS and Lustre, where `flock` does nothing, and it needs no errand. Its holder
dates it every 10 s; one silent for 60 s is taken over. errand's own locks are the same, so a download asked by errand and by a
run is fetched once. `acquire( until = … )` gives up as soon as what it waited for is there.

### require

```python
require( gpus = None, gpu_ram = None, ram = None, cpus = None, exclusive = False, extra = False, ranks = None ) -> list
```

Asks the machine for more than the run was started with, and waits until it is given
( [The run asks, from its code](/guide/machine#the-run-asks-from-its-code) ). Call it early, before
what it protects is allocated: for Jax, before `import jax`. `gpu_ram` is what the run takes on each
of its cards, a size ( `"40G"` ) or a share ( `"75%"` ); `gpus` without it takes cards whole. It asks
for that much in all, what the run holds counting; with `extra = True`, for that much more than the
run was started with ( by its environment and command line ), several such calls adding up
( [In all, or more](/guide/machine#the-run-asks-from-its-code) ). It never shrinks the claim. Once granted it sets `CUDA_VISIBLE_DEVICES`, `HIP_VISIBLE_DEVICES` and
`ROCR_VISIBLE_DEVICES` in this process, and returns the cards. What it asked is written in the run's
record. In C++:
`errand/require.hpp` ( [The run asks, from its code](/guide/machine#the-run-asks-from-its-code) ).

Outside errand, with `--no-queue`, or in an allocation of somebody else's ( Slurm, PBS… ), it does
nothing and returns `[ ]`. Standard library only.

What cannot be given where the run is -- more ranks than it has, what an allocation does not have, two runs that wait for each other --
stops it, and errand runs it again with what it asked up front: the process ends with 75, or, under pytest, the test is skipped.

### result

```python
result( **values )
```

Numbers, or words, kept in the run's record.

## Saying where the run is

### step

```python
step( text: str = None, *, done: float = None, **values: float )
```

Where the run is now: `text` as a person reads it, `done` a fraction from 0 to 1, and named numbers,
one curve each. Written to the run's journal, `$ERRAND_STEPS`, ten times per second at most; outside
errand it does nothing. A value that is not finite is left out. → [Where a run is: steps](/guide/steps)

### Log, Lin

```python
Log( value: float )
Lin( value: float )
```

A value of [`step`](#step) whose curve is drawn on a log, or a linear, scale: `errand.step( residual =
errand.Log( r ) )`. Each is a `float`. Not said, errand takes log for values all positive spanning more
than two decades. → [The scale of a curve](/guide/steps#the-scale-of-a-curve)

### build_dir

```python
build_dir( name: str = "main" ) -> Path
```

Where what the project builds goes, for this environment and this name, created if missing: in errand's caches, found again at the
next run and by hand. → [Build directories](/guide/caching#build-directories)

### view

```python
view( path, title: str = None, content: str | bytes = None, last = None, open = None ) -> bool
```

`path`, relative to the run's directory, is a file worth watching as it evolves. With `content`,
errand writes it atomically. `path` may be a directory: named again, what changed in it comes back to
whoever follows the run. `last`: a file of it, or a list, brought after the rest ( an index that names
the other files never names one not there yet ). `open`: what opens it, an `errand.Static`, or a
list whose first is the default. Where it opens is said by errand, on the machine one looks from;
outside errand, by `view` itself, a line on the error output. → True: the caller has nothing to say.
→ [Where a run is: steps](/guide/steps#view-a-file-that-evolves)

### Static

```python
Static( index: str = "index.html" )
```

What opens a view that is a directory carrying its own page: its files are served as they are, from
the copy brought back here, starting at `index`. `errand.view( "foam.sviz", open = errand.Static( ) )`.
→ [A directory, and what opens it](/guide/steps#a-directory-and-what-opens-it)

### row

```python
row( head: str, *groups, file = None )
```

A line said once per step, whose pieces errand aligns with those of the rows before it of the same
`head`: `errand.row( "adjust", [ "ctr=1", "pts=1250" ], [ "loss 35.2" ], "3.4 s" )`. A group is a list
of pieces, or a string alone. A piece takes the column of the same piece in the rows before it: same
group and same name ( before `=` ), else same place in the group. Printed on `file` ( stdout by
default ); outside errand, the plain line only.

## Services

### serve

```python
serve( command, *, on = None, vars = None, cwd = None, gpus = None, gpu_ram = None, ram = None, cpus = None, exclusive = False,
       ports = None, others = False, busy = None, ready = None, idle = None, grace = None, keep = None, label = None,
       version = None, version_of = (), listen = None, always = False, hold_end = None ) -> Server
```

A server, by all that makes it: two requests that say the same are one server. Nothing is started, nor asked of errand, before the
first `url`. errand's program ( `errand-run` ) has to be there; in a run, it is.

- `command`: a list, or a string split as a shell would. `{port}` ( `{port:NAME}` of several ), in it and in `vars`, is the server's side.
- `on`: the machine it runs on, by its ssh name, or layers: `[ errand.Ssh( "lmo" ), errand.Micromamba( "jax" ) ]`, an `errand.Env`.
- `ports`: `{ name: spec }`, a spec being `"ANNOUNCED:SERVER"` ( either side empty ), an int ( the announced side ) or `None`; a bare spec
  is one port. `others`: other accounts of the machine may connect.
- `busy`, `ready`: a line of shell ( exit 0 ), or `errand.http( path, field = None, port = None )`.
- `version_of`: files, read where it runs, whose contents make another server; `version`: raised when something errand does not see changed.
- Of its port, not of the server ( two requests that differ by these have two ports to one server ): `others`; `listen`, an address its port
  is listened on too ( `"0.0.0.0"`: other machines may connect ); `always`, the system listens on it in errand's stead and starts errand at a
  connection; `hold_end`, each connection's end held until the server was silent that long.
- Not of what it is: `idle`, `grace`, `keep` ( how long its port stays; a day ), `label`.

The same, from Node: `lib/node` ( `errand-lib` ), `serve( [ … ], { on, vars, gpus, … } )`, whose `url`, `port`, `call`, `state`, `wait`, `stop`,
`release` return promises.

→ [errand serve](/guide/serve)

### Server, ServeError

| | |
|---|---|
| `url( path = "", port = None )` | where it is reached, on this machine: to be asked before **each** request. Answered from memory; errand is asked again at half of the lease |
| `port( name = None )` | the number alone |
| `call( fn, path = "", port = None )` | `fn( url )`; a connection that is refused asks errand again, once ( a machine that was restarted, an agent that was killed ). A server that does not start raises `ServeError`, with the reason |
| `wait()` | started now, returned once it answers |
| `state()`, `ask()` | how it is now; all errand answers |
| `stop()` | it stops, for everybody; its port stays |
| `release( now = False )` | its port is given back; `now`: it stops too |

`call` knows the failures of `urllib`, `requests`, `aiohttp` and whatever keeps the system's own error. `ServeError` is also what is raised when errand
refuses the request: a program that is not there, more than the machine has.

## What only this machine can supply

These read the plain values of the `errand-conf.py` files, usually yours
( `~/.errand/errand-conf.py` ): see [Configuration](/guide/configuration#what-only-this-machine-can-supply).

| | |
|---|---|
| `need( key, what = "", *, example = None )` | the value, or raises `Skipped`: the entry is a `SKIP`, and the run ends saying what to write where. `what` is the sentence, `example` the value to suggest |
| `have( key ) -> bool` | is it there? Never raises |
| `skip( reason, hint = None )` | raises `Skipped`: this entry does not apply today |
| `Skipped( reason, hint = None )` | the exception behind the two above |
| `errand.value( key, default = None )` | for an `errand-conf.py`: the value, or `default`. Never skips |

## Declaring a project

In an `errand-conf.py`; see [Configuration](/guide/configuration).

### project

```python
errand.project( default_env = None, default_run = None, lock = False, builds_directory = None, build = None,
                src = [ ], exclude = [ ], zones = { }, output = "bar", open = False )
```

This directory is a project, with what is true of it alone: read from a project below, it says nothing. At the start of a line.

| | |
|---|---|
| `lock` | `True`: what the environments come to is written in `errand-envs.lock`, to commit, and every machine takes the same versions. Unsaid, each machine keeps what it took, until the declaration changes or `errand setup --update`; a project that has the file already keeps using it |
| `builds_directory` | what errand builds for the project that is not the project's own, elsewhere than `errand-outputs/builds/`; today only a `Windows` layer's disk image. Relative to the root, or absolute |
| `build` | where what the project builds goes, one directory per environment: `<build>/<env>/`, from the root, the project's to tidy. `None`: errand's caches for the project, `errand-outputs/caches/build/<env>/main`, which errand tidies ( [`build_dir`](#build-dir) ) |
| `src` | paths prepended to every child's `PYTHONPATH` |
| `exclude` | directories discovery must not walk into |
| `zones` | `{ path: "back" \| "build" \| "cache" }`: where a run writes in the project's copy over ssh; `cache`, added to on both sides, never replaced nor deleted ( [Zones](/guide/sync#zones) ) |
| `output` | `bar`, `spaces`, `off` or `plain`: checked, and not read yet; only `--plain` and `ERRAND_OUTPUT=plain` change the output |
| `open` | `True`: each run's page opened in the browser as it starts, as `errand run -O`; `ERRAND_OPEN=0` overrides it |

An unknown setting is a `TypeError` listing the ones that exist.

### local_store

```python
errand.local_store = errand.Store( "/Volumes/Data/errand" )   # or the path alone; None: ~/.cache/errand
```

errand's store here ( ADR 0050 ): where it keeps the project's runs, its snapshots and what it builds for it, under
`projects/<project>/`, never in the tree of the sources. `errand runs path` says where the runs are.

### add_env, envs, Env, default_env

```python
errand.add_env( name, *modules, vars = { }, via = None, system = None, **tags )   # errand.envs[ name ] = errand.Env( *modules, … )
errand.envs[ name ] = errand.Env( stack = ( ), prepare = None, tools = None, needs = None, **tags )
errand.project( default_env = "name" )          # optional: else the first one the project's file declares
```

Declares an [environment](/guide/environments), by what it needs ( [modules](/guide/environments#said-by-what-it-needs) ) or by its layers; the key is its name. `stack` is a list of
[layers](/guide/layers/), outermost first: `Ssh` must be first, `Windows` and `WindowsBox` first or
right after an `Ssh`. `prepare`, when given, is the list the [preparation](/guide/environments#preparing-then-running)
goes through instead, on the same machine or on another one, whose build is then carried to the
run's copy. `tools` names what the runners start there,
where the usual name is wrong ( [Tools](/guide/environments#tools-an-environment-names) ). `needs` is what
every run in an environment of layers takes of the machine, under the command line: `{ "gpus": 1, "gpu_ram": "75%", "ram": "16G" }`,
with `cpus` and `exclusive` too ( [Three ways to ask](/guide/machine#three-ways-to-ask-one-claim) ). Keyword arguments are its [tags](/guide/tags). A name or a
tag value cannot hold a comma. Only an `Env` can be stored. `system = "windows"`: its runs are on the Windows errand boots, on a machine
with `errand.Qemu()` ( [On Windows](/guide/environments#on-windows) ).

### Tool

```python
class Samtools( errand.Tool ):
    packages = [ "samtools{version}", "htslib" ]
```

A module of an environment, of one's own. `Tool( version = None, optional = False )`; its fields, all optional:

| Field | What it says |
|---|---|
| `packages` | what brings it, by conda-forge's names; `{version}`: the version it takes |
| `pip` | packages of PyPI |
| `programs` | the variables that say where its programs are: `{ "CXX": "c++" }` |
| `vars` | variables of the run; `{root}`, `{project}` ( the directory of its files ), `{caches}`; a list is a path, as `PATH` is one, put before what the variable has where the run is ( in an image, `/.singularity.d/libs` stays ) |
| `needs` | what the place must have, as a condition of `errand.when`: `"cuda >= 13"` |
| `gpu` | it can use a card |
| `files`, `lock` | the files of the project that say what it needs of it, and the one its tool writes from them |
| `versions` | `[ ( file, pattern, "==" or ">=" ), … ]`: where those say its version |
| `prepare` | the command that installs what they say |
| `finds` | the command that says the version of the one a machine has |
| `archive` | `errand.Archive( index = … )` or `( url = … )`: where its site has it, ready to be unpacked |

### Build, Git, Archive

```python
errand.Build( name, sources = …, run = None, needs = [ ], also = { }, native = False )
errand.Git( url, branch = "", tag = "", commit = "", submodules = False )
errand.Archive( url, sha256 = "…", name = "" )      # one file; alone in an environment, its own result
```

What the project builds, as a module of an environment ( [What the project builds](/guide/environments#what-the-project-builds) ). `sources`:
an `errand.Git`, an `errand.Archive`, or a directory of the project. `run`: the recipe, a script of the project or a command as a list of
words, started in the sources with `$ERRAND_SOURCES`, `$ERRAND_PREFIX`, `$ERRAND_CPUS`; `None`: the sources are the result. `needs`: modules
added to the environment for it. `also`: more sources, by where they go inside the first. `native`: `-march=native`, built for the
processor. The run is given `$<NAME>_DIR` ( `GEOGRAM_DIR` ), the prefix's `bin`, `lib`, `CMAKE_PREFIX_PATH` and `PKG_CONFIG_PATH`.
`Archive`'s `name` is the one its file's name starts with unless said ( `eigen` ).

### add_image, images

```python
errand.add_image( "manylinux", base = "quay.io/pypa/manylinux_2_28_x86_64", setup = "recipes/setup.sh" )   # or setup = [ "dnf -y install tree" ]
errand.add_env( "wheels", errand.Python( "3.13" ), via = "manylinux" )                                  # or `errand run --via manylinux`
```

An image environments are put in, named: `base` ( a registry's name, `docker://…`, or a `.sif` of the machine ), `setup` run as root in
it ( a script, from the file that declares the image, or commands ), `arch` when the base's name does not say it. The environment is
built inside the image of the base, then put in an image made from it. `via` is `"direct"`, `"image"` ( errand's own base ) or such a
name; `errand.images` holds them.

### add_machine, add_partition, machines, checkout, uses

```python
errand.add_machine( "lmo", access = errand.Ssh(), store = None, hardware = [ ], tools = [ ], computes = True, via = None, builds = None, vars = { } )
errand.add_partition( "lab-h100", access = errand.Slurm( "lab", partition = "h100" ), store = None, hardware = [ ], tools = [ ], via = None,
                      builds = None, vars = { } )
errand.Ssh( hostname = None, user = None, jump = None, options = [ ] )   # access: the machine's name unsaid; jump may name a machine
errand.Partition( "lab-nodes" )                                       # access of a node behind a scheduler
errand.Singularity( module = None, install = None, run_from = None, path = None, version = None, build = None )  # in tools; errand.Apptainer( … ) the same
errand.Qemu( path = None, version = None )                             # in tools: it boots the Windows errand installs
errand.Sudo(), errand.Apt(), errand.Dnf(), errand.Brew()               # in tools: sudo without a password, what installs packages
errand.Compiler( "g++", path = None, version = None, cpp = None, c = None )  # in tools, or a module's provides: the newest norms it accepts
errand.machines[ "lmo" ] = [ errand.Ssh( host = "lmo" ), errand.Store( "/data/errand" ) ]
errand.checkout( path, name = None )     # from the directory of the file that says it
errand.uses( "name", … )
```

`machines`: where work can run, for `--on` ( [Machines](/guide/environments#machines) ). A name of `add_machine` may hold a `*`: it stands
for each node it matches. `store`: a directory, or an `errand.Store( … )`; unsaid, that of the machine it is reached through, else
`~/.cache/errand` there. `hardware`: `errand.Gpu( … )`, `errand.Cpu( … )`, the first of each kind winning, a `"?"` for errand to fill; errand
writes what it sees between its marks. `tools`: what is installed there; errand writes what it sees of it, a program with its `path` and `version`, apptainer with how it
builds an image there ( `build = "fakeroot"`, `"sudo"` or `"none"` ), and only says what to install where something is missing. `computes = False`: a front. `via`: `"image"` or `"direct"`, how
environments go there, unsaid as errand finds; `builds = False`: it makes no image for the others
( [In an image](/guide/environments#in-an-image) ). `checkout`: where your working copy of
something is; an environment that needs it takes it. `uses`: the checkouts a project needs that no file of its own asks for; their
paths are in `$ERRAND_CHECKOUT_<NAME>` ( [The packages you work on](/guide/environments#the-packages-you-work-on) ).

### default_run

```python
errand.project( default_run = [ "tests/**::*" ] )
```

What a bare `errand run` runs: targets from the project root. With none, a bare `errand run` says
`errand run: nothing to run.` and exits 2.

### providers

```python
errand.providers.append( declare )       # declare( root: Path ) fills errand.envs
```

Functions that declare environments before the project's own file, after yours and those above. An
installed package declares one under the entry point group `errand.envs`. An environment a provider
declared is never the default.

### runners

```python
errand.runners.replace( runner ) -> runner
errand.runners[ "name" ] = runner
del errand.runners[ "cargo" ]
```

A dict, name → runner, filled with the runners errand comes with. `replace` puts a configured runner
in place of the default one of its kind; another name adds one, which `-r NAME` picks. See
[Running a suite](/guide/runners/).

## Layers

Every argument is a keyword with a default unless shown otherwise.

| layer | signature | page |
|---|---|---|
| `Vars` | `Vars( values )`: a dict, or a function of the selected tags returning one | [Vars](/guide/layers/vars) |
| `Venv` | `Venv( python = "python" )`: an interpreter that is there; errand never builds it | [Venv and Uv](/guide/layers/venv) |
| `Uv` | `Uv( name = "", python = None, requirements = None, pip = [ ], develop = [ ], project = None )`: a venv errand builds; `project`: a directory whose `uv.lock` or `pyproject.toml` says it | [Venv and Uv](/guide/layers/venv) |
| `Micromamba` | `Micromamba( name = "", python = None, channels = [ "conda-forge" ], packages = [ ], requirements = None, pip = [ ], develop = [ ], cuda = None, root_prefix = None, executable = None )` | [Micromamba](/guide/layers/micromamba) |
| `Conda` | the same arguments as `Micromamba`, through `conda` | [Micromamba](/guide/layers/micromamba) |
| `Nix` | `Nix( flake = ".", shell = None )` | [Nix and Guix](/guide/layers/nix-guix) |
| `Guix` | `Guix( manifest = None, packages = [ ] )` | [Nix and Guix](/guide/layers/nix-guix) |
| `Module` | `Module( "gcc/13", "openmpi" )`, `Module( "nvhpc", provides = [ Cuda( "12.8" ) ] )` | [Module](/guide/layers/module) |
| `Apptainer` | `Apptainer( image = "", recipe = None, flags = [ ], mounts = { }, pip = [ ], fakeroot = False, scratch = None, build_flags = [ ], build_on = None, install = None, run_from = None, exe = "apptainer" )` | [Containers](/guide/layers/containers) |
| `Docker` | `Docker( image = "", recipe = None, flags = [ ], mounts = { }, pip = [ ], engine = "docker", user = "caller" )` | [Containers](/guide/layers/containers) |
| `Podman` | `Docker` with `engine = "podman"`, `user = None` | [Containers](/guide/layers/containers) |
| `Ssh` | `Ssh( host, python = "python3", options = [ ], also = [ ], errand_outputs_directory = None, user = None, jump = None, shared = None )`; `shared`: a machine shared with others, where what errand keeps goes sooner ( `None`: as the machine says, shared under Slurm ) | [Ssh](/guide/layers/ssh) |
| `Store` | `Store( first, *more, fast = False, purged = False, max = None )`, after an `Ssh`: errand's store on the machine the layers before it reach, in place of `~/.cache/errand`; `~` and `$NAME` read there; each argument a `StoreDir( path, fast, purged, max )` or a path; one directory for now ( ADR 0050 ) | [Ssh](/guide/layers/ssh#the-store-layer) |
| `Slurm` | `Slurm( partition = None, nodes = None, cpus = None, gpus = None, time = None, account = None, nodelist = None, qos = None, watch = None, ntasks_per_node = None, mpi = None, extra = [ ], keep_alive = None, allocation = None )` | [Slurm](/guide/layers/slurm) |
| `Mpi` | `Mpi( launcher = "mpiexec", np = "-n", flags = [ ] )` | [MPI](/guide/layers/mpi) |
| `Preload` | `Preload( *modules, learn = True )` | [Preload](/guide/layers/preload) |
| `Windows` | `Windows( iso = None, key = None, index = 1, cpus = 4, ram = "8G", disk = "64G", msvc = True, python = "3.13.16", provision = [ ], fetch = [ ], also = [ ], keep = "5m", data = "32G", root = None )` | [Windows](/guide/layers/windows) |
| `WindowsBox` | `WindowsBox( python = None, msvc = False, provision = [ ], fetch = [ ], also = [ ], root = None )` | [WindowsBox](/guide/layers/windows-box) |
| `Missing` | `Missing( what, hint = None )` | [Missing](/guide/layers/missing) |

## Runners

| | |
|---|---|
| `Errand()` | errand's own entries: a `.py` that imports errand |
| `Pytest( dirs = None, patterns = ( "test_*.py", "*_test.py" ), args = ( ), python = None, install = "auto", spec = "pytest", zones = None )` | [Pytest](/guide/runners/pytest) |
| `Catch2( dir = None, pattern = "test_*.cpp", build = None, binary = None, args = ( ), zones = None )` | [Catch2](/guide/runners/catch2) |
| `Cargo( manifest = None, args = ( ), release = False, target_dir = "{build_dir}/target", zones = None )` | `target_dir`: `CARGO_TARGET_DIR`, `None` for cargo's own — [Cargo](/guide/runners/cargo) |
| `Python()`, `Executable()` | a file or a command run whole: [Scripts and executables](/guide/runners/scripts) |
| `Runner` | for a runner of your own: [Writing a runner](/guide/runners/writing) |

`zones` is the runner's own [zones](/guide/sync#zones), as `configure( zones = … )` takes them; a path
may name `{env}` or `{build_dir}`. The project's own have the last word.

## main

```python
errand.main( argv = None ) -> int
```

The command line, from Python: `errand.main( [ "run", "--env", "gpu", "train.py" ] )` starts the program ( `errand-run`, in this environment
or on the path ) and returns its exit code. `argv = None` reads `sys.argv`.
