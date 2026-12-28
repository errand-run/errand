---
status: accepted
date: 2026-12-17
amends: 0044, 0052, 0054, 0056
---

# A project says what it needs, a machine what it allows, and errand finds the means

An environment was a list of layers, read outside-in: how to reach a machine, what runs there, its variables. It mixed three things: what
a project needs, what a machine allows, and the means that gets the one on the other ( an environment built there, an image, modules ). So
each pair was written by hand: `lmo-torch`, `jz-h100-torch-img`, `win-jax`, an image's own `.def` with the packages again. ADR 0052 took
the machine out, for the machines that need nothing else. Seen from six projects there were 235 environments, with 14 sequences of layers,
in one order. Hugo, 17/12/2026, of `jz-*-img` and `win-*` that only run from `~/Projects`: the design is not orthogonal. ( Rounds:
`rapports/projet-et-machine.view`, `-2`, `-3`, `-4`. )

## Decision

**The project says what it needs, by modules**: one per language or tool, each with what is its own. Nothing of a machine, nothing of a
tool that installs.

```python
errand.add_env( "torch",
    errand.Python( "3.13", pip = [ "torch", "matplotlib" ] ), errand.Cpp( 23 ), errand.Cuda( ">=13.3, <13.4", optional = True ),
    errand.Packages( "gmp", "mpfr" ), vars = { "LOOM_FRAMEWORK": "torch" } )
errand.add_env( "sim", errand.Julia( "1.11" ) )
```

The first writing had named fields ( `python = `, `pip = `, `compilers = ` ): errand for Python and C++. Hugo, 17/12/2026: "errand s'adresse à
beaucoup plus large. Il faudrait plutôt fonctionner avec des modules qui déclarent des capacités ( pour les machines ) ou des besoins
( pour les environnements )." A module is data, as a runner is: a class whose fields say its packages, its variables, what it needs of a
place. Those of errand ( `Python`, `C`, `Cpp`, `Fortran`, `Cuda`, `Julia`, `Rust`, `Packages`, `Gpu`, `Cpu` ) are written with nothing that one of
one's own has not.

**A module says what it needs of the place** ( `needs`, a condition ). Where it is not, the environment does not go there, another node is
tried, and the refusal says what is missing. `optional = True`: the environment is made without it, and it is said.

**A machine is a real computer, said by one named argument per question**: how it is reached ( `access` ), where errand keeps its files
( `store` ), what it has ( `hardware` ), what is installed on it ( `tools` ), whether one computes there ( `computes` ). A partition is nodes
alike a scheduler chooses among: not a machine.

```python
from errand import add_machine, add_partition, Ssh, Slurm, Partition, Singularity

add_machine( "cinaps", access = Ssh(), store = "/workdir2/$USER/errand", computes = False )
add_partition( "cinaps-nodes", access = Slurm( "cinaps" ) )
add_machine( "node*", access = Partition( "cinaps-nodes" ) )
add_machine( "jz", access = Ssh( hostname = "jean-zay.idris.fr" ), store = "$WORK/errand", computes = False, tools = [
    Singularity( module = "singularity", install = "idrcontmgr cp {image}", run_from = "$SINGULARITY_ALLOWED_DIR" ) ] )
add_partition( "jz-h100", access = Slurm( "jz", partition = "gpu_p6", account = "vst@h100" ) )
```

