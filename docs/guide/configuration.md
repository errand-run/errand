# Configuration

None is needed. `errand run <target>` with no configuration runs a file, a command or the entries
named, on this machine as it is: a `.py` with the `python` of its `PATH`. Configuration says where
else to run, and what the project's tests are.

```python
# errand-conf.py
import errand

errand.project( src = [ "src" ], default_run = [ "tests/**::*" ] )     # this directory is a project

errand.runners.replace( errand.Catch2( dir = "tests/cpp", build = "make -C tests/cpp" ) )

errand.add_env( "main", errand.Python( "3.13", pip = [ "numpy" ] ) )
errand.add_env( "gpu", errand.Python( "3.13", pip = [ "jax[cuda13]" ] ), errand.Cuda( ">=13" ), cuda = True )
```

## The file

There is one name to know, **`errand-conf.py`**, and one file per directory. It is ordinary Python, with nothing to call and
nothing to return, and **it speaks for all that is under its directory**. For a project, errand reads, in this order:

| file | speaks for | holds, usually |
|---|---|---|
| `~/.errand/errand-conf.py` ( or in `$ERRAND_CONFIG_DIR` ) | everything you run, from anywhere | your [machines](./machines), your accounts, [values](#what-only-this-machine-can-supply) only you know |
| one in each directory above the project, the farthest first | the projects below it | what they share |
| the project's own | the project | how its work is run, its environments |

The nearest speaks last: it redefines an environment, a machine or a value of the same name, and can build on what was said
before it ( `errand.machines[ "lmo" ]`, `errand.envs[ "jax" ]`, `errand.value( "data" )` ). To cut a long one in pieces, import
them: `from .helpers import X` reads `helpers.py` beside it, under any name you like.

An environment declared above the project is there by its name ( `--env jax` ). It is never its default, and one that names files
of the directory that declares it ( a script, a `Project.toml`, `{root}` ) runs only from there: errand says so.

## A project

A directory is a project when its `errand-conf.py` says so:

```python
errand.project( )
```

or when it holds a `pyproject.toml`, a `uv.lock` or an `environment.yml` ( [With nothing declared](./environments#with-nothing-declared) ).
The root is the nearest such directory, walking up from the current one; `--root` overrides it. With none, it is the directory you
are in. The root is what is copied to another machine, and what the runs are kept under.

A project inside another is **another project**: discovery does not walk into a directory whose file says `errand.project( … )`,
whose entries would run with the wrong settings.

`errand.project( … )` is written at the start of a line, in `errand-conf.py` itself: errand finds the root by reading the text,
without starting a Python.

## Starting from errand init

```bash
errand init
```

It reads the directory and writes an `errand-conf.py` with `errand.project( … )` in it and, in comments, the runner lines that fit
the suites it found, a `default_run` to start from and environments to adapt. It can be committed: what is yours rather than
the project's goes in `~/.errand/errand-conf.py`.

It does nothing where an `errand-conf.py` already exists; `errand init --force` replaces it.

## project

```python
errand.project(
    default_env       = None,              # the environment its work runs in; None: the first one it declares
    default_run       = [ ],               # what a bare `errand run` runs
    builds_directory  = None,              # what errand builds, elsewhere: another disk, a shared directory
    build             = None,              # where what is built goes; None: in errand's caches for the project
    src               = [ ],               # paths prepended to every child's PYTHONPATH
    exclude           = [ ],               # directories discovery must not walk into
    zones             = { },               # where a run writes in the project's copy over there
    open              = False,             # each run's page opened in the browser as it starts
)
```

What it says is true of this directory alone: a project below does not get it.

| | |
|---|---|
| `default_env`, `default_run` | [below](#default-run) |
| `builds_directory` | where the disk of a [Windows virtual machine](/guide/means#on-windows) is kept, elsewhere than the project's `builds/` in the store: another disk, a shared directory. Relative to the root, or absolute: then the same path on every machine |
| `build` | where what is built goes, `<build>/<env>/`, from the root: the project's to tidy then. None: [a build directory](/guide/caching#build-directories) errand keeps, the `{build_dir}` of [Catch2](/guide/runners/catch2) |
| `src` | your package layout, so a child process imports your code without an install |
| `exclude` | directories kept here: never pushed, nor walked for entries. Vendored code, fixtures, what is not computed ( CAD, renders ). A directory can also say it of itself, below |
| `open` | `errand run -O` for every command of the project ( [Every run, live in the browser](/guide/web) ) |
| `zones` | the paths a run writes in the project's copy over ssh, each a kind: `{ "/results": "back" }` ( written there, brought back ), `{ "cache": "build" }` ( built there ), `{ "/data-cache": "cache" }` ( added to on both sides, never replaced nor deleted ). A push never sends into a `back` or `build` zone nor deletes in one; into a `cache` it sends only what the copy lacks. A leading `/` anchors a path at the root; without, a name matches anywhere. See [Over ssh](/guide/ssh) |

## A directory says what it is: `.errand`

A file `.errand` in a directory qualifies it, and all below it, without a word at the root ( [ADR 0047](https://github.com/errand-run/errand/blob/main/docs/adr/0047-a-directory-says-what-it-is-in-a-dot-errand-file.md) ):

```text
# studio-rendu/.errand
local          # 2 GB of renders: kept on this machine
```

| word | the directory is |
|---|---|
| `local` | kept here: never pushed, not walked for entries ( an `exclude` ) |
| `cache`, `back`, `build` | a zone of that kind ( `zones` above ) |

One word, alone on its line; `#` starts a comment. A word errand does not know stops the command, naming the file and the line.
The file travels with its directory, makes no project root, and is read at every command, in a
project. One at the root of the project being read is ignored: it speaks for the project above.

An unknown setting is a `TypeError` listing the ones that exist ( the `out` and `state` of an older
errand among them: what they named is in errand's store now, by project ).
[Where errand writes](/guide/storage) gathers every place errand writes to.

## default_run

```python
errand.project( default_run = [ "tests/**::*", "bench/solvers.py::*", "make" ] )
```

What a bare `errand run` runs: targets written from the project root, as on the command line, and
everything they name. With none, `errand run` alone says there is nothing to run.

## local_store

```python
errand.local_store = errand.Store( "/Volumes/Data/errand" )   # or the path alone
```

errand's store here: where it keeps the project's runs, its snapshots and what it builds for it, by project
( `projects/<project>/` ), never in the tree of the sources. `~` and `$NAME` are read here. Unsaid, `~/.cache/errand`.
Another machine's store is its [`store`](/guide/ssh#where-errand-keeps-everything). See
[Where errand writes](/guide/storage#the-project-in-the-store).

## Environments, default_env and runners

```python
errand.add_env( "name", errand.Python( "3.13" ), driver = "jax" )   # modules, then tags
errand.project( default_env = "name" )
```

`errand.add_env` declares an [environment](/guide/environments): modules, and [tags](/guide/tags) as
keyword arguments. A name or a tag value cannot hold a comma, which means several values on the command
line.

The default environment is `default_env`, else the first one the project's own file declares, else what
its [own files say](./environments#with-nothing-declared), else this machine as it is. Naming one that
does not exist is an error.

`errand.runners` says what runs which file; `errand.runners.replace( … )` puts a configured runner
in place of a default one. See [Running a suite](/guide/runners/).

## What only this machine can supply

Where your machines are is said once, in your own file ( [Your machines](./machines) ): a project never
names them. A value the work needs and that cannot be committed — a data directory, an account — goes
there too, and the project's file asks for it:

```python
# ~/.errand/errand-conf.py
data_dir = "/data/sets"
```

Every plain value a file defines ( not its imports, functions or classes ) is readable by the files read after it, and by
entries, here and on another machine.

### A file reads it with value

A file is read once, before anything, and must do without what it does not find, so it asks with a
default:

```python
# errand-conf.py of the project
import errand

errand.add_env( "main", errand.Python( "3.13" ), vars = { "DATA": errand.value( "data_dir", "{root}/data" ) } )
```

That keeps the path out of git while the declaration that uses it can be committed.

### An entry asks with need

```python
from errand import test, need

if test( "it runs on the data" ):
    data = need( "data_dir", "the directory of the data sets", example = "/data/sets" )
```

When it is not there the entry is **skipped**, never passed, and its line says what was missing:

```text
    │ SKIP it runs on the data  0 ms  needs `data_dir` -- the directory of the data sets
    │ SKIP test_data.py::*  49 ms · 1 skipped
```

`have( key )` asks without skipping. `skip( "reason" )` skips for any other reason. A skip is its
own status, in the output and in `result.json`: a suite that tested nothing must not look like a
suite that passed. Use `need` only for what genuinely cannot be defaulted.

## Environments declared by a package

A library can declare environments for the projects that use it:
[Environments a package provides](./environments#environments-a-package-provides).
