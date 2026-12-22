# Environments

An environment is a name for a place to run: a stack of **layers**, read outside in, that takes a
command from "run this" to the process that actually runs it.

```python
# errand-conf.py
import errand

errand.envs[ "local" ] = errand.Env( [ errand.Micromamba( "myenv", python = "3.13", requirements = "requirements.txt" ) ] )

errand.envs[ "gpu" ] = errand.Env( [ errand.Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def",
                                                       pip = [ "jax[cuda13]" ] ) ] )

errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "login.hpc" ), errand.Store( "$WORK/errand" ),
                                         errand.Slurm( partition = "gpu", gpus = 1, time = "2:00:00" ),
                                         errand.Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def",
                                                           pip = [ "jax[cuda13]" ] ) ] )
```

```bash
errand run --env cluster python train.py
```

<Term scene="stack" caption="The cluster environment above, crossed by one run." />

`cluster` reads as *that machine*, then *an allocation on it*, then *the container*, then your
command. There is no separate remote mode, no host file, no second configuration: `Ssh` and `Slurm`
are layers like the others.

Nothing here is hidden from you. The stack is the list of things you would have typed: an ssh, an
`sbatch`, an `apptainer exec`. `errand run -v` prints the command a run starts, as its layers wrapped it
( [When something breaks](./upkeep#when-something-breaks) ), and `errand shell --env cluster` drops
you into the same place to look around.

## Where they are declared

In an **`errand-conf.py`**: the project's, at its root, or one above it, for all the projects below. What only you know — a
host name, a scratch path — goes in your own, `~/.errand/errand-conf.py`, read first, and the others ask for it with `errand.value`:

```python
# ~/.errand/errand-conf.py
cluster_host = "login.hpc"
```

```python
# errand-conf.py of the project
errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = errand.value( "cluster_host", "login.hpc" ) ), … ] )
```

See [What only this machine can supply](./configuration#what-only-this-machine-can-supply).

## With nothing declared

Where the project declares no environment, its own files say it: the nearest `uv.lock`, `environment.yml`, `pyproject.toml`,
`Project.toml` ( Julia ), `Cargo.toml` ( Rust ) or `requirements.txt` from the directory you are in up to the root. errand builds that environment once, here or on the machine you name:

```bash
cd ~/code/waves                              # a pyproject.toml, no errand-conf.py
errand run 'tests/**::*'                     # in the environment `waves`: its dependencies, and its extras and groups dev, test, tests
errand run --on lmo python train.py          # the same on a machine: `lmo-waves`
errand run --env local python train.py       # this machine as it is
```

`errand envs` shows it, and the file it comes from. The environments declared in a directory above are there by their names. To run
in one of them, a project says so in its `errand-conf.py` ( `errand.project( default_env = "gpu" )` ), or in its `pyproject.toml`:

```toml
[tool.errand]
env = "gpu"        # a declared environment, or "local"
```

Each machine keeps what it resolved to in its store ( a `uv.lock` is used as it is ); `errand.project( lock = True )` writes it beside the
file, in `errand-envs.lock`, for the same versions everywhere.
[ADR 0054](https://github.com/errand-run/errand/blob/main/docs/adr/0054-the-project-s-own-files-say-its-environment.md).

## The layers

Each layer has its page under [Layers](./layers/):

- reaching a machine: [`Ssh`](./layers/ssh), [`Slurm`](./layers/slurm), [`Windows`](./layers/windows),
  [`WindowsBox`](./layers/windows-box);
- what runs there: [`Apptainer`, `Docker`, `Podman`](./layers/containers),
  [`Micromamba`, `Conda`](./layers/micromamba), [`Venv`, `Uv`](./layers/venv),
  [`Nix`, `Guix`](./layers/nix-guix), [`Module`](./layers/module);
- around the command: [`Vars`](./layers/vars), [`Mpi`](./layers/mpi), [`Preload`](./layers/preload);
- and [`Missing`](./layers/missing), for a place this machine cannot reach.

## Looking at them

```bash
errand envs
```

```text
  boxed            not built    docker:errand-demo:1
  cluster          ok           ssh:login.hpc -> slurm:gpu -> apptainer:cuda.sif
  gpu              stale        apptainer:cuda.sif
  local            ok           micromamba:myenv  <- default
```

One line per environment, by name: its state, its stack, then its [tags](./tags) when it has some,
and `<- default` on the one `default_env` names.

`stale` and `not built` need no action from you: the next command that uses the environment builds
it first. The state of an environment on another machine is asked of that machine; `unreachable`
says why it could not be. See [Keeping environments current](./upkeep).

## Choosing one

```bash
errand run --env gpu python train.py             # by name
errand run --grid=, --env local,gpu python train.py   # several: one run in each
errand run python train.py                       # the default
```

With no `--env`, `errand.project( default_env = "name" )` decides; without it, the first environment the
project's own file declared ( never one a [package provides](#environments-a-package-provides) ); then
what [its files say](#with-nothing-declared); with nothing at all, this machine as it is: a `.py` runs on the `python` of its `PATH`.
[Several runs: grids](./matrices) covers `--grid`. Environments can also carry tags and be chosen by them: see
[Choosing among environments (tags)](./tags).

## Share pieces with plain Python

The file is ordinary Python, and a stack is an ordinary list:

```python
# errand-conf.py
import errand

CUDA = [ errand.Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def",
                           flags = [ "--nvccli" ], pip = [ "jax[cuda13]" ] ) ]

errand.envs[ "gpu" ]     = errand.Env( CUDA )
errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "gpu-box" ) ] + CUDA )
```

`cluster` is `gpu` with a machine in front of it. The file says so, and the two cannot drift apart.

## Said by what it needs

A project can say what it needs, one module per language or tool, and leave to errand how to have it on each machine:

```python
errand.add_env( "torch",
    errand.Python( "3.13", pip = [ "torch", "matplotlib", errand.when( "cuda >= 13", "cupy-cuda13x" ) ], develop = [ "." ] ),
    errand.Cpp( 23 ), errand.Cuda( ">=13.3", optional = True ), errand.Packages( "gmp", "mpfr" ),
    vars = { "DATA": errand.when( "machine = lmo", "/data/sets", otherwise = "{root}/data" ) } )
errand.add_env( "sim", errand.Julia( "1.11" ) )
```

| Module | What it brings |
|---|---|
| `Python( version, pip = [ ], develop = [ ] )` | PyPI's packages; `develop`, the project itself, installed as you edit it |
| `C( 17 )`, `Cpp( 23 )`, `Fortran( )` | the compiler, in `$CC`, `$CXX`, `$FC`: the machine's that accepts the norm, else errand's; `Cpp( 23, compiler = "gcc >= 14" )` asks for one. The norm in `$CFLAGS`, `$CXXFLAGS` ( `-std=c++23` ); `$ERRAND_CXX_KIND` is `gcc` or `clang`, since their flags differ |
| `Cuda( ">=13.3" )` | CUDA's compiler, in `$CUDACXX`, where a card's driver goes that far |
| `Julia( "1.11" )` | Julia, and the packages of `Project.toml`, as `Manifest.toml` says them |
| `Rust( "1.92" )` | `cargo` and `rustc`, and the packages of `Cargo.toml`, as `Cargo.lock` says them |
| `Packages( "cmake", "gmp" )` | tools and libraries, under conda-forge's names |
| `Gpu( arch = ">=sm75", ram = "24G" )`, `Cpu( "avx2" )` | nothing: what the machine must have |

Where a machine has not what a module needs, the environment does not go there, and errand says what is missing. With `optional = True`
it is made without that module. How many cards a run takes is the run's to say: `--gpus 2`, or `errand.require( gpus = 2 )`. Unsaid, it takes
one where its environment can use one and there is one; a run that takes none sees none.

`errand.when( condition, value, …, otherwise = … )` goes in any list or value. A condition is about the system ( `macos`, `linux`,
`windows` ), the processor ( `arm64`, `x86_64`, `avx2`, `neon`… ), the card ( `gpu`, `cuda >= 13`: how far its driver goes, `sm >= 75`, `gpu_ram >= 24G` )
or the machine ( `machine = lmo`, or a node's name ). `not` denies one, a comma between two wants both. errand asks the machine only when a
condition needs it.

A language is the machine's own when it is the version wanted; else errand brings it, the latest that suits. Each place keeps the version
it took until the declaration changes or `errand setup --update`. The language's own lock, when its tool writes one ( `Manifest.toml`,
`Cargo.lock` ), comes back to the project, and is what decides.

### A module of one's own

```python
class Samtools( errand.Tool ):
    packages = [ "samtools{version}", "htslib" ]

class Mesher( errand.Tool ):
    finds   = [ "mesher", "--version" ]
    archive = errand.Archive( url = "https://example.org/{version}/mesher-{system}-{arch}.tar.gz", arch = { "arm64": "aarch64" } )

errand.add_env( "bio", Samtools( "1.21" ) )
errand.add_env( "mesh", Mesher( "4.2.0" ) )
```

Its fields are those errand's own modules are written with: `packages`, `pip`, `programs`, `vars`, `needs`, `gpu`, and for a language `files`, `lock`,
`versions`, `prepare`, `finds`, `archive` ( [Tool](/reference/python-api#tool) ).

errand takes what you ask, and no more: an environment is resolved on each machine to the latest that suits, and kept there until its
declaration changes; `errand setup --update` takes the latest again. Two machines may so have different versions. For the same ones
everywhere, `errand.project( lock = True )`: what an environment comes to is written in `errand-envs.lock`, to commit, and a place resolved
after another keeps those versions wherever it can, the same Python, the same packages; to take newer ones, `--update`, or remove the file.
A list of layers, as above, says the same by hand. [ADR 0057](https://github.com/errand-run/errand/blob/main/docs/adr/0057-a-project-says-what-it-needs-a-machine-what-it-allows.md).

### What the project builds

A library no catalogue has, or one you want built for the processor it runs on, is a need of the environment like any other:

```python
GEOGRAM = errand.Build( "geogram",
    sources = errand.Git( "https://github.com/BrunoLevy/geogram.git", submodules = True ),
    needs   = [ errand.Cpp( 17 ), errand.Packages( "cmake" ) ],
    run     = "scripts/build_geogram.sh",
    native  = True )
EIGEN = errand.Archive( "https://gitlab.com/libeigen/eigen/-/archive/3.4.0/eigen-3.4.0.tar.gz", sha256 = "8586084f…" )

errand.add_env( "bench", errand.Python( "3.13" ), GEOGRAM, EIGEN )
```

```sh
#!/bin/sh -e
# scripts/build_geogram.sh: started in the sources
cmake -S . -B build -DCMAKE_INSTALL_PREFIX="$ERRAND_PREFIX" -DCMAKE_BUILD_TYPE=Release
cmake --build build -j "$ERRAND_CPUS" --target install
```

errand knows no build tool: it fetches the sources, then runs your recipe ( a script of the project, or a command as a list of words )
in them, before the run that needs it, on the machine of the run. The recipe is given `$ERRAND_SOURCES`, `$ERRAND_PREFIX` ( where to
install ), `$ERRAND_CPUS`, and the environment's own compiler and packages, with the build's `needs` added to them: what is built links
what the run loads. `native = True` adds `-march=native` to `$CFLAGS` and `$CXXFLAGS`, and builds again for another processor.

The run is given `$GEOGRAM_DIR`, the prefix, whose `bin` is on the `PATH`, whose `lib` is where libraries are looked for, and which is in
`CMAKE_PREFIX_PATH` and `PKG_CONFIG_PATH`. An `errand.Archive( url, sha256 = … )` alone in an environment is its own result:
`$EIGEN_DIR` is what it unpacks to.

Sources are `errand.Git( url, branch = …, tag = …, commit = …, submodules = … )`, `errand.Archive( url, sha256 = … )`, or a directory
of the project ( `sources = "vendor/geogram"` ), built again when its files change; `also = { "sub/dir": errand.Git( … ) }` puts more
inside the first. A branch is taken at its newest commit the first time, and kept by each machine until `errand setup --update`;
`errand.project( lock = True )` writes the commit in `errand-envs.lock`. A machine with no internet gets the sources through one that
has it, as an archive of the commit, submodules included, without `.git`.

A build is named by everything that defines it: its sources, its recipe's contents, the environment, the compiler, the processor when
it is native. It is built once and never changed: one run builds, the others wait, and two nodes alike share it. `errand caches` shows
the builds, and proposes those no run used for a while; it removes nothing by itself.

## Machines

Where work runs is written once, for whoever uses the machine, in your own file:

```python
# ~/.errand/errand-conf.py
import errand

errand.machines[ "lmo" ] = [ errand.Ssh( host = "lmo" ), errand.Store( "/data/errand" ) ]
errand.machines[ "jz" ]  = [ errand.Ssh( host = "jean-zay" ), errand.Store( "$WORK/errand" ), errand.Slurm( partition = "gpu_p6" ) ]
```

A machine is how it is reached: an `Ssh` first, then a `Store`, a `Slurm`, a `Module`. What runs there is an environment's,
and a machine refuses a `Micromamba` or an image. Then the environment of the project, which does not say where it runs, goes
there:

```bash
errand run --env gpu --on lmo python train.py       # the machine's layers, then gpu's: the environment lmo-gpu
errand run --on lmo,jz --grid=, python train.py     # the default environment, on each
errand envs                                          # lists the machines too; `errand envs --on lmo` what is on it
```

`errand.add_machine` says a real computer by name: how it is reached ( `access` ), where errand keeps its files there ( `store` ), what it
has ( `hardware` ) and what is installed on it ( `tools` ). A cluster is a front, its partitions, and its nodes:

```python
from errand import add_machine, add_partition, Ssh, Slurm, Partition, Gpu

add_machine( "lab", access = Ssh( hostname = "login.lab" ), store = "/work/$USER/errand", computes = False )
add_partition( "lab-nodes", access = Slurm( "lab", time = "2:00:00" ) )
add_machine( "node*", access = Partition( "lab-nodes" ) )                 # node21, node22…: --on node22
add_machine( "node22", hardware = [ Gpu( ram = "46G" ) ] )               # what you say of it wins
add_partition( "lab-h100", access = Slurm( "lab", partition = "h100", account = "proj@h100" ) )   # --on lab-h100 --nodes 2
add_machine( "desk", access = Ssh( jump = "lab" ) )                      # by ssh, through the front
```

`Ssh()` goes to the machine's name; `hostname`, `user` and `jump` say otherwise, and `jump` may name one of your machines. A partition is
nodes alike that the scheduler chooses among: `--on lab-h100` takes one, `--nodes 2` two, and the ranks are spread over them. A name with a
`*` stands for each node it matches; one declared by its own name completes it. A machine reached through another, by a jump or a partition,
takes what that one says of `store`, `tools`, `via` and `vars`, unless it says otherwise. `computes = False` is a front, where nothing runs:
`--on lab` takes the first machine reached through it that has what the run takes and what its environment needs, in the order of the file;
for a name with a `*`, its partition, where the scheduler chooses. An environment named on the command that does not say where it runs, and that
this machine cannot take ( an image where none runs, Windows, a card ), goes to the first machine of your file that can, and errand says
which and why: `wheels goes to lmo: here, the image manylinux goes where images run`; `errand setup --env wheels` prepares it there. Through the scheduler, a run that does not say its processors gets those
that go with its cards, all of them without a card. `vars = { … }` are for everything that runs there; the project's win.

A machine is asked what it has. errand writes what it sees in the file that declares it, between two marks, and writes it again when it sees
otherwise; a node behind a scheduler is seen when a run arrives there, and one a `*` stands for gets a line of its own:

```python
add_machine( "node22", hardware = [
    Gpu( ram = "46G", cuda = "?" ),                                    # yours: the first of each kind wins
    # ---- written by errand ----
    Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ),
    Cpu( 64, "avx2" ),
    # ---- end ----
] )
```

What is outside the marks is yours, and wins: move a line out of them to correct it. A `"?"` asks errand to write what it sees in its place;
removing the marks and what is between them, to look again.

In `tools`, errand writes what it found of each program it makes use of: where it is, its version, and how apptainer builds an image there,
in a namespace of your own ( `fakeroot` ), as root through `sudo`, or not at all ( `none` ). `Sudo()` says sudo runs there without a
password, `Apt()`, `Dnf()` or `Brew()` what installs the system's packages; errand installs nothing by itself, it says what to type where
something is missing: `lmo has no qemu: sudo apt install qemu-system-x86 qemu-utils`. Sudo is only tried by one in a group of
administrators, so that elsewhere nobody is told of a refused one.

```python
add_machine( "lmo", access = Ssh(), store = "/data/errand", tools = [
    # ---- written by errand ----
    Apptainer( path = "/usr/bin/apptainer", version = "1.4.1", build = "fakeroot" ),
    Qemu( path = "/usr/bin/qemu-system-x86_64", version = "8.2.2" ),
    Sudo(),
    Apt(),
    # ---- end ----
] )
```

A cluster's modules are among what errand sees, in `tools`, with what they provide. Those whose name errand knows ( julia, rust, cuda )
are loaded one by one when the machine is looked at, and their program asked its version; the answer is kept, and a module is loaded
again only when it is new. One that leads nowhere provides nothing ( cinaps has one of Julia like that ), one errand knows nothing of says
nothing:

```python
add_machine( "cinaps", access = Ssh(), computes = False, tools = [
    # ---- written by errand ----
    Module( "go/1.25.2" ),
    Module( "Julia/1.11.6", provides = [ ] ),
    Module( "cuda/12.8.0", provides = [ Cuda( "12.8" ) ] ),
    # ---- end ----
] )
```

A language a module provides, Julia, Rust, CUDA, is taken from it rather than installed, the latest that suits, its version written in the
lock. Those seen on a front stay there, its nodes may not have them; those you write go down to the
machines reached through it, and your word is taken. A module you write without `provides` is read by its name, `Module( "julia/1.11.6" )`;
when the name does not say it, say it: `Module( "nvhpc-cuda", provides = [ Cuda( "12.8" ) ] )`.

The modules of a partition's nodes are seen when a first run arrives there, and written under the partition. Some are there only once
another is loaded: on Jean Zay, `cuda/13.x` after `arch/h100`. A partition says those, loaded before any other module on its nodes,
wherever something runs there and when errand looks at what they have, in the same `module load` ( a login shell started inside would
forget them ):

```python
add_partition( "jz-h100", access = Slurm( "jz", partition = "gpu_p6", account = "vst@h100" ), modules = [ "arch/h100" ] )
```

A module that carries a Python ( `python`, `pytorch-*`, `tensorflow-*`, `jax-*`, `anaconda-*` ) is loaded once too, and its Python asked
its version and its packages, with nothing installed. errand writes the Python and the framework packages ( torch, jax, jaxlib,
tensorflow, numpy ); the whole list stays in what it keeps of the modules:

```python
    Module( "pytorch-gpu/py3/2.13.0", provides = [ Python( "3.12.13", packages = { "numpy": "2.4.4", "torch": "2.13.0" } ) ] ),
```

The project does not change: `Python( "3.12", pip = [ "torch", "matplotlib" ] )` as everywhere. Where a module provides the framework
packages asked, at the versions asked, and a Python of the version asked ( "3.12" takes 3.12.13 ), it comes first, the newest of those
that do; the one taken is kept, until `errand setup --update`. What it lacks goes in a venv over its Python, `--system-site-packages`, in
errand's store: the wheels are resolved on the machine you type on, for the module's system and its Python, fetched as data are ( relayed
to a cluster with no internet ) and installed without the network. A package the module has is not installed again when you give no
version; a version it has not goes in the venv, over the module's. What you work on, `develop`, is found from the venv. A package PyPI
has no wheel of is refused, with what to do. `via = "image"` takes errand's own environment instead.

A machine's compilers are seen too, each tried once on an empty file for the newest norms it accepts, and those of the modules of gcc and
llvm: `Compiler( "g++", path = "/usr/bin/g++", version = "13.3.0", cpp = 23, c = 17 )`, `Module( "gcc/14.2.0", provides = [ Compiler(
"g++", version = "14.2.0", cpp = 26, c = 23 ) ] )`. `Cpp( 23 )` takes the first on the PATH that accepts C++ 23, then the latest module
that provides one; only where there is none does errand install its own, conda-forge's. `compiler = "gcc >= 14"` asks for a family, and a
version of it, which errand installs where the machine has none. In an image, the compiler is errand's: the image holds what it needs.
A node behind a scheduler is seen when a run arrives there: until then, it takes errand's.

### In an image

An environment of modules goes to a machine that has no internet, and runs images, in an image errand makes: another of your machines builds
the environment as it would for itself, with the versions of the lock, copies it into an image, and errand carries the image there,
through the machine you type on, which sends it on as it arrives. That
machine is the first of your file of the same system and processor that has the internet and `apptainer`, not a front, nor a node behind a
scheduler, nor one that says `builds = False`. A cluster where an inode costs more than a file gains too: one file, however many packages.

```bash
errand run --env torch --on jz train.py         # jz has no internet: in an image, made on lmo
errand run --env torch --on n22 --via image t.py # said: in an image all the same; --via direct, never
```

`via = "image"` says it on a machine or an environment too ( `errand.add_env( "torch", …, via = "image" )` ); the command wins, then the
environment, then the machine. What the project works on is not in the image: the project, its `develop` and the checkouts come with the
copy errand pushes, as everywhere, and are found from it ( `src/`, when a package has one ), through a venv over the image's environment. An image is made again only when what it holds
changes. Where errand cannot see how a machine runs images, it is said there:

```python
add_machine( "jz", access = Ssh( hostname = "jean-zay.idris.fr" ), store = "$WORK/errand", computes = False, tools = [
    Singularity( module = "singularity", install = "idrcontmgr cp {image}", run_from = "$SINGULARITY_ALLOWED_DIR" ) ] )
```

`module`: what `module load` makes it, loaded before the scheduler; `install`, a command run once the image is there; `run_from`, the
directory a site runs images from. A run that has a card is given it ( `--nv` ).

#### An image of one's own

Errand's image starts from a Debian with nothing else. One that must start from another base is named, as a machine is, in your file or
the project's, and asked for by its name:

```python
errand.add_image( "manylinux", base = "quay.io/pypa/manylinux_2_28_x86_64", setup = "recipes/manylinux-setup.sh" )
errand.add_env( "wheels", errand.Python( "3.13", pip = [ "numpy" ] ), via = "manylinux" )
```

```bash
errand run --env wheels --on lmo build.sh       # or --via manylinux, for any environment
```

errand makes the image of the base with its `setup` run as root ( a script of the project, or a list of commands: `[ "dnf -y install
clang" ]` ), then builds the environment **inside** it, with the store and its caches shared with the machine: what it resolves and
compiles sees the base's glibc and what the setup installed. The image of the environment is made from that one. The machine that makes
it is the one the run goes to when it can, else the first of your file that can, as above. The processor is read in the base's name
( `_x86_64`, `aarch64` ), else said ( `arch = "arm64"` ): an image goes only where it runs, none is emulated. A setup or a base that
changes makes both again.

### On Windows

Windows is a need of the environment, not a machine: `system = "windows"`, or `--system windows` on the command. A machine that has QEMU,
x86-64 with kvm, boots the Windows errand installs, and the runs are there:

```python
errand.add_env( "win", errand.Python( "3.13", pip = [ "numpy" ] ), errand.Cpp( 23 ), system = "windows" )
```

```bash
errand setup --env win --on lmo                   # once: Windows, its Python, Visual Studio's build tools, what pip installs ( 20 to 60 min )
errand run --env win --on lmo python where.py
errand run --env torch --on lmo --system windows  # an environment that does not say it
```

errand sees QEMU with the rest ( `tools = [ Qemu() ]` ). The Python of the image is python.org's ( `Python( "3.13.5" )` names a release of
it ), with what `pip` asks; what the project works on comes with its copy, on `PYTHONPATH`, and so does a package `pip` names that
is one of your checkouts ( below ): pip installs what it needs, not the package. `Cpp( 23 )` is Visual Studio's compiler,
`/std:c++latest` in `$CXXFLAGS`. `Cpp( 23, compiler = "clang" )` is clang instead, llvm-mingw's ( clang, lld and libc++ for MinGW-w64,
UCRT ), which errand puts in the image: `$CC` and `$CXX` are its, its `bin` first on the `PATH`, `-std=c++23` in `$CXXFLAGS`, so a project
that builds with clang elsewhere builds the same way there; another family is refused. What errand does not install on Windows yet ( conda's packages, Julia, Rust ) refuses the machine, or is
left out with `optional = True`, as CUDA always is: no card goes in. One image is made for each list of what pip installs, and kept.
The Windows has what the run asks ( `--cpus 6 --ram 12G` ), else half of the machine that boots it; one that is up and smaller comes back
larger once nobody uses it.

The pair is named `<machine>-<env>`; an environment the project declared under that name is used as written. In any
`errand-conf.py` read after it, `errand.machines[ "lmo" ]` is there to build on:
`[ *errand.machines[ "lmo" ], errand.Micromamba( … ) ]`. [ADR 0052](https://github.com/errand-run/errand/blob/main/docs/adr/0052-a-machine-is-declared-once-an-environment-runs-on-it.md).

## The packages you work on

You work on `waves` and on `loom`, which it needs: its `pyproject.toml` asks for `loom-ffi`, published, and you want the one
beside it, as it is on your disk. Say where your copies are, once, above them both:

```python
# ~/code/errand-conf.py
import errand

errand.checkout( "./loom" )
errand.checkout( "./kit" )
```

Every environment errand builds that needs one of them takes it from there, in place of the published one, declared or deduced,
here and on a machine. What the checkouts themselves need follows, as do the other checkouts they need, and their extras
( `loom-ffi[cuda]` ). Nothing is written in the projects, whose `pyproject.toml` still says what is true for others.

```text
  checkout loom-ffi: ../loom ( 1a2b3c4, changed since )
```

On a machine, **the copy holds the project and the checkouts it takes, all as they were when you launched, and nothing else**: a
run never reads a neighbour from an earlier push. The run's `result.json` says which it took, each with its commit.
`errand run --no-checkout` takes what is published.

A checkout is known by the name in its `pyproject.toml`, `Cargo.toml` or `package.json`, by that of its directory, or by the one you
give: `errand.checkout( "./v2", name = "loom" )`.

**For another language, or files**, nothing tells errand that the project needs it: the project says so.

```python
# errand-conf.py of the project
errand.project( )
errand.uses( "meshes", "solver" )
```

They go with the project, and their paths are in `$ERRAND_CHECKOUT_MESHES` and `$ERRAND_CHECKOUT_SOLVER`, here and over there. For
cargo, a `[patch]` or a `path` dependency that names `../solver` finds it at the same place.
[ADR 0056](https://github.com/errand-run/errand/blob/main/docs/adr/0056-checkouts-are-said-once-and-go-with-the-project.md).

Not done: an environment of yours ( a `Venv`, a `Micromamba` that is only named ) is used as it is, and nothing is installed in an image.

## What goes where

**Requirements belong to the layer that installs them**: a `requirements.txt` for the conda
environment, a `pip` list for the container. That layer is what gets rebuilt when they change.

**Tags are keyword arguments of `Env`**, because they describe the environment as a whole, not one
layer of it.

## Preparing, then running

What a target means is for the place to say: a binary built over there exists only over there, and a
file that imports torch can only be read where torch is. So the machine you type on only chooses the
environments and hands the command over as typed. **Resolving the target, building, and expanding
the grid happen in the environment**, and a typo is reported from there.

That is a **preparation phase**, which writes a *plan* — what will run, what it asks of the machine,
the directories it will write — before a **run phase** runs it. The plan is what the results are
fetched back by, what [`errand status`](./status) reads, and what an allocation is sized from.

The preparation goes through the environment's layers, unless `prepare =` gives it its own. To
prepare in one allocation ( CPUs to compile ) and run in another ( a GPU ), write both lists, and
copy what they share:

```python
# errand-conf.py
login = [ errand.Ssh( host = "login.hpc" ), errand.Store( "$WORK/errand" ) ]
image = errand.Apptainer( image = "containers/cuda.sif" )   # both phases: same compiler, same libraries

errand.envs[ "cluster" ] = errand.Env(
    [ *login, errand.Slurm( partition = "gpu", gpus = 1, time = "2:00:00" ), image ],
    prepare = [ *login, errand.Slurm( cpus = 16, time = "0:30:00" ), image ],
)
```

At most one scheduler per list, and errand checks it.

The preparation can also be on **another machine**: a build server, or here when the run is over
there. Its list starts with its own `Ssh`, or none:

```python
errand.envs[ "gpu" ] = errand.Env(
    [ errand.Ssh( host = "gpu-box" ), errand.Apptainer( image = "cuda.sif" ) ],
    prepare = [ errand.Ssh( host = "build-box" ), errand.Apptainer( image = "cuda.sif" ) ],
)
```

- Each machine is set up with its own list: `errand setup` builds what each one declares, where it
  is used.
- The preparation compiles on its machine, into its build directory ( `errand build-dir` prints
  it ), which is then **carried** to the copy that runs, through here: the two machines need not
  reach each other. Only what changed crosses, and dates are kept.
- What runs there must be able to run what was built: the same image in both lists is the simplest
  way to make sure of it. A build tool that records absolute paths ( cargo ) may build again when
  run elsewhere; a binary ( Catch2 ) just runs. With a single `Slurm`, the
allocation is [held warm](./layers/slurm#held-warm-keep-alive) and the preparation and the run go
into the same job. With `keep_alive = 0`, the preparation is one task and the run a job of its own,
sized from the plan. When no layer is a scheduler, preparing and running are one pass, one process.

## Tools an environment names

What a runner starts has a name that depends on the place: `python3` here, `python` there, a cmake
that is not the system's. An environment says it once:

```python
errand.envs[ "old" ] = errand.Env( [ errand.Ssh( host = "old-box" ) ],
                                   tools = { "python": "python3.9", "cmake": "/opt/cmake/bin/cmake" } )
```

- The runners start what is named: the pytest runner and a `.py` target run on `tools[ "python" ]`,
  the cargo runner on `tools[ "cargo" ]`.
- A target whose first word is a named tool runs as named: `errand run --env old cmake --version`.
- A build line writes it in braces: `build = "{cmake} --build {build_dir}"`.

Without `tools`, `python` is the one the layers choose, else the `python` of the place's `PATH`, and
anything else is looked for on its `PATH` under its usual names.

## Environments a package provides

A library can declare environments for the projects that use it, so they have nothing to write. A
provider is a function taking the project root, which fills `errand.envs` as a project file does:

```python
# mylib/errand_envs.py
import errand

def provide( root ):
    errand.envs[ "mylib-linux" ] = errand.Env( [ errand.Apptainer( image = "mylib.sif", recipe = "…" ) ] )
```

An installed package declares it under the entry point group `errand.envs`:

```toml
[project.entry-points."errand.envs"]
mylib = "mylib.errand_envs:provide"
```

`ERRAND_PROVIDERS=mylib.errand_envs:provide` names one ( several, separated by commas ) of a package that is on the path without being
installed. A provider answers the paths of the files it read: errand reads the project again when one changes.

- A provider that finds no way to an environment from this machine declares it anyway, as a
  [`Missing`](./layers/missing) that says what to write where.
- A layer must be complete where it is written: an `Apptainer` with neither `image` nor `recipe`, a
  `Micromamba` with neither a `name` nor contents, is an error of the file that declares it.
- Providers run after your file and those above the project, so they can read `errand.value`, and before the project's
  own, which has the last word: it can redefine an environment, or change it in place
  ( `errand.envs[ "mylib-linux" ].stack.append( … )` ).
- They run only where an `errand-conf.py` is read ( or `--root DIR` with
  `ERRAND_PROVIDERS` set ): elsewhere no Python is read. A provider that fails is reported and skipped.

## Next

[Keeping environments current](./upkeep): how an environment gets built, and what errand will not
touch.