Hugo, on `ssh = …, slurm = …, nodes = { … }`: "il y a un mélange de paramètres et de façon de faire […] `jz` devrait être uniquement la
frontale. On devrait ensuite déclarer les noeuds (éventuellement avec des `*`), et dire comment y accéder en utilisant par exemple un module
`errand.Slurm` qui référence `jz`." Then, on modules said in a row as an environment's: "tout mélanger […] conduit à du code difficile à lire,
avec des fragilités. On devrait avoir des arguments nommés pour chaque question." `Ssh()` is written even where the name is the host: without
it, "on peut penser que c'est une machine locale". A machine reached through another, by a jump or a partition, takes what that one says of
`store`, `tools`, `via` and `vars`. `node*` stands for each node it matches; a machine declared by its own name completes it. `--on cinaps`, a
front, takes the first machine reached through it that suits, in the order of the file, a `*` standing for its partition, where the scheduler
chooses; `--on jz-h100 --nodes 2`, two nodes of the partition ( Hugo: "dire 'je veux lancer sur la machine jz-h100' n'a pas de sens" ). A
virtual machine is not a machine but a means, as an image is: Windows is a need ( "machine devrait être vu uniquement comme un hardware
réel" ).

**What errand sees of a machine is written where it is declared, between two marks**, the first time and when it sees otherwise; a node
behind a scheduler is seen when a run arrives there, and one a `*` stands for gets a call of its own. Hugo: "je n'aime pas trop les infos
cachées". What is outside the marks is the user's and wins, the first of each kind; a `"?"` asks errand to write what it sees in its place.
Python does not see comments: the call is read again from its file, by its line, to know which items were errand's. Chosen over `seen( … )`,
a value the Python sees, and over marks the user would move lines out of.

**How many cards is the run's to say** ( `--gpus 1`, `0-1`, `errand.require( gpus = … )` ), not the environment's: `needs = { "gpus": 1 }` for torch was
untrue. A run that says nothing takes one card when its environment can use one and the place has one. A run with no card reserved sees none.

*Amended 2026-12-27.* A module may say the share of a card a run takes by default, `errand.Cuda( …, share = "75%" )` ( `Gpu` too; a share or a
size, as `--gpu-ram` ): how much is still the run's to say, and `--gpu-ram` wins; said by nobody, the card is taken whole. It is a habit of the
program, not of a run: jax reserves 75 % of a card by itself, so loom's runs can share one without each command saying it. It applies to each
card a run of the environment takes; `require()` grows from it, and never under it. A server ( `errand serve` ) claims what it says, as before.

**A language's own files are the authority.** `Project.toml` and `Manifest.toml`, `Cargo.toml` and `Cargo.lock` say the packages, and the language's
tool installs them before a run; they also say the version of the language. `errand-envs.lock` keeps the rest. A lock the tool has to write is
handed back to the project. A directory that has such files and declares nothing has an environment ( ADR 0054 ).

**Where a language comes from, in order**: the place's own, if it is the version wanted; what its site has ready to be unpacked ( Julia ), kept
in errand's store by its hash; the packages that bring it ( Rust ). The version wanted is the one the locks have, so that every place has the
same; with nothing locked, one that suits what is asked. The version is settled where the command is typed, for all systems at once, and the
machine fetches exactly that. Behind a scheduler nothing is taken of the nodes: what answers is the login node.

**errand finds the means**: *direct* ( the environment built there ), *image*, *modules*. A means is a base to which errand adds what is
missing: nothing, an image or a `.def`, modules. Hugo: "L'idéal serait qu'errand trouve seul le mieux à faire si on ne précise pas, et qu'il
permette aussi de préciser." It takes the first that gives the versions of the lock, then the simplest, and says which. `--via image`, or
`Env( via = … )`, says it instead.

**errand observes, the declaration completes and corrects.** What a machine has ( system, processor, glibc, cards and their driver,
compilers, image tools, modules, the internet ) is asked of the machine, with nothing installed there and no conda. `tools = [ … ]` says what
cannot be seen.

**A condition says a difference**, in the project, in any list or value:

```python
pip  = [ "optax", errand.when( "cuda >= 13", "jax[cuda13]", otherwise = "jax" ) ]
vars = { "G2K_DATASETS": errand.when( "machine = lmo", "/data/guitar_2000/datasets", otherwise = "data/datasets" ) }
```

It is about what errand knows of the place: `macos`, `linux`, `windows`, `arm64`, `x86_64`, `gpu`, `cuda` ( a card whose driver goes to that CUDA ),
`sm >= 75`, `gpu_ram >= 24G`, the instructions of the processor ( `avx2`, `avx512vl`, `neon` ), `machine` ( the machine or the node, by its name ).
`,` between two means both. These are the words of `needs` too.

**A compiler is asked by its language**, `Cpp( 23 )`, `C( )`, `Fortran( )`, `Cuda( )`, and not by a program's name: Hugo, "on veut un compilateur
c++ […] errand devrait justement nous dire si le compilateur s'appelle vc++ ou g++ ou clang++". errand installs it, the same version
everywhere, unless the means brings one; it says to the run where it is, `$CXX`, `$CC`, `$FC`, `$CUDACXX`, and of which family,
`$ERRAND_CXX_KIND` ( `gcc`, `clang`, `msvc` ), since their flags differ. The norm is said as make and CMake read it, `$CXXFLAGS` and
`$CFLAGS` ( `-std=c++23` ): Hugo, "-std=c++23 ne devrait pas être nécessaire si on met `errand.Cpp( 23 )`". Not Fortran's: gfortran's
`-std=f2008` refuses what is outside the norm. conda-forge's `cxx-compiler` does not set `$CXX` ( checked on macOS
and node14: empty ), so errand does.

