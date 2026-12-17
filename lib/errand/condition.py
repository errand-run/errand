"""`errand.when( condition, value, …, otherwise = … )`: what a declaration says otherwise from one place to another ( ADR 0057 ).

    pip  = [ "optax", errand.when( "cuda >= 13", "jax[cuda13]", otherwise = "jax" ) ]
    vars = { "DATA": errand.when( "machine = lmo", "/data/sets", "machine = cinaps", "/home/me/sets", otherwise = "data/sets" ) }

It is written here and answered by errand's program, which knows the place: the first condition that holds gives its value. In a list, a value
that is a list gives several items, and no answer gives none; in `vars`, no answer leaves the variable out.

A condition is about

    the system       `macos`, `linux`, `windows`
    the processor    `arm64`, `x86_64`, or one of its instructions: `avx2`, `avx512f`, `neon`, …
    the card         `gpu`; `cuda`, `cuda >= 13`: how far its driver goes; `sm >= 75`: its compute capability; `gpu_ram >= 24G`
    the machine      `machine = lmo`: its name, or the node's

`not` before one denies it; a comma between two wants both. An `errand.Gpu`, an `errand.Cpu` say what they need in these words.
"""
from __future__ import annotations

import re

PLACES   = ( "macos", "linux", "windows", "arm64", "x86_64", "gpu", "cuda" )
# those a processor is asked about, x86's then ARM's; one that has `avx2` has what came before it ( `means/cpu.go` )
CPU      = ( "sse4_2", "avx", "avx2", "fma", "f16c", "bmi2", "avx512f", "avx512bw", "avx512dq", "avx512vl", "avx512_vnni", "avx512_bf16", "avx512_fp16",
             "amx_tile", "amx_int8", "amx_bf16", "neon", "dotprod", "fp16", "i8mm", "bf16", "sve", "sve2", "sme", "sme2" )
_PLACE   = re.compile( rf"(not\s+)?({ '|'.join( PLACES ) })" )
_CPU     = re.compile( rf"(not\s+)?({ '|'.join( CPU ) })" )
_ORDER   = re.compile( r"(cuda\s*(>=|<=|>|<|=)\s*\d+(\.\d+)?|sm\s*(>=|<=|>|<|=)\s*\d+|gpu_ram\s*(>=|<=|>|<|=)\s*\d+(\.\d+)?\s*[GT])" )
_MACHINE = re.compile( r"(not\s+)?machine\s*=\s*[A-Za-z0-9][A-Za-z0-9_.\-]*" )
_NONE    = object()


class When:
    def __init__( self, cases: list, otherwise = _NONE ):
        self.cases, self.otherwise = cases, otherwise

    @property
    def has_otherwise( self ) -> bool:
        return self.otherwise is not _NONE

    def each( self, fn ) -> "When":
        """the same conditions, `fn` of each value"""
        return When( [ ( c, fn( v ) ) for c, v in self.cases ], fn( self.otherwise ) if self.has_otherwise else _NONE )

    def data( self, value ) -> dict:
        """as it is written down; `value`: how what it gives is"""
        out = { "when": [ [ c, value( v ) ] for c, v in self.cases ] }
        return { **out, "otherwise": value( self.otherwise ) } if self.has_otherwise else out

    def __repr__( self ):
        said = [ f"{c!r}, {v!r}" for c, v in self.cases ] + ( [ f"otherwise = {self.otherwise!r}" ] if self.has_otherwise else [ ] )
        return f"when( {', '.join( said )} )"


def check_condition( text ):
    if not isinstance( text, str ):
        raise TypeError( f"when( {text!r}, … ): a condition is a string, as \"cuda >= 13\" or \"macos\"" )
    for term in text.split( "," ):
        if not any( p.fullmatch( term.strip() ) for p in ( _PLACE, _CPU, _ORDER, _MACHINE ) ):
            raise ValueError( f"{term.strip()!r} is no condition ( in {text!r} ): {', '.join( PLACES )}, `cuda >= 13`, `sm >= 75`, `gpu_ram >= 24G`, "
                              f"`machine = lmo`, or an instruction of the processor: {', '.join( CPU )}; `not` before one, a comma between two" )


def when( *cases, otherwise = _NONE ) -> When:
    if not cases or len( cases ) % 2:
        raise TypeError( "when( condition, value, condition, value, …, otherwise = … ): each condition goes with its value" )
    pairs = [ ( cases[ i ], cases[ i + 1 ] ) for i in range( 0, len( cases ), 2 ) ]
    for c, _ in pairs:
        check_condition( c )
    return When( pairs, otherwise )
