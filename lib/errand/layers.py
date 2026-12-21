"""Layers: what leads from "run this program" to the actual process, as a project declares it. A stack reads outside-in --
`[ Ssh( … ), Apptainer( … ), Vars( … ) ]` is ssh around apptainer around the command. What each DOES is errand's program's
( `internal/layer` ): here is what can be said of one, and nothing else.

A class of the project's own can give a layer other defaults ( `class Mine( errand.Micromamba ): root_prefix: str = "/opt" `,
a dataclass ); one that defines a method is behaviour, and no declaration ( `declared.py` says so ).
"""
from __future__ import annotations

from dataclasses import dataclass, field


class Layer:
    """What every layer is."""


@dataclass
class Vars( Layer ):
    """Environment variables for the child.

    `values` may be a function of the selected tags, which is how one environment covers a whole dimension instead of being
    split into one per value: `Vars( lambda t: { "FTYPE": t.get( "fp", "64" ) } )`.

    `{root}` in a value is the project's root where the command runs: its copy on a machine reached by `Ssh`, itself here."""
    values: dict | object


@dataclass( init = False )
class ModuleLoad( Layer ):
    """`module load` ( Lmod, environment modules ): how a cluster picks a toolchain. `ModuleLoad( "gcc/13", "openmpi" )`.

    `errand.Module( "cuda/12.8.0", provides = [ errand.Cuda( "12.8" ) ] )`, in the `tools` of a machine ( ADR 0057 ): a module there,
    and what it provides in the words of an environment, `[ ]` for nothing; unsaid, errand reads it from its name. errand writes what
    it found the modules it knows provide, loaded one by one."""
    names   : list
    provides: list | None = None

    def __init__( self, *names, provides = None ):
        self.names, self.provides = list( names ), provides
        if provides is not None and ( len( names ) != 1 or not isinstance( provides, ( list, tuple ) ) or
                                      not all( hasattr( p, "data" ) or type( p ).__name__ == "Compiler" for p in provides ) ):
            raise TypeError( f"Module( {', '.join( map( repr, names ) )}, provides = {provides!r} ): one module, and a list of modules of an "
                             f"environment, [ errand.Julia( \"1.11.6\" ) ]" )

    def provided( self ) -> list | None:
        """what it is said to provide, as errand's program reads it"""
        if self.provides is None:
            return None
        fields = ( "name", "version", "cpp", "c" )
        return [ { "tool": type( p ).__name__, **{ f: getattr( p, f ) for f in fields if getattr( p, f, None ) },
                   **( { "packages": p.module_packages } if getattr( p, "module_packages", None ) else { } ) } for p in self.provides ]

    def tool( self ) -> list:
        """as the `tools` of a machine say it"""
        p = self.provided()
        return [ { "name": n, **( { "provides": p } if p is not None else { } ) } for n in self.names ]


@dataclass
class Nix( Layer ):
    """`nix develop <flake> -c …`."""
    flake: str = "."
    shell: str | None = None


@dataclass
class Guix( Layer ):
    """`guix shell -m <manifest> -- …`."""
    manifest: str | None = None
    packages: list = field( default_factory = list )


@dataclass
class Mpi( Layer ):
    """How the place starts several processes of one program: `mpiexec -n N`. Without this layer, the launcher is the
    `mpiexec` beside the interpreter of the place, else the one on its PATH. A cluster names its own:
    `Mpi( "srun", np = "--ntasks" )`."""
    launcher: str = "mpiexec"
    np      : str = "-n"                                 # the flag giving the number of processes
    flags   : list = field( default_factory = list )      # e.g. [ "--oversubscribe" ] for Open MPI


class Preload( Layer ):
    """Runs forked from a process that has already imported ( ADR 0005, step 7 ).

        errand.Preload( "torch", "jax" )      these, imported ahead, and what runs use ( learn )
        errand.Preload( learn = False )        nothing but what is named

    Each run is a fork of that process: a copy of its own, nothing left over from the one before; the project's own modules
    are always read again."""

    def __init__( self, *modules, learn = True ):
        self.modules, self.learn = list( modules ), bool( learn )

    def __repr__( self ):
        return f"Preload( {', '.join( map( repr, self.modules ) )}, learn = {self.learn} )"