**Packages have no manager in their name.** `errand.Packages( "cmake", "gmp" )`: errand chooses who installs them. The names are those of
conda-forge's catalogue, the one that covers Linux, macOS and Windows with no administrator; a prefix names the manager when it matters,
`"conda:pytorch=2.14.1=*cuda129*"`. What is already there is recognised by looking for it ( a program in the PATH, a library `pkg-config`
knows ), so that a machine with no conda needs none for what it has. The neutral names of PEP 725 ( a draft; its table, PEP 804, deferred )
could be read from a `pyproject.toml` later.

**Sources and what is built of them are errand's, in its store**, whatever the means: `errand.Build( sources = errand.Git( … ), run = … )`, given to
the program by a variable, `builds = { "GEOGRAM_DIR": GEOGRAM }`. Never in the image: Hugo, "il ne faudrait pas que ça dépende de où ça atterrit".

**An image says its content, the machine the tool.** `errand.Image( "containers/base.def", system = [ … ] )`, amended by `.plus( … )`, which makes
another one. A machine that cannot make its image has it made by another of one's machines, of the same processor, through its queue; not by
one that says `builds = False`.

**Two cards are what a run asks** ( `--gpus 2` ), not a machine ( `n22x2` ).

**The packages one works on** stay ADR 0056's `errand.checkout`, said in the user's own file, for every project: no `develop = [ "../loom" ]`.

## How it is made

A declaration is turned into the layers errand already runs ( `internal/means` ), once the place is known. The layers stay, inside: they say
in what order a command is wrapped. They are no more what one writes.

## Settled while building it

- **CUDA's compiler is installed only where there is a card**: the same environment runs on the Mac, which can have none.
- **The compilers' variables are set after conda's activation.** `cuda-nvcc` sets `CXX` as the environment is entered ( lmo ): said before it,
  errand's value and the project's own were both lost.
- **A new resolution keeps the lock's versions**, of the same environment in another place or before a change: uv takes them as preferences,
  micromamba is asked for them first, and again without them when they cannot be had together. Before it, node14 had Python 3.13.5 and the Mac
  3.13.18. The lock keeps what an environment comes to for every answer of its conditions, whichever machine writes it.
- **`cuda >= 13` is what `Cuda( ">=13.3" )` needs**: a driver runs what a compiler of the same major version makes.
- **On macOS the compiler is `clangxx`, not `cxx-compiler`**: the latter brings clang 21 there, whose ThreadSanitizer crashes on macOS 27 ( a
  test of loom's; four lines are enough ), the former clang 23. On Linux it is g++, and nothing changes.
- **An instruction implies others** ( `avx2`: `fma`, `bmi2`… ): the file says the fewest.
- **The version of Rust is not written when none is asked** and the machine's own is taken: the first place that has to install it settles it,
  and the others then take the same.
- **A file of a language is started by it** ( `errand.Script( ".jl", [ "julia", "{file}", "{args}" ] )` ): until then, only Python's were.
- **A run that does not say its processors gets its part of the node**, those that go with its cards. Slurm's default is one.
- **The variables of a machine come under the project's.**
- **An image holds the environment errand would build, as it is**: built in the builder's store, copied into the image at the same path ( a conda
  prefix does not move ), named `/opt/errand/env` inside, on `debian:trixie-slim`. What is worked on ( `develop`, checkouts ) comes with the
  project, and is found from a venv over the image's environment, in the store, with a `.pth` of their `src/`: what `pip install -e` does,
  with no internet to fetch what builds them. ( On `PYTHONPATH` first: a test of loom that starts Python without errand's variables lost
  them. ) The `PATH` is said to apptainer too ( `APPTAINERENV_PREPEND_PATH` ): it does not pass it into the image, and a run on a node of
  Slurm, which enters the image without an agent of errand's inside, found no `python`. Hugo chose: an image where the place has no
  internet and runs images, or where it is said ( `--via`, then the environment's `via`, then the machine's ); made by the first machine of
  one's file that can; the machine's way of running them in its `tools`, `Singularity( module = …, install = …, run_from = … )` ( Hugo:
  `images = errand.Images` "donne l'impression qu'on va donner des images, alors que c'est une recette" ). Tried: loom's numpy on node14, its image ( 395 MB ) made on lmo;
  loom's jax on node22, through Slurm, with a card and nvcc in the image.
