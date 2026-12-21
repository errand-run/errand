"""What a machine allows ( ADR 0057 ): a real computer, how it is reached, where errand keeps its files there, its hardware and the tools
it has. What runs there is a project's to say, and how the one goes on the other is errand's to find.

    errand.add_machine( "cinaps", access = errand.Ssh(), store = "/workdir2/$USER/errand", computes = False )
    errand.add_partition( "cinaps-nodes", access = errand.Slurm( "cinaps" ) )
    errand.add_machine( "node*", access = errand.Partition( "cinaps-nodes" ) )

How these become the places a run goes to is `places.py`'s.
"""
from __future__ import annotations

import re
from dataclasses import dataclass, field

from . import layers as L
from .tools import Cpu, Gpu

NAME = re.compile( r"[A-Za-z0-9][A-Za-z0-9_.\-]*" )
PATTERN = re.compile( r"[A-Za-z0-9*][A-Za-z0-9_.\-*]*" )


def check_name( name, where: str, pattern = False ):
    if not isinstance( name, str ) or not ( PATTERN if pattern else NAME ).fullmatch( name ):
        more = ", `-`, `_` and `.`" + ( ", `*` for any" if pattern else "" )
        raise ValueError( f"{where}[ {name!r} ]: a name of letters, digits{more}" )


def is_pattern( name: str ) -> bool:
    return "*" in name


VIA = ( "direct", "image" )


def check_via( via, where: str ):
    """`direct`, `image`, or the name of an image one declares ( `add_image`, which may come later in the files )"""
    if via is not None and ( not isinstance( via, str ) or via not in VIA and not NAME.fullmatch( via ) ):
        raise ValueError( f"{where}( via = {via!r} ): how errand puts an environment there, {' or '.join( map( repr, VIA ) )}, "
                          f"or the name of an image of `errand.add_image`" )


@dataclass
class Qemu:
    """What boots the Windows errand installs, in a machine's tools: `qemu-system-x86_64` and `qemu-img`, on an x86-64 machine with
    hardware virtualization. An environment of `system = "windows"` goes to a machine that has it. `path`, `version`: as errand saw them"""
    path   : str | None = None
    version: str | None = None


@dataclass
class Sudo:
    """`sudo` runs there without a password: what is missing is said with it, `sudo apt install …`. errand installs nothing by itself"""


@dataclass
class Apt:
    """What installs the system's packages there, for errand to say what to install"""


@dataclass
class Dnf( Apt ):
    pass


@dataclass
class Brew( Apt ):
    pass


@dataclass
class Compiler:
    """A compiler of the machine, as errand found it: `Compiler( "g++", path = "/usr/bin/g++", version = "13.3.0", cpp = 23, c = 17 )`, the
    newest norms of C++ and of C it accepts ( C: the compiler of the same family beside it ). In a module's `provides`, without its path"""
    name   : str
    path   : str | None = None
    version: str | None = None
    cpp    : int | None = None
    c      : int | None = None

    def __post_init__( self ):
        if not isinstance( self.name, str ) or not self.name:
            raise TypeError( f"Compiler( {self.name!r} ): its program, \"g++\" or \"clang++\"" )
        for norm in ( self.cpp, self.c ):
            if norm is not None and not isinstance( norm, int ):
                raise TypeError( f"Compiler( {self.name!r}, … {norm!r} … ): a norm is a number, cpp = 23" )


INSTALLED = ( L.Apptainer, L.ModuleLoad, Qemu, Sudo, Apt, Compiler )


def seen_of( tool ) -> list[ dict ]:
    """what errand writes of something installed, as its program compares it with what it sees ( `project.Installed` )"""
    if isinstance( tool, L.ModuleLoad ):
        p = tool.provided()
        return [ { "kind": "Module", "name": n, **( { "provides": p } if p is not None else { } ) } for n in tool.names ]
    said = { f: getattr( tool, f, None ) for f in ( "name", "path", "version", "build", "cpp", "c" ) }
    return [ { "kind": type( tool ).__name__, **{ k: v for k, v in said.items() if v } } ]


SYSTEMS = ( "windows", )


def check_system( system, where: str ):
    if system is not None and system not in SYSTEMS:
        raise ValueError( f"{where}( system = {system!r} ): the system its runs need, other than the machine's own: {' or '.join( map( repr, SYSTEMS ) )}" )


@dataclass
class Partition:
    """How a machine behind a scheduler is reached: by the partition it is in, `errand.Partition( "cinaps-nodes" )`"""
    name: str

    def __post_init__( self ):
        check_name( self.name, "Partition" )


def hardware_of( items, where: str ) -> dict:
    """what is said of a machine's hardware: `[ errand.Gpu( 2, arch = "sm86" ), errand.Cpu( 64, "avx2" ) ]`, as data; the first of each
    kind wins"""
    out = { }
    for h in items:
        if not isinstance( h, ( Gpu, Cpu ) ):
            raise TypeError( f"{where}( hardware = [ … {h!r} … ] ): errand.Gpu( 2, arch = \"sm86\", ram = \"48G\" ), errand.Cpu( 64, \"avx2\" )" )
        for kind, said in h.had().items():
            out.setdefault( kind, said )
    return out


def asks( items ) -> bool:
    """whether something said is to be filled by errand: a `"?"`"""
    return any( h.asks() for h in items if isinstance( h, ( Gpu, Cpu ) ) )


