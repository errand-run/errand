# How errand gets there

The project says [what it needs](./environments), your file [what your machines have](./machines).
errand chooses, on each machine, the way to have the one on the other.

| the machine | what errand does |
|---|---|
| has the language or compiler asked | uses it |
| has it in its modules | loads the module |
| has internet | builds an environment of its own: a venv ( uv ) or a conda environment ( micromamba ) |
| has no internet, and runs images | builds an image on another of your machines and carries it there |
| has QEMU, and the environment asks for Windows | boots a virtual machine |

`errand envs` shows which, for each environment; `errand run -v` prints the command a run starts; and
`errand shell --env X` drops you into the same place to look around.

## An environment of errand's

When PyPI has all an environment asks, it is a **venv**, made by uv; when it asks for a tool or a
library of conda-forge ( `Packages`, a compiler errand installs ), a **conda environment**, made by
errand's own micromamba. Neither needs to be installed beforehand, on any machine, nor reads your
`.condarc`.

**It is named by its resolution, not by its name.** The first run that needs it, on a machine, resolves
the declaration there, and the machine keeps it until the declaration changes or
`errand setup --update`. With `errand.project( lock = True )`, the result is written into
`errand-envs.lock`, beside `errand-conf.py`: commit it, and another machine like that one installs
exactly those packages.

**It is kept in errand's store**, on that machine, shared by every project that comes to the same
packages. There is no `.venv` in the project. `errand python --env X` prints the interpreter to give an
editor.