- **An image goes from the machine that made it to the one that runs it through the one the command is typed on, sent on as it arrives**:
  it stops nowhere, about twice as fast as brought whole then sent. Directly from the builder would need it to reach the other machines by ssh,
  which is not tried ( Hugo chose the relay ).
- **An unsaid count of cards is the one seen**: `Gpu( ram = "46G" )` corrects the memory only.
- **errand asks a machine reached by ssh what it has when nothing is written of it yet**, or a `"?"` asks it, even for a run that needs
  nothing of it: what is seen is written once, not asked at every command.
- **A cluster's modules are seen with the rest, on the machine itself** ( `module -t avail` ), and written in its `tools` as
  `Module( … )`. A language with a module, Julia, Rust, CUDA, is taken from the latest that suits, by its name or what it is said to give
  ( `provides = [ Cuda( "12.8" ) ]` ). A module errand knows by its name is loaded when the
  machine is looked at, its program asked, and what it provides written ( `provides = [ ]` for one that leads nowhere: cinaps's
  Julia/1.11.6 points to a directory that is not there, on the front as on the nodes ); what was found is kept in the store, and only a
  new module is loaded. A module errand saw and knows nothing of is never taken; one written without `provides` is read by its name
  ( Hugo: `provides`, a list, rather than `gives` ). What is seen on a front does not go
  down to its nodes ( they may not have `/usr/local` ); what one writes does, unchecked. A node behind a scheduler cannot be asked before
  a run is there: it takes only the modules said of it.
- **Windows is a need of the environment** ( `system = "windows"`, `--system windows` ): a machine whose tools have `Qemu()`, seen as
  `qemu-system-x86_64` and `qemu-img` on x86-64 with kvm, boots the Windows errand installs ( the `Windows` layer, made of the
  environment ). Its Python is python.org's, a release ( "3.13" is the one errand knows, 3.13.16 ); what pip asks is installed in its image,
  one image per list; what is worked on comes with the copy, on `PYTHONPATH` ( its `src/` ), and what is outside the project goes with it.
  `Cpp( 23 )` is Visual Studio's compiler, its norm said as it reads it ( `/std:c++latest` ). conda's packages, Julia and Rust are not
  installed there yet: refused, or left out when optional, and CUDA too, since no card goes in. The variables of the machine are not those
  of the Windows it boots. Its size is what the run asks, else half of the machine ( Hugo ); one that is up and smaller is stopped once
  idle and boots again larger. One image per environment, the union of several only when it is asked ( Hugo ).
- **A tool is written with what errand found of it** ( Hugo ): `Apptainer( path = …, version = …, build = "fakeroot" )`, `Qemu( path = …,
  version = … )`. `build` is how apptainer builds an image with a `%post` there: in a namespace of one's own where the system gives one ( a
  line of `/etc/subuid`, or namespaces anybody may make: apptainer ≥ 1.1 then needs no `--fakeroot`, lmo ), else
  `none`, and a machine that cannot makes no image for the others. `Apt()`, `Dnf()`, `Brew()` are seen and written, and only say what to
  install where something is missing ( `sudo apt install qemu-system-x86 qemu-utils` ): errand installs nothing by itself ( Hugo ).
