# What a project needs

An environment is a name for what a piece of work needs: a Python and its packages, a compiler,
CUDA, a library. It says **what**, never how to install it nor where it runs. errand finds the way
on each machine ( [How errand gets there](./means) ); the machines are declared apart
( [Your machines](./machines) ).

```python
# errand-conf.py, at the root of the project
import errand

errand.add_env( "train",
    errand.Python( "3.13", pip = [ "numpy", "optax", errand.when( "cuda >= 13", "jax[cuda13]", otherwise = "jax" ) ], develop = [ "." ] ),
    errand.Cuda( ">=13", optional = True ) )

errand.add_env( "bench", errand.Cpp( 23 ), errand.Packages( "cmake", "gmp" ) )
errand.add_env( "sim", errand.Julia( "1.11" ) )
```

```bash
errand run --env train train.py                  # here
errand run --env train --on gpu-box train.py     # the same, on a machine you declared
```

One project, one list of needs: nothing is written per machine.

## Where they are declared

In an **`errand-conf.py`**: the project's, at its root, or one above it, for all the projects below.
What only you know — a host name, a data directory — goes in your own, `~/.errand/errand-conf.py`,
read first. See [Configuration](./configuration).

## With nothing declared

Where the project declares no environment, its own files say it: the nearest `uv.lock`,
`environment.yml`, `pyproject.toml`, `Project.toml` ( Julia ), `Cargo.toml` ( Rust ) or
`requirements.txt` from the directory you are in up to the root. errand builds that environment once,
here or on the machine you name:

```bash
cd ~/code/waves                              # a pyproject.toml, no errand-conf.py
errand run 'tests/**::*'                     # in the environment `waves`: its dependencies, and its extras and groups dev, test, tests
errand run --on lmo python train.py          # the same on a machine: `lmo-waves`
errand run --env local python train.py       # this machine as it is
```

`errand envs` shows it, and the file it comes from. To run in a declared environment by default, a
project says so in its `errand-conf.py` ( `errand.project( default_env = "gpu" )` ), or in its
`pyproject.toml`:

```toml
[tool.errand]
env = "gpu"        # a declared environment, or "local"
```