**The packages you work on** ( `develop`, [checkouts](./environments#the-packages-you-work-on) ) are
never part of it: their code changes all the time. errand adds what they need to the declaration; the
packages themselves go `-e` over the environment.

**Changed by hand, it stops the run.** A `pip install` into it is seen: errand says what changed, and
what to write in the declaration to keep it so. `errand setup --force` builds it again, beside the one
changed; `--no-setup` runs in it as it is.

**An interpreter of yours** ( `Python( ".venv/bin/python" )` ) is used as it is: errand never builds it,
nor installs anything into it.

**Tidied by hand**: `errand caches` says which environments no project declares any more, and since
when they are unused; `errand caches --unused DAYS` removes them.

## Compilers and the machine's own

A machine's compilers are seen, each tried once on an empty file for the newest norms it accepts, and
those of its modules of gcc and llvm:

```python
Compiler( "g++", path = "/usr/bin/g++", version = "13.3.0", cpp = 23, c = 17 )
Module( "gcc/14.2.0", provides = [ Compiler( "g++", version = "14.2.0", cpp = 26, c = 23 ) ] )
```

`Cpp( 23 )` takes the first on the `PATH` that accepts C++ 23, then the latest module that provides
one; only where there is none does errand install its own, conda-forge's.
`compiler = "gcc >= 14"` asks for a family and a version, which errand installs where the machine has
none. A node behind a scheduler is seen when a run arrives there.

## A cluster's modules

A cluster's modules are among what errand sees, in the machine's `tools`, with what they provide. Those
whose name errand knows ( julia, rust, cuda ) are loaded once when the machine is looked at, and their
program asked its version; a module is loaded again only when it is new. One that leads nowhere provides
nothing, one errand knows nothing of says nothing:

```python
add_machine( "cinaps", access = Ssh(), computes = False, tools = [
    # ---- written by errand ----
    Module( "go/1.25.2" ),
    Module( "Julia/1.11.6", provides = [ ] ),
    Module( "cuda/12.8.0", provides = [ Cuda( "12.8" ) ] ),
    # ---- end ----
] )
```

A language a module provides is taken from it rather than installed, the latest that suits. A module
you write without `provides` is read by its name, `Module( "julia/1.11.6" )`; when the name does not say
it, say it: `Module( "nvhpc-cuda", provides = [ Cuda( "12.8" ) ] )`. The modules of a partition's nodes
are seen when a first run arrives there; those loaded first are
[the partition's to say](./slurm#modules-of-the-partition).

### A Python with its packages

A module that carries a Python ( `python`, `pytorch-*`, `tensorflow-*`, `jax-*`, `anaconda-*` ) is
loaded once too, and its Python asked its version and its packages, with nothing installed:

```python
    Module( "pytorch-gpu/py3/2.13.0", provides = [ Python( "3.12.13", packages = { "numpy": "2.4.4", "torch": "2.13.0" } ) ] ),
```

The project does not change. Where a module provides the framework packages asked ( torch, jax, jaxlib,
tensorflow, numpy ), at the versions asked, and a Python of the version asked, it comes first, the
newest of those that do; the one taken is kept, until `errand setup --update`. What it lacks goes in a
venv over its Python, in errand's store: the wheels are resolved on the machine you type on, fetched
there ( relayed to a cluster with no internet ) and installed without the network. A package PyPI has no
wheel of is refused, with what to do. `via = "image"` takes errand's own environment instead.

## In an image

An environment goes to a machine that has no internet, and runs images, in an image errand makes:
another of your machines builds the environment as it would for itself, with the versions of the lock,
copies it into an image, and errand carries the image there, through the machine you type on. That
machine is the first of your file of the same system and processor that has the internet and
`apptainer`, not a front, nor a node behind a scheduler, nor one that says `builds = False`. A cluster
where an inode costs more than a file gains too: one file, however many packages.

What the project works on is not in the image: the project, its `develop` and the checkouts come with
the copy errand pushes, and are found from it. An image is made again only when what it holds changes.
A run that has a card is given it ( `--nv` ).

Where errand cannot see how a machine runs images, say it:

```python
add_machine( "jz", access = Ssh( hostname = "jean-zay.idris.fr" ), store = "$WORK/errand", computes = False, tools = [
    Singularity( module = "singularity", install = "idrcontmgr cp {image}", run_from = "$SINGULARITY_ALLOWED_DIR" ) ] )
```

`module` is what `module load` makes it; `install`, a command run once the image is there; `run_from`,
the directory a site runs images from.

### An image of your own base

errand's image starts from a Debian with nothing else. One that must start from another base is named,
as a machine is, and asked for by its name:

```python
errand.add_image( "manylinux", base = "quay.io/pypa/manylinux_2_28_x86_64", setup = "recipes/manylinux-setup.sh" )
errand.add_env( "wheels", errand.Python( "3.13", pip = [ "numpy" ] ), via = "manylinux" )
```

```bash
errand run --env wheels --on lmo build.sh       # or --via manylinux, for any environment
```

errand makes the image of the base with its `setup` run as root ( a script of the project, or a list of
commands ), then builds the environment **inside** it: what it resolves and compiles sees the base's
glibc and what the setup installed. The processor is read in the base's name ( `_x86_64`, `aarch64` ),
else said ( `arch = "arm64"` ): an image goes only where it runs, none is emulated.

## On Windows

Windows is a need of the environment, not a machine: `system = "windows"`, or `--system windows` on the
command. A machine that has QEMU, x86-64 with kvm, boots the Windows errand installs, and the runs are
there:

```python
errand.add_env( "win", errand.Python( "3.13", pip = [ "numpy" ] ), errand.Cpp( 23 ), system = "windows" )
```

```bash
errand setup --env win --on lmo                   # once: Windows, its Python, Visual Studio's build tools ( 20 to 60 min )
errand run --env win --on lmo python where.py
errand run --env train --on lmo --system windows  # an environment that does not say it
errand vm stop                                    # stop it now
```

With no licence to give, it is Windows Server, evaluation edition, downloaded from Microsoft and
reinstalled by errand before it runs out. The Python of the machine is python.org's, with what `pip`
asks; what the project works on comes with its copy, on `PYTHONPATH`. `Cpp( 23 )` is Visual Studio's
compiler, `/std:c++latest` in `$CXXFLAGS`; `Cpp( 23, compiler = "clang" )` is llvm-mingw's clang, so
that a project that builds with clang elsewhere builds the same way there. What errand does not install
on Windows yet ( conda's packages, Julia, Rust ) refuses the machine, or is left out with
`optional = True`, as CUDA always is: no card goes in.

One image is made for each list of what `pip` installs, and kept. The virtual machine has what the run
asks ( `--cpus 6 --ram 12G` ), else half of the machine that boots it. It stays up a while after the last
command, counted in that machine's [queue](./machine) as kept warm, and gives way to work that needs
the room. A boot starts from a fresh layer over the installed image: nothing a run left survives a
restart.

## Choosing the means

```bash
errand run --env train --on jz train.py                # no internet there: an image, made elsewhere
errand run --env train --on node22 --via image t.py    # said: an image all the same; --via direct, never
```

`via = "image"` or `"direct"` says it on a machine or an environment; the command wins, then the
environment, then the machine. `via = "manylinux"` names [an image](#an-image-of-your-own-base).