- **errand never tries sudo** ( Hugo, 2026-12-28 ). It ran `sudo -n true` each time it looked at a machine, for one in a group of
  administrators, to write `Sudo()`: a refused sudo is reported to the administrators, and being in the group `sudo` ( cinaps ) does not say
  that sudo asks no password. `Sudo()` is gone; the command to copy is given, for who administers the machine. `build = "sudo"` is only
  what one writes oneself.
  A Windows still waiting for room that nobody waits for any more is not booted.
- **errand's compilers take glibc 2.28's sysroot on Linux** ( `sysroot_linux-64=2.28` ): conda-forge's 2.39, which the solver took,
  starts every program it links with code that needs x86-64-v3, and on cinaps's node18 ( AVX, no AVX2 ) a program built so did not
  start ( "CPU ISA level is lower than required" ). Found as the compiler of the machine was tried there.
- **A program that does not say its version is not written**: node18's apptainer lacks `libsubid.so.5` and does not run.
- **What was found of a compiler is kept in the store**, by its path, as long as its file is the same: a run that arrives on a node
  does not try it again.
- **A node not seen yet builds with the compilers seen on another node of its partition** ( Hugo: « c'est pour ça qu'on fait des
  partitions » ), not with errand's: its first run takes the compiler its next ones will. Only the compilers: an apptainer may be
  broken on one node ( node18 ).
- **A run given the whole node of a cluster takes its memory with it** ( `--mem 0` ): with the processors alone, cinaps's
  `DefMemPerCPU = 4090` times node12's 40 processors is more than its 128 GB, and Slurm refused the job ( "Requested node
  configuration is not available", taken earlier for a node outside the partition ). A refused job now says the options it was given.
- **No lock by default** ( Hugo, 18/12: « j'aimerais qu'on aille chercher ce que l'utilisateur demande, pas plus » ), in place of
  `errand-envs.lock` for every project: an environment is resolved on each machine to the latest that suits, and kept in its store until
  the declaration changes or `errand setup --update`; the version of a language a place took is kept by errand where the command is
  typed, for that place ( `versions/` of its store, with the project's root: once that directory is gone, `errand caches` proposes them
  for removal ). An environment no run used for 30 days is proposed for removal ( ADR 0045: by hand ); once removed, the next run
  resolves it again, maybe newer. Two machines may have different versions, and an image those of the machine that made it.
  `errand.project( lock = True )` writes the lock as before, and a place resolved after another keeps its versions. The project's own
  locks ( `Manifest.toml`, `Cargo.lock`, `uv.lock` ) still decide. A project that has the file already keeps using it; at the migration,
  the files are removed, but where Hugo says `lock = True` ( Hugo ).
- **The compiler is the machine's that accepts the norm** ( Hugo, 18/12: « je ne tiens pas à forcer les compilateurs sur les machines à
  distance » ), in place of errand's everywhere: the compilers on the PATH ( g++, clang++, and the C compiler of the same family beside
  each ) and those of the modules of gcc and llvm are tried once on an empty file, from the newest norm down, and written
  `Compiler( "g++", path = …, version = …, cpp = 23, c = 17 )`. `Cpp( 23 )` takes the first on the PATH that accepts it, then the
  latest module; errand's ( conda-forge's ) only where none does. `Cpp( 23, compiler = "gcc >= 14" )` asks for a family and a version,
  conda-forge's `gxx>=14` where the machine has none. A Python + C++ environment that finds its compiler needs no conda: uv is enough.
  In an image, errand's: it holds what it needs. A node behind a scheduler takes errand's until a run has seen it. On the Mac it is
  Apple's clang ( 21 on macOS 27 ), whose ThreadSanitizer was not tried with loom.
- **The machine's compiler sees the packages errand installs beside it**: `CPATH` and `LIBRARY_PATH` lead it to the conda environment's
  `include/` and `lib/`, and `LDFLAGS` holds `-Wl,-rpath` to its `lib/`, as conda's own compilers are told on entering it. Found as
  geogram was built on cinaps's node12: its CMake links `tbb` on Linux whatever it is told, the front has it, the nodes do not, and
  `Packages( "tbb-devel" )` was not seen by the machine's g++.
- **`module` is read by bash** ( `bash -lc` ): on Debian `sh` is dash, which cannot read the modules' profile ( cinaps's nodes ).
- **What was read of a project is kept for one errand's Python only**, known by its contents: a module says its packages there, so the
  same file can mean something else to the next errand. Before it, loom kept clang 21 after the line above was corrected.
