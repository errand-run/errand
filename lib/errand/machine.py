"""What a machine allows ( ADR 0057 ): how it is reached, where errand keeps its files there, its scheduler, its nodes. What runs there is a
project's to say, and how the one goes on the other is errand's to find."""
from __future__ import annotations

import dataclasses
import re
from dataclasses import dataclass, field

from . import layers as L
from .tools import Cpu, Gpu

NAME = re.compile( r"[A-Za-z0-9][A-Za-z0-9_.\-]*" )


def check_name( name, where: str ):
    if not isinstance( name, str ) or not NAME.fullmatch( name ):
        raise ValueError( f"{where}[ {name!r} ]: a name of letters, digits, `-`, `_` and `.`" )


def had( has, where: str ) -> dict:
    """what is said of a place that has it: `[ errand.Gpu( 2, arch = "sm86" ), errand.Cpu( 64, "avx2" ) ]`, as data"""
    out = { }
    for h in [ has ] if isinstance( has, ( Gpu, Cpu ) ) else list( has or ( ) ):
        if not isinstance( h, ( Gpu, Cpu ) ):
            raise TypeError( f"{where}( has = [ … {h!r} … ] ): what it has: errand.Gpu( 2, arch = \"sm86\", ram = \"48G\" ), errand.Cpu( 64, \"avx2\" )" )
        said = h.had()
        if set( said ) & set( out ):
            raise ValueError( f"{where}( has = … ): two {type( h ).__name__}: one kind of each is said of a place" )
        out.update( said )
    return out


VIA = ( "direct", "image" )


def check_via( via, where: str ):
    if via is not None and via not in VIA:
        raise ValueError( f"{where}( via = {via!r} ): how errand puts an environment there, {' or '.join( map( repr, VIA ) )}" )


@dataclass
class ImageTool:
    """How a machine runs images, where errand cannot see it alone ( ADR 0057 ):

        errand.ImageTool( "singularity", module = "singularity", install = "idrcontmgr cp {image}", run_from = "$SINGULARITY_ALLOWED_DIR" )

    `program`: apptainer or singularity; `module`: what `module load` makes it there; `install`: a command run once an image is there
    ( `{image}`: its path ), for a site that runs images only from a place of its own, which `run_from` says."""
    program : str = "apptainer"
    module  : str | None = None
    install : str | None = None
    run_from: str | None = None

    def __post_init__( self ):
        if self.program not in ( "apptainer", "singularity" ):
            raise ValueError( f"ImageTool( {self.program!r} ): apptainer or singularity" )
        if ( self.install is None ) != ( self.run_from is None ):
            raise ValueError( "ImageTool( install = …, run_from = … ): the two together, a command that puts the image somewhere and that place" )

    def data( self ) -> dict:
        return { k: v for k, v in dataclasses.asdict( self ).items() if v is not None }


class Node:
    """A kind of node of a cluster: which ones, and how they are reached.

        errand.Node( "node22" )                                by the scheduler
        errand.Node( [ "node15", "node17" ], partition = "cpu" )
        errand.Node( ssh = "node14" )                          reached directly

    `has`: what one has. errand asks it of a node it reaches directly; what it sees of another, the first time a run is there, it writes here:

        errand.Node( "node22", has = [ errand.Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ), errand.Cpu( 64, "avx2" ) ] )

    The rest is the scheduler's, over what the machine's `slurm` says: `partition`, `account`, `time`, `qos`, `extra`, …"""

    def __init__( self, names = None, *, ssh = None, has = ( ), vars: dict | None = None, **slurm ):
        known = { f.name for f in dataclasses.fields( L.Slurm ) } - { "nodelist", "gpus", "cpus" }
        for k in slurm:
            if k not in known:
                raise TypeError( f"Node( {k} = … ): not something of a node ( ssh, has, vars ) nor of its scheduler ( {', '.join( sorted( known ) )} )" )
        if ssh is not None and slurm:
            raise ValueError( f"Node( ssh = {ssh!r}, {', '.join( slurm )} = … ): reached directly, it has no scheduler" )
        self.names, self.ssh, self.has, self.vars, self.slurm = names, ssh, had( has, "Node" ), dict( vars or { } ), slurm