Each machine keeps what it resolved to in its store ( a `uv.lock` is used as it is ).
[ADR 0054](https://github.com/errand-run/errand/blob/main/docs/adr/0054-the-project-s-own-files-say-its-environment.md).

## The modules

| Module | What it brings |
|---|---|
| `Python( version, pip = [ ], develop = [ ] )` | that Python and PyPI's packages; `develop`, the project itself, installed as you edit it |
| `Python( "path/to/python" )` | an interpreter of yours, in which errand installs nothing |
| `C( 17 )`, `Cpp( 23 )`, `Fortran( )` | the compiler, in `$CC`, `$CXX`, `$FC`, and the norm in `$CFLAGS`, `$CXXFLAGS` |
| `Cuda( ">=13.3" )` | CUDA's compiler, in `$CUDACXX`, where a card's driver goes that far |
| `Julia( "1.11" )` | Julia, and the packages of `Project.toml`, as `Manifest.toml` says them |
| `Rust( "1.92" )` | `cargo` and `rustc`, and the packages of `Cargo.toml`, as `Cargo.lock` says them |
| `Packages( "cmake", "gmp" )` | tools and libraries, under conda-forge's names |
| `Gpu( arch = ">=sm75", ram = "24G" )`, `Cpu( "avx2" )` | nothing: what the machine must have |

Where a machine has not what a module needs, the environment does not go there, and errand says what
is missing. With `optional = True` it is made without that module.

A language is the machine's own when it is the version wanted; else errand brings it, the latest that
suits. How many cards a run takes is the run's to say, not the environment's: `--gpus 2`, or
`errand.require( gpus = 2 )`. Unsaid, it takes one where its environment can use one and there is
one; a run that takes none sees none.

A card is taken whole, unless the command says how much of it ( `--gpu-ram 75%` ) or a module says what
a run takes when it says nothing: `errand.Cuda( ">=13", share = "75%" )`, or `errand.Gpu( share = "24G" )`.
Programs that reserve a part of the card by themselves, as jax does, can then run side by side with no
word on the command line.

### Compilers

C and C++ take the machine's compiler when it accepts the norm asked, else one errand installs.
`Cpp( 23, compiler = "gcc >= 14" )` asks for a family and a version. `$ERRAND_CXX_KIND` is `gcc` or
`clang`, since their flags differ.

::: tip A program compiled by hand needs `$LDFLAGS`
With libraries of conda-forge ( `Packages( "gmp" )` ), errand sets `$CPATH` for the headers and
`$LDFLAGS` to link and find the libraries. `make` passes them; a compiler called by hand does not:

```bash
$CXX $CXXFLAGS main.cpp $LDFLAGS -lgmp -o "$ERRAND_BUILD_DIR/main"
```
:::

## Variables, and what depends on the machine

`vars` are the variables of the runs. `{root}` in a value is the project's root **where the command
runs**, so that a path into the project stays right wherever errand puts it:

```python
errand.add_env( "train", errand.Python( "3.13" ),
    vars = { "OMP_NUM_THREADS": "8", "DATA": errand.when( "machine = lmo", "/data/sets", otherwise = "{root}/data" ) } )
```

`errand.when( condition, value, …, otherwise = … )` goes in any list or value. A condition is about
the system ( `macos`, `linux`, `windows` ), the processor ( `arm64`, `x86_64`, `avx2`, `neon`… ), the
card ( `gpu`, `cuda >= 13`: how far its driver goes, `sm >= 75`, `gpu_ram >= 24G` ) or the machine
( `machine = lmo`, or a node's name ). `not` denies one, a comma between two wants both. errand asks
the machine only when a condition needs it.

## The same versions everywhere

errand takes what you ask, and no more: an environment is resolved on each machine to the latest that
suits, and kept there until its declaration changes; `errand setup --update` takes the latest again.
Two machines may so have different versions. For the same ones everywhere:

```python
errand.project( lock = True )
```

What an environment comes to is then written in `errand-envs.lock`, to commit, and a place resolved
after another keeps those versions wherever it can, the same Python, the same packages; to take newer
ones, `--update`, or remove the file. A language's own lock ( `Manifest.toml`, `Cargo.lock` ) comes
back to the project, and is what decides.

## A module of one's own

```python
class Samtools( errand.Tool ):
    packages = [ "samtools{version}", "htslib" ]

class Mesher( errand.Tool ):
    finds   = [ "mesher", "--version" ]
    archive = errand.Archive( url = "https://example.org/{version}/mesher-{system}-{arch}.tar.gz", arch = { "arm64": "aarch64" } )

errand.add_env( "bio", Samtools( "1.21" ) )
errand.add_env( "mesh", Mesher( "4.2.0" ) )
```

Its fields are those errand's own modules are written with: `packages`, `pip`, `programs`, `vars`,
`needs`, `gpu`, and for a language `files`, `lock`, `versions`, `prepare`, `finds`, `archive`
( [Tool](/reference/python-api#tool) ).

## What the project builds

A library no catalogue has, or one you want built for the processor it runs on, is a need like any
other:

```python
GEOGRAM = errand.Build( "geogram",
    sources = errand.Git( "https://github.com/BrunoLevy/geogram.git", submodules = True ),
    needs   = [ errand.Cpp( 17 ), errand.Packages( "cmake" ) ],
    run     = "scripts/build_geogram.sh",
    native  = True )
EIGEN = errand.Archive( "https://gitlab.com/libeigen/eigen/-/archive/3.4.0/eigen-3.4.0.tar.gz", sha256 = "8586084f…" )

errand.add_env( "solver", errand.Python( "3.13" ), GEOGRAM, EIGEN )
```

```sh
#!/bin/sh -e
# scripts/build_geogram.sh: started in the sources
cmake -S . -B build -DCMAKE_INSTALL_PREFIX="$ERRAND_PREFIX" -DCMAKE_BUILD_TYPE=Release
cmake --build build -j "$ERRAND_CPUS" --target install
```

errand knows no build tool: it fetches the sources, then runs your recipe ( a script of the project,
or a command as a list of words ) in them, before the run that needs it, on the machine of the run.
The recipe is given `$ERRAND_SOURCES`, `$ERRAND_PREFIX` ( where to install ), `$ERRAND_CPUS`, and the
environment's own compiler and packages, with the build's `needs` added to them: what is built links
what the run loads. `native = True` adds `-march=native` to `$CFLAGS` and `$CXXFLAGS`, and builds
again for another processor.

The run is given `$GEOGRAM_DIR`, the prefix, whose `bin` is on the `PATH`, whose `lib` is where
libraries are looked for, and which is in `CMAKE_PREFIX_PATH` and `PKG_CONFIG_PATH`. An
`errand.Archive( url, sha256 = … )` alone in an environment is its own result: `$EIGEN_DIR` is what
it unpacks to.

Sources are `errand.Git( url, branch = …, tag = …, commit = …, submodules = … )`,
`errand.Archive( url, sha256 = … )`, or a directory of the project ( `sources = "vendor/geogram"` ),
built again when its files change; `also = { "sub/dir": errand.Git( … ) }` puts more inside the
first. A branch is taken at its newest commit the first time, and kept by each machine until
`errand setup --update`; `errand.project( lock = True )` writes the commit in `errand-envs.lock`. A
machine with no internet gets the sources through one that has it.

A build is named by everything that defines it: its sources, its recipe's contents, the environment,
the compiler, the processor when it is native. It is built once and never changed: one run builds, the
others wait, and two nodes alike share it. `errand caches` shows the builds, and proposes those no run
used for a while; it removes nothing by itself.

## The packages you work on

You work on `waves` and on `loom`, which it needs: its `pyproject.toml` asks for `loom-ffi`,
published, and you want the one beside it, as it is on your disk. Say where your copies are, once,
above them both:

```python
# ~/code/errand-conf.py
import errand

errand.checkout( "./loom" )
errand.checkout( "./kit" )
```

Every environment errand builds that needs one of them takes it from there, in place of the published
one, declared or deduced, here and on a machine. What the checkouts themselves need follows, as do the
other checkouts they need, and their extras ( `loom-ffi[cuda]` ). Nothing is written in the projects,
whose `pyproject.toml` still says what is true for others.

```text
  checkout loom-ffi: ../loom ( 1a2b3c4, changed since )
```

On a machine, **the copy holds the project and the checkouts it takes, all as they were when you
launched, and nothing else**: a run never reads a neighbour from an earlier push. The run's
`result.json` says which it took, each with its commit. `errand run --no-checkout` takes what is
published.

A checkout is known by the name in its `pyproject.toml`, `Cargo.toml` or `package.json`, by that of
its directory, or by the one you give: `errand.checkout( "./v2", name = "loom" )`.

**For another language, or files**, nothing tells errand that the project needs it: the project says
so.

```python
# errand-conf.py of the project
errand.project( )
errand.uses( "meshes", "solver" )
```

They go with the project, and their paths are in `$ERRAND_CHECKOUT_MESHES` and
`$ERRAND_CHECKOUT_SOLVER`, here and over there. For cargo, a `[patch]` or a `path` dependency that
names `../solver` finds it at the same place. A checkout is not installed in an interpreter of yours.
[ADR 0056](https://github.com/errand-run/errand/blob/main/docs/adr/0056-checkouts-are-said-once-and-go-with-the-project.md).

## Looking at them

```bash
errand envs
```

One line per environment, by name: its state, how errand gets there on this machine, then its
[tags](./tags) when it has some, and `<- default` on the one `default_env` names. `stale` and
`not built` need no action from you: the next command that uses the environment builds it first. The
state of an environment on another machine is asked of that machine; `unreachable` says why it could
not be. See [Automatic installations](./upkeep).

## Choosing one

```bash
errand run --env train python train.py                  # by name
errand run --grid=, --env train,bench python t.py       # several: one run in each
errand run python train.py                              # the default
```

With no `--env`, `errand.project( default_env = "name" )` decides; without it, the first environment
the project's own file declared ( never one a [package provides](#environments-a-package-provides) );
then what [its files say](#with-nothing-declared); with nothing at all, this machine as it is: a `.py`
runs on the `python` of its `PATH`. [Several runs: grids](./matrices) covers `--grid`. Environments can
also carry [tags](./tags) and be chosen by them.

## Share pieces with plain Python

The file is ordinary Python:

```python
PIP = [ "numpy", "optax" ]

errand.add_env( "cpu", errand.Python( "3.13", pip = [ *PIP, "jax" ] ) )
errand.add_env( "gpu", errand.Python( "3.13", pip = [ *PIP, "jax[cuda13]" ] ), errand.Cuda( ">=13" ) )
```

## Tools an environment names

What a runner starts has a name that depends on the place: a cmake that is not the system's, say. An
environment says it once:

```python
errand.add_env( "old", tools = { "python": "python3.9", "cmake": "/opt/cmake/bin/cmake" } )
```

- The runners start what is named: the pytest runner and a `.py` target run on `tools[ "python" ]`,
  the cargo runner on `tools[ "cargo" ]`.
- A target whose first word is a named tool runs as named: `errand run --env old cmake --version`.
- A build line writes it in braces: `build = "{cmake} --build {build_dir}"`.

Without `tools`, `python` is the one the environment brings, else the `python` of the place's `PATH`,
and anything else is looked for on its `PATH` under its usual names.

## Environments a package provides

A library can declare environments for the projects that use it, so they have nothing to write. A
provider is a function taking the project root, which declares them as a project file does:

```python
# mylib/errand_envs.py
import errand

def provide( root ):
    errand.add_env( "mylib", errand.Python( "3.13", pip = [ "mylib" ] ) )
```

An installed package declares it under the entry point group `errand.envs`:

```toml
[project.entry-points."errand.envs"]
mylib = "mylib.errand_envs:provide"
```

`ERRAND_PROVIDERS=mylib.errand_envs:provide` names one ( several, separated by commas ) of a package
that is on the path without being installed. A provider answers the paths of the files it read: errand
reads the project again when one changes.

- Providers run after your file and those above the project, so they can read `errand.value`, and
  before the project's own, which has the last word.
- They run only where an `errand-conf.py` is read ( or `--root DIR` with `ERRAND_PROVIDERS` set ):
  elsewhere no Python is read. A provider that fails is reported and skipped.

## Preparing, then running

What a target means is for the place to say: a binary built over there exists only over there, and a
file that imports torch can only be read where torch is. So the machine you type on only chooses the
environments and hands the command over as typed. **Resolving the target, building, and expanding the
grid happen in the environment**, and a typo is reported from there. That is a **preparation phase**,
which writes a *plan* — what will run, what it asks of the machine, the directories it will write —
before a **run phase** runs it. The plan is what the results are fetched back by, what
[`errand status`](./status) reads, and what an allocation is sized from.

[ADR 0057](https://github.com/errand-run/errand/blob/main/docs/adr/0057-a-project-says-what-it-needs-a-machine-what-it-allows.md)
gives the reasons for this way of declaring.