- **An image one names** ( Hugo, 19/12: « on pourrait décrire de façon optionnelle des images nommées comme on décrit des machines » ):
  `errand.add_image( "manylinux", base = …, setup = "recipes/setup.sh" )`, then `via = "manylinux"` or `--via manylinux`. The setup is a
  script of the project or a list of commands, run as root, read into the declaration. **The environment is built inside the base**
  ( Hugo: « plus fidèle, mais il y a tout de même le cache en commun » ): its commands run through `apptainer exec` of the base's image,
  which sees the store and the caches of the tools at their paths; it is named with that image, so one built outside is not taken for it.
  The image of the environment is made from the base's. The processor is read in the base's name, else said; none is emulated. The place
  makes its own images when it can. The base is unpacked in `/tmp`: manylinux's layers carry attributes an unprivileged apptainer
  cannot write on lmo's ext4 ( « unpriv.lsetxattr: invalid argument » ), which a tmpfs takes.
- **An environment this machine cannot take goes to the first that can, and says so** ( Hugo, 19/12: « errand choisit la première
  machine qui peut, et le dit » ): one named on the command with no `--on`, which does not say where it runs and which the machine where the
  command is typed refuses ( an image where none runs, Windows, a card ), goes to the first machine of the file that composes it and suits
  it: `wheels goes to lmo: here, the image manylinux goes where images run ( macos arm64 … )`. A wheel for each system is then three
  environments and one command, with no machine said. `errand setup` places the same way.
