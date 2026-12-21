"""The places a run can go to, from the machines and partitions one declared ( ADR 0057 ): for each, the layers that lead there and what
is said of it, for errand's program.

A machine is reached by ssh, or through a partition, which is reached by the scheduler of another machine: the chain is followed, and a
machine takes what the one it goes through says of its store, its tools, how environments go there and its variables, unless it says
otherwise. A name with a `*` stands for each machine whose name it matches; one declared by its own name completes it.
"""
from __future__ import annotations

import dataclasses
import fnmatch
from dataclasses import dataclass, field

from . import layers as L
from .machine import Group, Machine, Partition, Qemu, asks, hardware_of, image_tool_of, is_pattern, modules_of, seen_of


@dataclass
class Reached:
    """how a declared name is reached, and what it takes from what it goes through"""
    layers : list
    through: list                                     # the names gone through, nearest first
    store  : L.Store | None = None
    tools  : list = field( default_factory = list )
    via    : str | None = None
    vars   : dict = field( default_factory = dict )
    modules_first: list = field( default_factory = list )   # of a partition: what is loaded before any other module


def places( declared: dict ) -> dict:
    """name -> ( the layers that lead there, what is said of it; None for a list of layers ), in the order they are declared"""
    return Lowering( declared ).all()


class Lowering:
    def __init__( self, declared: dict ):
        self.declared, self.reached, self.going = declared, { }, set()

    def all( self ) -> dict:
        out = { }
        for name, d in self.declared.items():
            if isinstance( d, ( Machine, Group ) ):
                d = self.completed( name, d )
                out[ name ] = ( self.of( name ).layers, self.offer( name, d ) )
            else:
                out[ name ] = ( d, None )
        return out

    # ── what is said ──────────────────────────────────────────────────────────

    def completed( self, name: str, d ):
        """a machine declared by its name, with what a `*` that matches it says and it does not"""
        like = self.pattern_of( name ) if isinstance( d, Machine ) and not is_pattern( name ) else None
        if like is None:
            return d
        return dataclasses.replace( d, access = d.access or like.access, store = d.store or like.store,
                                    hardware = d.hardware or like.hardware, tools = d.tools or like.tools, via = d.via or like.via,
                                    builds = like.builds if d.builds is None else d.builds, vars = { **like.vars, **d.vars },
                                    computes = d.computes and like.computes )

    def pattern_of( self, name: str ) -> Machine | None:
        return next( ( d for n, d in self.declared.items() if isinstance( d, Machine ) and is_pattern( n ) and fnmatch.fnmatchcase( name, n ) ), None )

    def offer( self, name: str, d ) -> dict:
        r = self.of( name )
        tools = d.tools or r.tools
        modules = modules_of( tools ) + [ { **m, "seen": True } for m in modules_of( d.seen_tools ) ]
        said = { "via": d.via or r.via, "image_tool": image_tool_of( tools + d.seen_tools, d.KIND ), "modules": modules or None,
                 "builds": False if d.builds is False else None, "computes": False if getattr( d, "computes", True ) is False else None,
                 "kind": "partition" if isinstance( d, Group ) else "pattern" if is_pattern( name ) else None,
                 "modules_first": getattr( d, "modules", None ) or r.modules_first or None, "asks": asks( d.hardware ) or None, "qemu": True if any( isinstance( t, Qemu ) for t in tools + d.seen_tools ) else None }
        return { "machine": name, "through": r.through, "has": hardware_of( d.hardware, d.KIND ), "seen": hardware_of( d.seen_hardware, d.KIND ),
                 "seen_tools": [ x for t in d.seen_tools for x in seen_of( t ) ],
                 "said_tools": [ x for t in tools for x in seen_of( t ) ], "vars": { **r.vars, **d.vars }, "nodes": self.reached_through( name ), "file": d.file,
                 **{ k: v for k, v in said.items() if v is not None } }

    def reached_through( self, name: str ) -> list:
        """what a front where nothing runs sends a run to, in the order it is declared: a machine declared by its name; for a name with a
        `*`, its partition, which the scheduler chooses in; a partition none is declared through"""
        d = self.declared[ name ]
        if not isinstance( d, Machine ) or d.computes:
            return [ ]
        out = [ ]
        for n, o in self.declared.items():
            if not isinstance( o, ( Machine, Group ) ) or n == name or name not in self.of( n ).through:
                continue
            if is_pattern( n ):
                n = self.of( n ).through[ 0 ]
            elif isinstance( o, Group ) and any( self.of( m ).through[ :1 ] == [ n ] for m, x in self.declared.items() if isinstance( x, Machine ) ):
                continue
            if n not in out:
                out.append( n )
        return out

    # ── how it is reached ─────────────────────────────────────────────────────

    def of( self, name: str ) -> Reached:
        if name not in self.reached:
            if name in self.going:
                raise ValueError( f"machines: {name!r} is reached through itself" )
            self.going.add( name )
            d = self.completed( name, self.declared[ name ] )
            self.reached[ name ] = self.by_scheduler( name, d ) if isinstance( d, Group ) else self.by_partition( name, d ) \
                if isinstance( d.access, Partition ) else self.by_ssh( name, d )
            self.going.discard( name )
        return self.reached[ name ]

    def by_ssh( self, name: str, d: Machine ) -> Reached:
        if is_pattern( name ):
            raise ValueError( f"add_machine( {name!r} ): a name with `*` stands for nodes behind a scheduler, access = errand.Partition( … )" )
        ssh = d.access or L.Ssh()
        jump, hops, out = ssh.jump, None, Reached( [ ], [ ] )
        if isinstance( jump, str ) and isinstance( self.declared.get( jump ), Machine ):
            out = self.taken( self.of( jump ), [ jump ] )
            first = out.layers[ 0 ]
            hops = [ *self.hops_of( first ), first.host ]
        if not ssh.host:                                   # ( an `Ssh( host = … )` is a layer already, its jump a host )
            ssh = dataclasses.replace( ssh, host = ssh.hostname or name, hostname = None, jump = hops or jump )
        store = d.store_layer() or out.store
        return dataclasses.replace( out, layers = [ ssh, *( [ store ] if store else [ ] ) ], store = store )

    def by_partition( self, name: str, d: Machine ) -> Reached:
        group = self.declared.get( d.access.name )
        if not isinstance( group, Group ):
            raise ValueError( f"add_machine( {name!r}, access = Partition( {d.access.name!r} ) ): no add_partition( {d.access.name!r}, … )" )
        out = self.taken( self.of( d.access.name ), [ d.access.name ] )
        *lead, slurm = out.layers
        slurm = slurm if is_pattern( name ) else dataclasses.replace( slurm, nodelist = name )
        return self.stored( dataclasses.replace( out, layers = [ *lead, slurm ] ), d )

    def by_scheduler( self, name: str, d: Group ) -> Reached:
        front = d.access.front
        if not isinstance( self.declared.get( front ), Machine ):
            raise ValueError( f"add_partition( {name!r}, access = Slurm( {front!r} ) ): no add_machine( {front!r}, … )" )
        out = self.taken( self.of( front ), [ front ] )
        out.layers = [ *out.layers, dataclasses.replace( d.access, front = None ) ]
        return self.stored( out, d )

    # ── what goes along ───────────────────────────────────────────────────────

    def taken( self, r: Reached, names: list ) -> Reached:
        """what is taken of what one goes through: its layers, and what it says of the rest"""
        d = self.declared[ names[ 0 ] ]
        return Reached( layers = list( r.layers ), through = [ *names, *r.through ], store = r.store, tools = d.tools or r.tools,
                        via = d.via or r.via, vars = { **r.vars, **d.vars }, modules_first = getattr( d, "modules", None ) or r.modules_first )

    @staticmethod
    def stored( r: Reached, d ) -> Reached:
        """the store a machine says, in place of the one it would take"""
        store = d.store_layer()
        if store is None:
            return r
        r.layers = [ store if isinstance( l, L.Store ) else l for l in r.layers ]
        if not any( isinstance( l, L.Store ) for l in r.layers ):
            r.layers.insert( 1, store )
        r.store = store
        return r

    @staticmethod
    def hops_of( ssh: L.Ssh ) -> list:
        o = ssh.options
        return o[ o.index( "-J" ) + 1 ].split( "," ) if "-J" in o and o.index( "-J" ) + 1 < len( o ) else [ ]
