"""What a machine allows ( ADR 0057 ): how it is reached, where errand keeps its files there, its scheduler, its nodes. What runs there is a
project's to say, and how the one goes on the other is errand's to find."""
from __future__ import annotations

import dataclasses
import re
from dataclasses import dataclass, field

from . import layers as L

NAME  = re.compile( r"[A-Za-z0-9][A-Za-z0-9_.\-]*" )
_CUDA = re.compile( r"\d+(\.\d+)?" )


def check_name( name, where: str ):
    if not isinstance( name, str ) or not NAME.fullmatch( name ):
        raise ValueError( f"{where}[ {name!r} ]: a name of letters, digits, `-`, `_` and `.`" )


def check_cuda( cuda, where: str ):
    if cuda is not None and cuda is not False and not ( isinstance( cuda, str ) and _CUDA.fullmatch( cuda ) ):
        raise ValueError( f"{where}( cuda = {cuda!r} ): the CUDA its driver goes to, as \"13\", or False for none" )


class Node:
    """A kind of node of a cluster: which ones, and what each has.

        errand.Node( "node22", gpus = 2, cuda = "13" )          two cards, whose driver goes to CUDA 13
        errand.Node( [ "node15", "node17" ], cpus = 56 )
        errand.Node( ssh = "node14" )                           reached directly, not by the scheduler

    `gpus`, `cpus`: what one has. A run says what it takes of it ( `needs`, `--cpus` ); through the scheduler, one that does not gets
    the processors that go with its cards, all of them without a card. The rest is the scheduler's, over what the machine's
    `slurm` says: `partition`, `account`, `time`, `qos`, `extra`, …"""

    def __init__( self, names = None, *, ssh = None, gpus: int | None = None, cpus: int | None = None, cuda = None, vars: dict | None = None, **slurm ):
        check_cuda( cuda, "Node" )
        known = { f.name for f in dataclasses.fields( L.Slurm ) } - { "nodelist", "gpus", "cpus" }
        for k in slurm:
            if k not in known:
                raise TypeError( f"Node( {k} = … ): not something of a node ( ssh, gpus, cpus, cuda, vars ) nor of its scheduler ( {', '.join( sorted( known ) )} )" )
        if ssh is not None and slurm:
            raise ValueError( f"Node( ssh = {ssh!r}, {', '.join( slurm )} = … ): reached directly, it has no scheduler" )
        self.names, self.ssh, self.gpus, self.cpus, self.cuda, self.vars, self.slurm = names, ssh, gpus, cpus, cuda, dict( vars or { } ), slurm


@dataclass
class Machine:
    """Where work can run, said once ( `~/.errand/errand-conf.py` ).

        errand.machines[ "lmo" ] = errand.Machine( ssh = "lmo", store = "/data/errand" )

        errand.machines[ "cinaps" ] = errand.Machine( ssh = "cinaps", store = "/workdir2/$USER/errand", slurm = errand.Slurm( ),
            nodes = { "n22": errand.Node( "node22", gpus = 2, cuda = "13" ), "n21": errand.Node( "node21", cpus = 96 ) } )

    `--on cinaps` takes the first of its nodes that suits the run, in the order written; `--on n22`, that one. What errand can see there
    ( system, cards, compilers ) is not to be said; `cuda` corrects it."""
    ssh  : object                                        # a host, or an `errand.Ssh( … )` with what it takes to reach it
    store: object = None                                 # a directory, or an `errand.Store( … )`; unsaid, ~/.cache/errand there
    slurm: L.Slurm | None = None                         # what every allocation is asked with
    nodes: dict = field( default_factory = dict )
    cuda : object = None
    vars : dict = field( default_factory = dict )        # for everything that runs there

    def __post_init__( self ):
        if not isinstance( self.ssh, ( str, L.Ssh ) ) or not self.ssh:
            raise TypeError( f"Machine( ssh = {self.ssh!r} ): the host, as ssh knows it, or an errand.Ssh( … )" )
        if self.slurm is not None and not isinstance( self.slurm, L.Slurm ):
            raise TypeError( f"Machine( slurm = {self.slurm!r} ): an errand.Slurm( … )" )
        check_cuda( self.cuda, "Machine" )
        for name, node in self.nodes.items():
            check_name( name, "Machine( nodes = … )" )
            if not isinstance( node, Node ):
                raise TypeError( f"Machine( nodes = {{ {name!r}: {node!r} }} ): an errand.Node( … )" )
            if node.ssh is None and self.slurm is None:
                raise ValueError( f"Machine( nodes = {{ {name!r}: … }} ): reached by ssh ( Node( ssh = … ) ), or by the machine's scheduler, "
                                  f"which it does not say: Machine( slurm = errand.Slurm( ) )" )
            if node.ssh is None and node.gpus and self.cuda_of( node ) is None:
                raise ValueError( f"Machine( nodes = {{ {name!r}: … }} ): its cards are reached by the scheduler, and cannot be asked about: "
                                  f"say how far their driver goes, Node( …, cuda = \"13\" ), or False for cards that have no CUDA" )

    def reach( self, ssh = None ) -> list:
        """the layers that lead to it, or to the node `ssh`"""
        ssh   = ssh or self.ssh
        store = self.store if self.store is None or isinstance( self.store, L.Store ) else L.Store( self.store )
        return [ ssh if isinstance( ssh, L.Ssh ) else L.Ssh( host = ssh ), *( [ store ] if store else [ ] ) ]

    def places( self, name: str ) -> dict:
        """where a run can be put, by name: the machine, then its nodes -> their layers, and what is said of them"""
        out = { name: ( self.reach() + ( [ self.slurm ] if self.slurm and not self.nodes else [ ] ),
                        { "machine": name, "cuda": self.cuda, "vars": self.vars, "nodes": list( self.nodes ) } ) }
        for n, node in self.nodes.items():
            layers = self.reach( node.ssh )
            if node.ssh is None:
                layers.append( dataclasses.replace( self.slurm, nodelist = node.names or self.slurm.nodelist, **node.slurm ) )
            out[ n ] = ( layers, { "machine": name, "cuda": self.cuda_of( node ), "gpus": node.gpus, "cpus": node.cpus,
                                   "vars": { **self.vars, **node.vars } } )
        return out

    def cuda_of( self, node: Node ):
        """how far the driver of a node goes, False with no card. None: not said, and seen there, when it is reached directly"""
        if node.cuda is None and node.ssh is None and not node.gpus:
            return False
        return self.cuda if node.cuda is None else node.cuda