# ── an interpreter ───────────────────────────────────────────────────────────

@dataclass
class Venv( Layer ):
    """An interpreter that is there: a venv's python, or any installed one. errand never builds it ( ADR 0044 ): a venv of
    errand's is a `Uv` one."""
    python      : str = "python"


@dataclass
class Micromamba( Layer ):
    """A conda environment ( ADR 0044 ). Declared by its contents, it is errand's: resolved where it runs, written down in
    `errand-envs.lock`, built in errand's store and never changed once built. Only named, it is the user's, used as it is."""
    name        : str = ""          # a label for an environment of errand's; the environment itself for one of the user's
    python      : str | None = None
    channels    : list = field( default_factory = lambda: [ "conda-forge" ] )
    packages    : list = field( default_factory = list )
    requirements: str | None = None
    pip         : list = field( default_factory = list )
    # the packages one works on ( `"../sdot"`, `"../sdot[viz]"` ): installed `-e` in an overlay of the project, their
    # dependencies in the environment
    develop     : list = field( default_factory = list )
    cuda        : bool | None = None    # False: the builds for the CPU, even on a machine with a card
    root_prefix : str | None = None     # where `-n <name>` resolves, for an environment of the user's
    executable  : str | None = None     # a micromamba to use instead of errand's own


@dataclass
class Conda( Micromamba ):
    """The same thing through `conda`."""


@dataclass
class Uv( Layer ):
    """A venv of errand's ( ADR 0044 ), made by uv in errand's store and never changed once built. Without packages of its
    own, it is the project's environment, as its `uv.lock` says ( the project itself installed `-e` over it ); with them,
    they are resolved for every platform and written down in `errand-envs.lock`."""
    name        : str = ""          # a label
    python      : str | None = None
    requirements: str | None = None
    pip         : list = field( default_factory = list )
    develop     : list = field( default_factory = list )    # the packages one works on, `-e` in an overlay
    # A directory of the project whose `uv.lock` or `pyproject.toml` says the environment, with what its tests take ( ADR 0054 )
    project     : str | None = None


# ── a container ──────────────────────────────────────────────────────────────

class Container( Layer ):
    """An image the command runs in, with its own interpreter."""


@dataclass
class Apptainer( Container ):
    # with a recipe, optional: the image is then in errand's directory of the machine, named by what it is made of
    image : str = ""
    recipe: str | None = None
    flags : list = field( default_factory = list )
    mounts: dict = field( default_factory = dict )
    pip   : list = field( default_factory = list )
    # How the IMAGE is built. `fakeroot` builds without root on a host that allows it; `scratch` is a directory with room:
    # apptainer unpacks whole layers, and the default /tmp is where a build dies halfway on a shared machine.
    fakeroot   : bool = False
    scratch    : str | None = None
    build_flags: list = field( default_factory = list )
    # A machine without internet cannot build an image whose recipe downloads anything: `build_on` is one that can ( an
    # `Ssh`, or an environment, of the same architecture ); the image is built there and carried to where it runs. `install`
    # is a shell line run where it runs once it is there ( `{image}`: its path in the project ), for a site that only
    # executes images from a place of its own -- and `run_from` is then the image as entered, expanded by the shell. `exe`:
    # `singularity` where that is what the site calls it. `module`: what `module load` makes it there.
    build_on   : object = None
    install    : str | None = None
    run_from   : str | None = None
    exe        : str = "apptainer"
    module     : str | None = None
    # in the `tools` of a machine, what errand saw of it: where it is, its version, how it builds an image there ( `fakeroot`, in a
    # namespace of one's own; `sudo`; `none` )
    path       : str | None = None
    version    : str | None = None
    build      : str | None = None

    BUILDS = ( "fakeroot", "sudo", "none" )

    def tool( self ) -> dict:
        """as one of the `tools` of a machine ( ADR 0057 ): how it runs images, `errand.Singularity( module = "singularity" )`"""
        said = { f: getattr( self, f ) for f in ( "image", "recipe", "flags", "mounts", "pip", "build_on" ) if getattr( self, f ) }
        if said:
            raise ValueError( f"{type( self ).__name__}( {', '.join( said )} = … ): what runs an image, in the `tools` of a machine; "
                              f"which image is errand's to make" )
        if ( self.install is None ) != ( self.run_from is None ):
            raise ValueError( f"{type( self ).__name__}( install = …, run_from = … ): the two together, a command that puts the image somewhere "
                              f"and that place" )
        if self.build is not None and self.build not in self.BUILDS:
            raise ValueError( f"{type( self ).__name__}( build = {self.build!r} ): how it builds an image there, "
                              f"{' or '.join( map( repr, self.BUILDS ) )}" )
        return { k: v for k, v in { "program": self.exe, "module": self.module, "install": self.install, "run_from": self.run_from,
                                    "path": self.path, "version": self.version, "build": self.build }.items() if v }