@dataclass
class Machine:
    """Where work can run, said once ( `~/.errand/errand-conf.py` ).

        errand.add_machine( "lmo", ssh = "lmo", store = "/data/errand" )

        errand.add_machine( "cinaps", ssh = "cinaps", store = "/workdir2/$USER/errand", slurm = errand.Slurm( ), nodes = {
            "n22": errand.Node( "node22" ),
            "n14": errand.Node( ssh = "node14" ) } )

    `--on cinaps` takes the first of its nodes that suits the run, in the order written; `--on n22`, that one. What it has ( system,
    processor, cards ) is seen there, and not to be said; `has` corrects it.

    An environment goes there as it is built there, or in an image errand makes, which another of one's machines builds where this one
    cannot: where it has no internet and runs images. `via = "image"` or `"direct"` says it instead; `image_tool`, how it runs images
    when that cannot be seen ( `errand.ImageTool` ); `builds = False`, that it makes no image for the others."""
    ssh  : object                                        # a host, or an `errand.Ssh( … )` with what it takes to reach it
    store: object = None                                 # a directory, or an `errand.Store( … )`; unsaid, ~/.cache/errand there
    slurm: L.Slurm | None = None                         # what every allocation is asked with
    nodes: dict = field( default_factory = dict )
    has  : object = ( )
    vars : dict = field( default_factory = dict )        # for everything that runs there
    via  : str | None = None
    image_tool: ImageTool | None = None
    builds: bool = True

    def __post_init__( self ):
        if not isinstance( self.ssh, ( str, L.Ssh ) ) or not self.ssh:
            raise TypeError( f"Machine( ssh = {self.ssh!r} ): the host, as ssh knows it, or an errand.Ssh( … )" )
        if self.slurm is not None and not isinstance( self.slurm, L.Slurm ):
            raise TypeError( f"Machine( slurm = {self.slurm!r} ): an errand.Slurm( … )" )
        self.has = had( self.has, "Machine" )
        check_via( self.via, "Machine" )
        if self.image_tool is not None and not isinstance( self.image_tool, ImageTool ):
            raise TypeError( f"Machine( image_tool = {self.image_tool!r} ): an errand.ImageTool( … )" )
        if not isinstance( self.builds, bool ):
            raise TypeError( f"Machine( builds = {self.builds!r} ): True or False" )
        for name, node in self.nodes.items():
            check_name( name, "Machine( nodes = … )" )
            if not isinstance( node, Node ):
                raise TypeError( f"Machine( nodes = {{ {name!r}: {node!r} }} ): an errand.Node( … )" )
            if node.ssh is None and self.slurm is None:
                raise ValueError( f"Machine( nodes = {{ {name!r}: … }} ): reached by ssh ( Node( ssh = … ) ), or by the machine's scheduler, "
                                  f"which it does not say: Machine( slurm = errand.Slurm( ) )" )

    def reach( self, ssh = None ) -> list:
        """the layers that lead to it, or to the node `ssh`"""
        ssh   = ssh or self.ssh
        store = self.store if self.store is None or isinstance( self.store, L.Store ) else L.Store( self.store )
        return [ ssh if isinstance( ssh, L.Ssh ) else L.Ssh( host = ssh ), *( [ store ] if store else [ ] ) ]

    def places( self, name: str ) -> dict:
        """where a run can be put, by name: the machine, then its nodes -> their layers, and what is said of them"""
        means = { k: v for k, v in { "via": self.via, "image_tool": self.image_tool and self.image_tool.data(),
                                     "builds": None if self.builds else False }.items() if v is not None }   # ( what is said )
        out = { name: ( self.reach() + ( [ self.slurm ] if self.slurm and not self.nodes else [ ] ),
                        { "machine": name, "has": self.has, "vars": self.vars, "nodes": list( self.nodes ), **means } ) }
        for n, node in self.nodes.items():
            layers = self.reach( node.ssh )
            if node.ssh is None:
                layers.append( dataclasses.replace( self.slurm, nodelist = node.names or self.slurm.nodelist, **node.slurm ) )
            out[ n ] = ( layers, { "machine": name, "has": { **self.has, **node.has }, "vars": { **self.vars, **node.vars }, **means } )
        return out