def image_tool_of( items, where: str ) -> dict | None:
    """how a machine runs images, from its tools: the first `errand.Apptainer( … )` or `errand.Singularity( … )`"""
    for t in items:
        if not isinstance( t, INSTALLED ):
            raise TypeError( f"{where}( tools = [ … {t!r} … ] ): what is installed there: errand.Apptainer( … ), errand.Singularity( … ), "
                             f"errand.Module( … ), errand.Qemu( … ), errand.Compiler( … ), errand.Sudo(), errand.Apt(), errand.Dnf(), errand.Brew()" )
    return next( ( t.tool() for t in items if isinstance( t, L.Apptainer ) ), None )


def modules_of( items ) -> list:
    """the modules of a cluster among a machine's tools ( `errand.Module( "cuda/12.8.0", provides = [ errand.Cuda( "12.8" ) ] )` ), the first of a name
    winning"""
    out = { }
    for m in items:
        if isinstance( m, L.ModuleLoad ):
            for d in m.tool():
                out.setdefault( d[ "name" ], d )
    return list( out.values() )


def listed( value, what: str, where: str ) -> list:
    if not isinstance( value, ( list, tuple ) ):
        raise TypeError( f"{where}( {what} = {value!r} ): a list, `{what} = [ … ]`" )
    return list( value )


@dataclass
class Declared:
    """What one says of a machine or a partition. `seen_hardware`, `seen_tools`: what errand wrote between its marks"""
    access  : object = None
    store   : object = None                 # a directory, or an `errand.Store( … )`; unsaid, that of the machine one goes through
    hardware: list = field( default_factory = list )
    tools   : list = field( default_factory = list )
    via     : str | None = None
    builds  : bool | None = None
    vars    : dict = field( default_factory = dict )   # for everything that runs there
    seen_hardware: list = field( default_factory = list )
    seen_tools   : list = field( default_factory = list )
    file         : str | None = None                   # where it is declared: where errand writes what it sees

    KIND = ""

    def __post_init__( self ):
        where = self.KIND
        self.hardware, self.tools = listed( self.hardware, "hardware", where ), listed( self.tools, "tools", where )
        hardware_of( self.hardware + self.seen_hardware, where )
        image_tool_of( self.tools + self.seen_tools, where )
        if self.store is not None and not isinstance( self.store, ( str, L.Store ) ):
            raise TypeError( f"{where}( store = {self.store!r} ): a directory, or an errand.Store( … )" )
        check_via( self.via, where )
        if self.builds is not None and not isinstance( self.builds, bool ):
            raise TypeError( f"{where}( builds = {self.builds!r} ): True or False" )
        if not isinstance( self.vars, dict ):
            raise TypeError( f"{where}( vars = {self.vars!r} ): a dict" )

    def store_layer( self ) -> L.Store | None:
        return self.store if self.store is None or isinstance( self.store, L.Store ) else L.Store( self.store )


@dataclass
class Machine( Declared ):
    """A real computer: how it is reached, what errand keeps there, what it has and what is installed on it.

        errand.add_machine( "lmo", access = errand.Ssh(), store = "/data/errand" )
        errand.add_machine( "node*", access = errand.Partition( "cinaps-nodes" ) )

    `access`: `errand.Ssh( hostname = …, jump = …, user = … )`, the host its name unsaid; or `errand.Partition( … )` for a node behind a
    scheduler. A machine reached through another ( a jump, a partition ) takes what that one says of `store`, `tools`, `via` and `vars`.
    `hardware`, `tools`: errand writes what it sees between marks, the first time and when it changes; what one writes outside them wins.
    `computes = False`: a front, where nothing runs: `--on cinaps` takes the first machine reached through it that suits."""
    computes: bool = True

    KIND = "Machine"

    def __post_init__( self ):
        if self.access is not None and not isinstance( self.access, ( L.Ssh, Partition ) ):
            raise TypeError( f"Machine( access = {self.access!r} ): errand.Ssh( … ), or errand.Partition( … ) for a node behind a scheduler" )
        if not isinstance( self.computes, bool ):
            raise TypeError( f"Machine( computes = {self.computes!r} ): True or False" )
        super().__post_init__()


@dataclass
class Group( Declared ):
    """A partition: nodes alike that a scheduler chooses among, `errand.add_partition( "jz-h100", access = errand.Slurm( "jz", partition =
    "gpu_p6" ) )`. `--on jz-h100` takes one of them, `--nodes 2` two; `hardware` is that of one.
    `modules = [ "arch/h100" ]`: loaded before any other module on its nodes, which makes the others there -- wherever something runs
    there, and when errand looks at what modules they have."""
    modules: list = field( default_factory = list )

    KIND = "add_partition"

    def __post_init__( self ):
        if not isinstance( self.access, L.Slurm ) or not self.access.front:
            raise TypeError( f"add_partition( access = {self.access!r} ): the scheduler of a machine, errand.Slurm( \"jz\", partition = … )" )
        check_name( self.access.front, "Slurm" )
        self.modules = listed( self.modules, "modules", self.KIND )
        if not all( isinstance( m, str ) and m and not m.isspace() for m in self.modules ):
            raise TypeError( f"add_partition( modules = {self.modules!r} ): the names of modules loaded before any other, [ \"arch/h100\" ]" )
        super().__post_init__()
