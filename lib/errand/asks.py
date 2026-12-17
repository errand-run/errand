"""What an environment needs, in named fields ( ADR 0057 ): nothing of a machine, nor of what installs it."""
from __future__ import annotations

import os
import re
from pathlib import Path

from .condition import When

COMPILERS = re.compile( r"(c|c\+\+|fortran)(\d\d)?|cuda" )
MANAGERS  = ( "conda", )                                      # those a package may be asked of by name


class Asks:
    """    python      "3.13"
    pip         packages of PyPI: [ "torch", "numpy>=2" ]
    packages    the others, by their names in conda-forge's catalogue, errand choosing who installs them: [ "cmake", "gmp" ]; a prefix
                says by whom: "conda:pytorch=2.14.1=*cuda129*"
    compilers   by their language, with its norm when it counts: [ "c++23", "fortran", "cuda" ]. The run reads `$CXX`, `$CC`, `$FC`,
                `$CUDACXX`, and `$ERRAND_CXX_KIND` ( gcc, clang, msvc )
    develop     the project itself, or what is in it, installed as it is edited: [ "." ]. The packages one works on are
                `errand.checkout`'s
    vars        variables of the run; `{root}` is the project's root where it runs"""

    LISTS  = ( "pip", "packages", "compilers", "develop" )
    FIELDS = ( "python", *LISTS, "vars" )

    def __init__( self, python = None, pip = ( ), packages = ( ), compilers = ( ), develop = ( ), vars = None ):
        self.python, self.vars = python, dict( vars or { } )
        for name, said in zip( self.LISTS, ( pip, packages, compilers, develop ) ):
            if isinstance( said, ( str, When ) ) or not isinstance( said, ( list, tuple ) ):
                raise TypeError( f"Env( {name} = {said!r} ): a list" )
            for item in leaves( list( said ) ):
                if not isinstance( item, str ) or not item.strip():
                    raise TypeError( f"Env( {name} = [ … {item!r} … ] ): each one is a string, or an errand.when( … )" )
            setattr( self, name, list( said ) )
        if not all( isinstance( p, str ) for p in leaves( [ python ] ) if p is not None ):
            raise TypeError( f"Env( python = {python!r} ): a version, as \"3.13\"" )
        for c in leaves( self.compilers ):
            if not COMPILERS.fullmatch( c ):
                raise ValueError( f"Env( compilers = [ {c!r} ] ): a language, with its norm or not: c, c++, c++23, fortran, cuda" )

        for p in leaves( self.packages ):
            manager, colon, _ = p.partition( ":" )
            if colon and not p.startswith( f"{manager}::" ) and manager not in MANAGERS:
                raise ValueError( f"Env( packages = [ {p!r} ] ): errand asks nothing of {manager!r}: {', '.join( MANAGERS )}, or no prefix, and errand chooses" )

    def said( self ) -> dict:
        return { k: v for k in self.FIELDS if ( v := getattr( self, k ) ) }

    def seen_from( self, root: Path, where: Path ) -> "Asks":
        """the same, declared in the directory `where` above the project: its `develop` from the project's root"""
        def moved( v ):
            if isinstance( v, When ):
                return v.each( moved )
            return [ moved( x ) for x in v ] if isinstance( v, ( list, tuple ) ) else Path( os.path.relpath( where / v, root ) ).as_posix()

        return Asks( **{ **self.said(), **( { "develop": moved( self.develop ) } if self.develop else { } ) } )


def leaves( v ):
    """what a value can be, whatever the place: through the lists and the conditions"""
    if isinstance( v, When ):
        for _, x in v.cases:
            yield from leaves( x )
        if v.has_otherwise:
            yield from leaves( v.otherwise )
    elif isinstance( v, ( list, tuple ) ):
        for x in v:
            yield from leaves( x )
    else:
        yield v