- **On Windows, a checkout that `pip` names is on `PYTHONPATH`**, as what the project works on: pip installs what it needs and its extras,
  not the package, which no index has while it is not published ( sviz, for sdot's checks ). The copy there is as deep as what goes
  with it asks: `../../loom` lands beside it as here ( `E:/sdot-ffi/roues/sdot-ffi`, with `E:/sdot-ffi/loom` ). An image is made
  the same way: what the checkouts need is in it, not the checkouts under their names.
- **A command that panics ends** ( 20/12 ): whoever typed it is told, the stack is in the agent's log; before, its terminal waited
  for ever ( writing `errand-envs.lock` after a run panicked on an environment for Windows, which has no variant there ).
- **clang on Windows is llvm-mingw** ( Hugo, 19/12: « `Cpp( 23, compiler = "clang" )` : errand installs llvm-mingw » ): its release
  20261006, UCRT, unpacked into the image when it is made; `$CC`, `$CXX`, `$ERRAND_CXX_KIND = clang`, its `bin` first on the `PATH`, and
  the norm as clang reads it. `Cpp( 23 )` stays Visual Studio's; another family is refused there. loom builds its wheels with clang on
  every system, which needs no Visual Studio.
- **What a project builds is a need of its environment** ( Hugo, three rounds, 19/12 ), like a package nobody provides:

      GEOGRAM = errand.Build( "geogram", sources = errand.Git( "https://github.com/BrunoLevy/geogram.git", submodules = True ),
                              also = { "src/lib/exploragram": errand.Git( … ) }, needs = [ errand.Cpp( 17 ), errand.Packages( "cmake" ) ],
                              run = "bench/geogram/build.sh", native = True )
      EIGEN   = errand.Archive( "https://…/eigen-3.4.0.tar.gz", sha256 = "…" )     # with no recipe, what it unpacks is the result
      errand.add_env( "bench", errand.Python( "3.13" ), GEOGRAM, EIGEN )             # $GEOGRAM_DIR, $EIGEN_DIR

  errand runs **the project's recipe** ( a script or a command ) and knows no build tool: it is given `$ERRAND_SOURCES`, `$ERRAND_PREFIX`
  ( where to install ), `$ERRAND_CPUS`, the compiler. It runs **in the run's own environment**, with the build's `needs` added to it:
  what is built links what the run loads. Built **on the machine of the run**, in its store, at `errand setup` or before the run that
  finds it missing, with that run's resources; one builds, the others wait. Named by what defines it: its sources ( the commit ), its
  recipe, the environment, the compiler, and with `native = True` the processor, `-march=native` being added to `$CFLAGS` and
  `$CXXFLAGS`. The run is given `$<NAME>_DIR`, and the prefix's `bin`, `lib`, `CMAKE_PREFIX_PATH`, `PKG_CONFIG_PATH`. Sources are
  `errand.Git` ( a branch: its newest commit the first time, kept by each machine until `errand setup --update`; `lock = True` writes it ),
  `errand.Archive` ( fixed by its sha256 ) or a directory of one's own ( built again when it changes ). They are fetched as data are
  ( ADR 0045 ): a git source is `git+https://…#commit`, which whoever has a way to it makes into an archive of its files, submodules
  included, without `.git`, so a machine without internet gets it relayed, and Jean Zay keeps no repository's thousands of files.
  Tidied as an environment: **errand proposes, one removes** ( Hugo: « je préfère qu'errand nous signale … plutôt que le faire
  directement »; only what is temporary goes by itself ).
- **loom's kernels stay compiled as a run asks for them**, nothing ahead ( Hugo ), but one node compiles a kernel and the others wait:
  errand-lib's `DirLock` ( a `mkdir`, sound on NFS and Lustre, with no agent ) in place of `flock`, which does nothing there. Its
  externals ( Eigen ) come through errand-lib ( `errand.local_path`, by their sha256 ): the copy an environment's `errand.Archive` made,
  relayed where a node has no internet, and fetched by errand-lib alone without errand ( rather than by their variable, which would not
  say their version ); its wheels stay a run on three systems, its
  environments written in this ADR's form, `loom-builders.py` gone.

## Steps

1. Modules: Python, C, C++, Fortran, CUDA, packages; machines, `errand.when`; the direct means. Done.
2. Processors and cards: what each place has, the choice of a node, cards reserved and visible, what is seen written. Done.
3. Languages with tools of their own: Julia, Rust. Done.
4. A real project written again in a copy ( loom ), looked at by Hugo.
5. Images, and who makes them ( done ); machines said by named arguments, partitions ( done ); modules of a cluster ( done ); Windows as a need ( done ); tools written with what is found of them ( done ); what a module provides ( done ); the compiler that is found ( done ); no lock by default ( done ); builds.
6. Jean Zay. ( PyTorch from a module can only be checked there; in maintenance on 17/12/2026. ) Its modules are those its login
   shell reads from a file of its own ( `/etc/profile.d/z_modules.sh` ), named without their aliases. An image's `install`
   ( `idrcontmgr cp` ) is run by a login shell with the tool's module loaded, and an image is there only once it is where the
   site runs it from too: an install that failed is done again. A command that loses its connection follows its run again
   by itself, from where it was, for ten minutes ( Hugo, 21/12/2026: « il faudrait qu'errand soit capable de reprendre par lui-même » ).
   A partition says the modules loaded before any other on its nodes, `add_partition( "jz-h100", …, modules = [ "arch/h100" ] )`:
   `cuda/13.x` is there only after it. They go first in the environment's own `module load` ( a nested `bash -lc` resets
   MODULEPATH, so one loaded outside would be lost ), and in what errand loads to see the modules of the partition's nodes, which a
   run arriving there now does until one of them was seen to have some ( Hugo, 21/12/2026 ).

   **PyTorch from a module** ( Hugo, 21/12/2026, rounds `rapports/pytorch-module-1.view`, `-retiens` ). The project does not change:
   it asks `errand.Python( "3.12", pip = [ "torch", … ] )` as everywhere. A machine says what its modules provide,
   `Module( "pytorch-gpu/py3/2.5.0", provides = [ Python( "3.12.7", packages = { "torch": "2.5.0", "numpy": "1.26.4" } ) ] )`, and
   errand chooses the module as it chooses one of CUDA.

   What errand looks at: the modules whose name says they carry a Python ( `python`, `pytorch-*`, `tensorflow-*`, `jax-*`,
   `anaconda-*` ) are loaded once, and their Python asked its version and its packages ( `importlib.metadata`, no pip needed ). It
   writes only the Python and the framework packages ( torch, jax, jaxlib, tensorflow, numpy ); the whole list stays in what it keeps
   of the modules ( `modules-provided.json` ). Jean Zay's `pytorch-gpu/py3/2.13.0` has Python 3.12.13, torch 2.13.0, numpy 2.4.4,
   691 packages.

   The choice: the module comes first, where how the environment goes there is not said, when it provides the framework packages
   asked at the versions asked; among several, the newest. The module imposes its Python: it suits if its version is the one asked
   ( "3.12" takes 3.12.7 ), else errand's own environment. `via = "image"` forces errand's own image or environment. An environment
   that asks nothing of a framework, or needs conda ( `Packages( … )` ), keeps errand's.

   What the module lacks goes into a venv `--system-site-packages` over its Python, kept in errand's store and named by what it
   holds: the module, the added packages, what one works on. Its wheels are resolved where the command is typed, which has the
   internet, for the module's system ( manylinux 2.28 ) and its Python, by uv twice: with the module's packages at their versions, so
   that what depends on them goes with them, then without them, so that what only they need ( torch's libraries of CUDA ) is not
   fetched. They are fetched as data are ( ADR 0045 ), relayed to Jean Zay, which has no internet at all -- the node's agent
   writes what it waits for where the login node's agent reads it, which tells whoever follows the run --, and installed without the
   network ( `pip install --no-index --find-links` ). A package with no wheel is refused, saying what to do. A package the module
   has already is not installed again when the project gives no version; a version the module lacks goes in the venv and shadows the
   module's. `develop` goes in the venv on top, found from a `.pth` as in an image, what it needs following the rest.

   errand-envs.lock, or what errand keeps for the place, records the module chosen and the wheels added, as it records a resolution
   of micromamba: the module taken is taken again while it suits; `errand setup --update` chooses again. Not tried on Jean Zay yet.
7. The files of every project written again, at once; lists of layers are then refused, with what to write. Only then is it installed.

Until the last step both are read, so that a project runs as before.

## Considered options

- **Named fields** for each kind of need: a field of `Env` for every language to come, in errand's own code.
- **What a node has, kept in a file of errand's**: hidden; where the machine is declared is where one reads it.
- **A `Project.toml` read by errand**, which would resolve it: another resolution than the one Julia makes.
- **An environment per machine and means**, as today: what it costs is above.
- **A dictionary of errand's for system packages**: a table to keep, and another version on each system.
- **The machine's own compiler when it suits**: lighter ( about 1 GB less per machine ), but lmo would compile with g++ 15.2, cinaps with 14.2
  and node14 with none.
- **Sources in the image**: made again at each change, and `-march=native` has to be compiled in place anyway.
- **A machine said by modules in a row**, as an environment is ( `add_machine( "node*", errand.Slurm( "cinaps" ) )` ): what it is, what it has
  and how it is reached mixed, hard to read.
- **`add_node` for a node, `add_machine` for a front**: a node is a machine; what is not one is a partition.

## Amendment, 2026-12-27: the writing of layer stacks is gone

A project can no longer write an environment or a machine as a list of layers: `errand.Env( [ … ] )`, `stack=`, `prepare=`,
`errand.machines[ … ] = [ … ]` and the layer classes that only served that writing are refused, with what to write instead. Layers remain
what errand makes from what is needed and allowed ( `lib/errand/stacks.py` builds them directly, for the tests of the layers ). Those tests are to be
rewritten with `add_env` and `add_machine` one by one, as what they try can be said again; `stacks.py` goes with the last.

Removed with their code, until somebody needs them: Nix, Guix, the `Missing` layer, `prepare=` ( preparing in another allocation or on
another machine ), variables that are a function of the tags, adopting a named conda environment.

Their code is kept, but no declaration reaches it yet; each is to be said again in the new writing:

- an image from one's own `.def` or `Dockerfile`, or a `.sif` of one's own, with its flags, mounts, `pip`, and how it is built
  ( `add_image` names a base and a setup, which errand builds );
- Docker and Podman, as means of a machine;
- `requirements.txt` or `uv.lock` named by a declared environment ( a deduced one reads them, ADR 0054 );
- an MPI launcher of one's own, `Mpi( "srun", … )`;
- warm imports ahead of the runs ( `Preload` );
- a Windows that is already there ( `WindowsBox` ), and the settings of the one errand installs ( its ISO, key, size, provisioning ).