@dataclass
class Singularity( Apptainer ):
    """Apptainer, by the name a site gives it."""
    exe        : str = "singularity"


@dataclass
class Docker( Container ):
    """A container, run through the docker CLI. `user` defaults to the caller's own: a run writes its results into the
    project, and a daemon-backed container writes them as root unless told otherwise."""
    image : str = ""
    recipe: str | None = None
    flags : list = field( default_factory = list )
    mounts: dict = field( default_factory = dict )
    pip   : list = field( default_factory = list )
    engine: str = "docker"
    user  : str | None = "caller"


@dataclass
class Podman( Docker ):
    """The same, rootless: it already runs as the caller."""
    engine: str = "podman"
    user  : str | None = None


# ── a batch system ───────────────────────────────────────────────────────────

@dataclass
class Slurm( Layer ):
    """A batch allocation, kept warm a moment and shared by the commands that fit in it; `sbatch` under `--batch`.

    EVERYTHING IS OPTIONAL, `partition` included: what is not stated is not passed, and Slurm applies its own default.

    Declaring a partition ( ADR 0057 ), `front` is the machine whose scheduler it is: `errand.add_partition( "jz-h100", access =
    errand.Slurm( "jz", partition = "gpu_p6", account = "vst@h100" ) )`."""
    front    : str | None = None
    partition: str | None = None
    nodes    : int | None = None
    cpus     : int | None = None
    gpus     : int | None = None
    time     : str | None = None
    account  : str | None = None
    nodelist : str | list | None = None   # `node15`, `node[1-4]` or [ "node15", "node16" ]
    # A name; or a table, for the clusters whose qos is a matter of how long the job is -- up to which time, which name,
    # the last one for anything longer: [ ( "2:00:00", "dev" ), ( "20:00:00", "normal" ), ( None, "long" ) ]
    qos      : object = None
    # Waiting through `sbatch`, the job asked how it is going every `watch` seconds at most: for a cluster that does not
    # keep a connection open as long as the queue and the job last. Needs a time ( here, or `--time` ).
    watch    : float | None = None
    # How the ranks of a run that asks for several are spread over the nodes. Their number is the run's.
    ntasks_per_node: int | None = None
    # The plugin `srun` starts the ranks with ( `srun --mpi=` ). None: the one the MPI of the environment speaks.
    mpi      : str | None = None
    extra    : list = field( default_factory = list )
    # How long an allocation nothing uses is held ( "30m" ). None: a minute, for the next command; `0`: one job per command.
    keep_alive: str | float | None = None
    # What is asked of Slurm for the allocation, apart from the commands it serves ( ADR 0009 ): `{ "time": "2:00:00" }`.
    # Its keys are this layer's own.
    allocation: dict | None = None

    TASK_FLAGS = ( "--ntasks", "-n", "--ntasks-per-node" )

    def __post_init__( self ):
        for flag in self.extra:
            word = str( flag ).split( "=" )[ 0 ]
            if word in self.TASK_FLAGS or ( word.startswith( "-n" ) and word[ 2: ].isdigit() ):
                raise ValueError( f"Slurm( extra = [ {flag!r} ] ): how many processes is the run's to say ( `--ranks 8`, or "
                                  f"`ranks = 8` on the entry ), and how they spread over the nodes is "
                                  f"`Slurm( ntasks_per_node = … )`" )


