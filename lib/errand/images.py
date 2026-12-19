"""Images one names ( ADR 0057 ): the base an environment errand puts in an image starts from, and what is done to it first, written once
like a machine and asked for by its name:

    errand.add_image( "manylinux", base = "quay.io/pypa/manylinux_2_28_x86_64", setup = "recipes/manylinux-setup.sh" )
    errand.add_env( "wheels", errand.Python( "3.13", pip = [ … ] ), via = "manylinux" )      # or `errand run --via manylinux`

errand builds the image of the base and its `setup` ( a script, or a list of commands, run as root ), then the environment INSIDE it,
with the store and its caches shared with the machine, and carries the whole where the run goes. Without a name, `via = "image"` is
errand's own base, a Debian with nothing else.
"""
from __future__ import annotations

import re
import sys
from dataclasses import dataclass, field
from pathlib import Path

ARCHS = ( "x86_64", "arm64" )
_ARCH_IN_NAME = ( ( re.compile( r"(x86_64|amd64)" ), "x86_64" ), ( re.compile( r"(aarch64|arm64)" ), "arm64" ) )


@dataclass
class Image:
    """`base`: what the image starts from, as apptainer reads it ( `docker://…` is understood for a bare name ); `setup`: a script of the
    project ( its path from the file that declares the image ), or a list of commands; `arch`: read in the base's name when it says it,
    else said. The system is Linux: an image is"""
    base : str
    setup: str | list | None = None
    arch : str | None = None
    where: Path | None = field( default = None, repr = False )     # the directory of the file that declares it

    def __post_init__( self ):
        if not isinstance( self.base, str ) or not self.base.strip():
            raise ValueError( "add_image( base = … ): the image it starts from, \"quay.io/pypa/manylinux_2_28_x86_64\"" )
        if self.setup is not None and not isinstance( self.setup, ( str, list, tuple ) ):
            raise TypeError( "add_image( setup = … ): a script of the project, or a list of commands" )
        if isinstance( self.setup, ( list, tuple ) ) and not all( isinstance( c, str ) for c in self.setup ):
            raise TypeError( "add_image( setup = [ … ] ): commands, as strings" )
        self.arch = self.arch or arch_in( self.base )
        if self.arch is not None and self.arch not in ARCHS:
            raise ValueError( f"add_image( arch = {self.arch!r} ): {' or '.join( map( repr, ARCHS ) )}" )

    def script( self ) -> tuple[ str, Path | None ]:
        """What the setup runs, as one script, and the file it was read from"""
        if self.setup is None:
            return "", None
        if isinstance( self.setup, str ):
            path = Path( self.setup ) if Path( self.setup ).is_absolute() else ( self.where or Path.cwd() ) / self.setup
            if not path.is_file():
                raise ValueError( f"add_image( setup = {self.setup!r} ): no such file ( from {self.where or Path.cwd()} ); a list of "
                                  f"commands is written [ \"dnf -y install clang\" ]" )
            return path.read_text(), path
        return "".join( c + "\n" for c in self.setup ), None


def arch_in( base: str ) -> str | None:
    """The architecture a base's name says, `manylinux_2_28_x86_64`; None when it says none"""
    for pattern, arch in _ARCH_IN_NAME:
        if pattern.search( base ):
            return arch
    return None


class Images( dict ):
    """The images one names, by name ( `add_image` )"""

    def __setitem__( self, name, image ):
        from .machine import check_name
        check_name( name, "images" )
        if name in ( "direct", "image" ):
            raise ValueError( f"images[ {name!r} ]: a word `via` has for itself; another name" )
        if not isinstance( image, Image ):
            raise TypeError( f"images[ {name!r} ]: errand.add_image( {name!r}, base = … )" )
        super().__setitem__( name, image )


def add_image( name: str, **said ) -> Image:
    """`errand.add_image( "manylinux", base = "quay.io/pypa/manylinux_2_28_x86_64", setup = "recipes/setup.sh" )`: an image to put
    environments in, `via = "manylinux"`"""
    from . import config
    image = Image( **said, where = config._reading or Path( sys._getframe( 1 ).f_code.co_filename ).parent )
    config.images[ name ] = image
    return image
