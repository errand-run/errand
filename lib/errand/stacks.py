"""An environment said as its layers ( `layers.py` ), outermost first: what errand works out from what a project needs and what
machines allow ( ADR 0057 ). No project writes one: it is how the layers themselves are tried.

    from errand import layers, stacks
    errand.envs[ "box" ] = stacks.Stack( [ layers.Ssh( host = "box" ), layers.Vars( { "WHERE": "there" } ) ] )
"""
from __future__ import annotations

import re

from . import layers as L
from .config import Env
from .tools import SHARE, SIZE


class Stack( Env ):
    """An environment of layers. `needs` is what every run in it takes of the machine, known before anything starts ( ADR 0014 ):
    `{ "gpus": 1, "gpu_ram": "75%", "ram": "16G" }`; the command line is over it. `said`: as `Env` takes it."""

    def __init__( self, layers, needs = None, **said ):
        super().__init__( **said )
        self.stack = list( layers )
        self.needs = dict( needs or { } )
        for name, value in self.needs.items():
            check_need( name, value )
        check_stack( self.stack )


NEEDS = ( "cpus", "ram", "gpus", "gpu_ram", "exclusive" )


def check_need( name, v ):
    if name not in NEEDS:
        raise ValueError( f"needs[ {name!r} ]: one of {', '.join( NEEDS )}" )
    text = str( v )
    fits = isinstance( v, bool ) if name == "exclusive" else v is None or ( SIZE.fullmatch( text ) if name.endswith( "ram" ) else
                                                                          re.fullmatch( r"\d+(\.\d+)?", text ) ) \
        or name == "gpu_ram" and SHARE.fullmatch( text )
    if not fits:
        raise ValueError( f"needs[ {name!r} ] = {v!r}: not a { 'size ( 16G )' if name == 'ram' else 'size or a share ( 40G, 75% )' if name == 'gpu_ram' else 'number' if name != 'exclusive' else 'truth' }" )


def check_stack( stack, where = "" ):
    """What a stack must look like: said where it is written, not on the day somebody first runs in it. A `Store` is said
    to the machine the `Ssh` before it reaches, and takes no place of its own ( ADR 0050 )."""
    for i, layer in enumerate( stack ):
        if isinstance( layer, L.Store ) and not any( isinstance( l, L.Ssh ) for l in stack[ :i ] ):
            raise ValueError( f"a Store with no Ssh before it{where}: here, the store is "
                              f"`errand.local_store = errand.Store( {layer.path!r} )` ( ADR 0050 )" )
    stack = [ l for l in stack if not isinstance( l, L.Store ) ]
    for i, layer in enumerate( stack ):
        kind = type( layer ).__name__
        if isinstance( layer, L.Ssh ) and i:
            raise ValueError( f"Ssh must be the first layer{where}" )
        if isinstance( layer, ( L.Windows, L.WindowsBox ) ) and i and not ( i == 1 and isinstance( stack[ 0 ], L.Ssh ) ):
            raise ValueError( f"{kind} must be the first layer, or follow its Ssh{where}" )
        if isinstance( layer, L.WindowsBox ) and not i:
            raise ValueError( f"WindowsBox must follow the Ssh that reaches the machine{where}" )
        if isinstance( layer, L.Container ) and not getattr( layer, "image", "x" ) and not ( isinstance( layer, L.Apptainer ) and layer.recipe ):
            raise ValueError( f"{kind}( image = ... ) is empty: name the image, or the recipe that builds it" )
        if isinstance( layer, L.Micromamba ) and not ( layer.python or layer.packages or layer.pip or layer.requirements or layer.develop ):
            raise ValueError( f"{kind}( … ) holds nothing: declare what it holds" )
    if sum( isinstance( l, L.Slurm ) for l in stack ) > 1:
        raise ValueError( f"several schedulers{where}: one allocation per list" )