# ── another machine ──────────────────────────────────────────────────────────

@dataclass
class Ssh( Layer ):
    """Must be the first layer. Everything after it runs on `host`.

    `options` are passed to ssh: a port, an identity file. `user` and `jump` say what a `~/.ssh/config` entry would ( `User`,
    `ProxyJump` ), so that an environment file works for whoever has none: `jump` is a host or a list of them, gone through
    in order, and ends up in `options` as `-J`.

    How a machine is reached ( ADR 0057 ), it says no host: `errand.add_machine( "lmo", access = errand.Ssh() )` goes to `lmo`;
    `hostname` says another; `jump` may name one of one's machines."""
    host   : str | None = None
    python : str = "python3"
    options: list = field( default_factory = list )
    also   : list = field( default_factory = list )   # sibling checkouts the work needs, pushed with the project
    # Where errand writes for the project over there ( runs, builds, state ): a scratch disk, say. The project's copy then
    # holds a link to it, by its usual name.
    errand_outputs_directory: str | None = None
    # what the `Store` layer after it says ( ADR 0050 ): errand's store on that machine. Written by errand, never by hand
    store  : str | None = None
    user   : str | None = None
    jump   : str | list | None = None
    # A machine shared with others ( ADR 0028 §7 ): what errand keeps there goes sooner, no port kept. None: as the machine
    # says ( Slurm there: shared ).
    shared : bool | None = None
    # gone ( ADR 0046 ): said so, with what to write
    root   : str | None = None
    cache  : str | None = None
    hostname: str | None = None                       # the host of a machine reached by it, `host` once it is lowered

    def __post_init__( self ):
        for gone in ( "cache", "store" ):
            if getattr( self, gone ) is not None:
                raise ValueError( f"Ssh( {gone} = {getattr( self, gone )!r} ) is now a layer after it: "
                                  f"`errand.Ssh( host = {self.host!r} ), errand.Store( {getattr( self, gone )!r} )`, errand's store "
                                  f"on that machine ( ADR 0050 )" )
        if self.root is not None:
            raise ValueError( f"Ssh( root = {self.root!r} ) is gone: each run runs in a place of its own, in errand's store "
                              f"on that machine ( ADR 0046 ). Remove it; to put the store on a disk with room, a layer "
                              f"`errand.Store( \"/data/errand\" )` after the Ssh, say ( ADR 0050 )" )
        if self.host:
            self.reached()

    def reached( self ):
        """`user` and `jump` said as ssh takes them, once the host is known"""
        if self.user and "@" not in self.host:
            self.host = f"{self.user}@{self.host}"
        if self.jump:
            hops = [ self.jump ] if isinstance( self.jump, str ) else list( self.jump )
            self.options = [ "-J", ",".join( hops ), *self.options ]
        self.user = self.jump = None


@dataclass
class StoreDir:
    """A directory of a `Store`, with its qualities ( ADR 0050 ): `fast`, read quickly; `purged`, the system may remove from
    it; `max`, what errand allows itself there ( `"15G"` ). `~` and `$NAME` are read on the machine."""
    path  : str
    fast  : bool = False
    purged: bool = False
    max   : str | None = None


@dataclass( init = False )
class Store( Layer ):
    """errand's store on the machine the layers before it reach ( ADR 0050 ): environments and images, the places the runs
    run in and their builds, copies of data, the tools' caches. `Store( "/data/errand" )` after an `Ssh`; a machine reached
    with none keeps it in `~/.cache/errand`. Here, it is `errand.local_store`.

    Each argument is a `StoreDir`; a string alone is one with no quality, and the qualities given here are those of the
    first. `~` and `$NAME` are read on that machine: `Store( "/workdir2/$USER/errand" )` holds for whoever runs it."""
    dirs: list

    def __init__( self, first, *more, fast = False, purged = False, max = None ):
        dirs = [ d if isinstance( d, StoreDir ) else StoreDir( d ) for d in ( first, *more ) ]
        if not all( isinstance( d.path, str ) and d.path.strip() for d in dirs ):
            raise ValueError( f"Store( {first!r}, … ): each directory is a path, or a StoreDir" )
        if fast or purged or max is not None:
            d = dirs[ 0 ]
            dirs[ 0 ] = StoreDir( d.path, fast = fast or d.fast, purged = purged or d.purged, max = max if max is not None else d.max )
        if len( dirs ) > 1:
            raise ValueError( f"Store( {dirs[ 0 ].path!r}, {dirs[ 1 ].path!r}, … ): a store of several directories comes later "
                              f"( ADR 0050, step 4 ); one for now" )
        self.dirs = [ { k: v for k, v in vars( d ).items() if v not in ( None, False ) } for d in dirs ]

    @property
    def path( self ) -> str:
        return self.dirs[ 0 ][ "path" ]


@dataclass
class Windows( Layer ):
    """A Windows errand installs, boots under QEMU, and lets go of. First, or right after the `Ssh` that leads to the machine
    that boots it. Everything after it runs there. Most declarations name none of its fields."""
    iso      : str | None = None     # a path or a URL; None is the evaluation, which needs no licence for 180 days
    key      : str | None = None     # a product key; None is the evaluation, which needs none
    index    : int = 1               # which image of the ISO: 1 is Server Core on the evaluation
    cpus     : int = 4
    ram      : str = "8G"
    disk     : str = "64G"           # grows as it is written, up to this
    msvc     : bool = True           # the build tools, and vcvars64 before every command
    python   : str = "3.13.16"       # that python.org release, on its PATH
    provision: list = field( default_factory = list )   # PowerShell: a `.ps1` of the project, or a line
    fetch    : list = field( default_factory = list )   # what to bring back after each command
    also     : list = field( default_factory = list )   # sibling checkouts the work needs ( `../loom` )
    # how long it stays up once nothing uses it -- and only while nobody needs its cores
    keep     : str = "5m"
    data     : str | None = "32G"    # a disk kept from one boot to the next, as E:, where the project lands; None:
                                     # everything is C:, reset at each boot
    root     : str | None = None     # where the project goes


@dataclass
class WindowsBox( Layer ):
    """A Windows that is there, right after the `Ssh` that reaches it: everything after it runs there. What errand puts on it
    is all in `C:\\errand`. `python`: None runs the one the machine has; "3.13.1" has uv install that one. `msvc`: vcvars64
    before every command, the Build Tools being there."""
    python   : str | None = None
    msvc     : bool = False
    provision: list = field( default_factory = list )   # PowerShell, run by `errand setup`: a `.ps1` of the project, or a line
    fetch    : list = field( default_factory = list )
    also     : list = field( default_factory = list )
    root     : str | None = None                        # where the project goes; C:/errand/work/<project name>


@dataclass
class Missing( Layer ):
    """Stands for what this machine lacks to reach the environment: a package that declares environments for its users
    declares this one rather than nothing; selecting it stops with `what` is lacking and `hint`, what to write and where."""
    what: str
    hint: str | None = None


CLASSES = { c.__name__: c for c in list( globals().values() ) if isinstance( c, type ) and issubclass( c, Layer )
            and c not in ( Layer, Container ) }


def first( stack, kind ):
    """the first layer of a kind in a stack, or None"""
    return next( ( l for l in stack if isinstance( l, kind ) ), None )


def ssh_of( stack ):
    return first( stack, Ssh )


def vm_of( stack ):
    return first( stack, ( Windows, WindowsBox ) )


def container_of( stack ):
    return first( stack, Container )


def missing_of( stack ):
    return first( stack, Missing )
