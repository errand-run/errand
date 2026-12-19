"""What a project builds, as a need of its environment ( ADR 0057 ): sources, and the project's recipe that builds them.

    GEOGRAM = errand.Build( "geogram", sources = errand.Git( "https://github.com/BrunoLevy/geogram.git", submodules = True ),
                            needs = [ errand.Cpp( 17 ), errand.Packages( "cmake" ) ], run = "bench/geogram/build.sh", native = True )
    errand.add_env( "bench", errand.Python( "3.13" ), GEOGRAM )        # the run is given $GEOGRAM_DIR

errand knows no build tool: it fetches the sources, then runs the recipe in the run's own environment ( with the build's `needs` ) on
the machine of the run, given `$ERRAND_SOURCES`, `$ERRAND_PREFIX` ( where to install ), `$ERRAND_CPUS` and the compiler.
"""
from __future__ import annotations

import re

from .tools import Archive, Tool

_NAME = re.compile( r"^[A-Za-z][A-Za-z0-9_-]*$" )


class Git:
    """Sources in a git repository: `errand.Git( url, branch = "main" )`. A branch, or none ( the repository's own ), is followed: its
    newest commit the first time, kept by each machine until `errand setup --update`; a `tag` or a `commit` is fixed. `submodules`:
    theirs come with them."""

    def __init__( self, url: str, *, branch: str = "", tag: str = "", commit: str = "", submodules: bool = False ):
        if not url:
            raise ValueError( "Git( ): the URL of the repository" )
        if sum( bool( x ) for x in ( branch, tag, commit ) ) > 1:
            raise ValueError( f"Git( {url!r} ): a branch, a tag or a commit, one of them" )
        self.url, self.branch, self.tag, self.commit, self.submodules = url, branch, tag, commit, submodules

    def data( self ) -> dict:
        out = { "git": self.url, "branch": self.branch, "tag": self.tag, "commit": self.commit, "submodules": self.submodules }
        return { k: v for k, v in out.items() if v }

    def __repr__( self ):
        said = [ repr( self.url ) ] + [ f"{k} = {getattr( self, k )!r}" for k in ( "branch", "tag", "commit", "submodules" ) if getattr( self, k ) ]
        return f"Git( {', '.join( said )} )"


def sources_of( said, where: str ) -> dict:
    """what a build's sources are, as errand's program reads them: a `Git`, a fixed `Archive`, or a directory of the project"""
    if isinstance( said, Git ):
        return said.data()
    if isinstance( said, Archive ):
        if not said.fixed:
            raise TypeError( f"{where}: an archive of sources is one file, errand.Archive( url, sha256 = … )" )
        return { "archive": said.url, "sha256": said.sha256 }
    if isinstance( said, str ) and said:
        return { "path": said }
    raise TypeError( f"{where}: errand.Git( … ), errand.Archive( url, sha256 = … ), or a directory of the project" )


class Build( Tool ):
    """`errand.Build( name, sources = …, run = …, needs = [ … ], also = { "sub/dir": errand.Git( … ) }, native = False )`

    name      what the run is given it by: `$<NAME>_DIR`, the prefix the recipe installed into; its `bin` goes on the PATH, its `lib`
              where libraries are looked for, and it is in `CMAKE_PREFIX_PATH` and `PKG_CONFIG_PATH`
    sources   `errand.Git( … )`, `errand.Archive( url, sha256 = … )`, or a directory of the project, built again when it changes
    also      more sources, put inside the first at the path said
    run       the recipe: a script of the project, or a command ( a list of words ), started in the sources; None: the sources are
              the result ( headers alone )
    needs     what it needs besides the run's environment, added to it: `errand.Cpp( 17 )`, `errand.Packages( "cmake" )`
    native    built for the processor it is built on: `-march=native` in `$CFLAGS` and `$CXXFLAGS`, the processor in its name"""

    def __init__( self, name: str, *, sources, run = None, needs = ( ), also = None, native: bool = False ):
        super().__init__( )
        if not isinstance( name, str ) or not _NAME.match( name ):
            raise ValueError( f"Build( {name!r} ): a name, letters, digits, - or _, which gives the variable ${_variable( str( name ) )}" )
        for t in needs:
            if not isinstance( t, Tool ) or isinstance( t, Build ):
                raise TypeError( f"Build( {name!r}, needs = … {t!r} ): a module, as errand.Packages( \"cmake\" )" )
        if run is not None and not ( isinstance( run, str ) and run or isinstance( run, ( list, tuple ) ) and run and all( isinstance( w, str ) for w in run ) ):
            raise TypeError( f"Build( {name!r}, run = {run!r} ): a script of the project, or a command as a list of words" )
        self.name, self.run, self.uses, self.native = name, run, list( needs ), native
        self.sources = sources_of( sources, f"Build( {name!r}, sources = … )" )
        self.also = { at: sources_of( s, f"Build( {name!r}, also = {{ {at!r}: … }} )" ) for at, s in ( also or { } ).items() }
        self.said_sources = sources

    def data( self ) -> dict:
        build = { "name": self.name, "variable": _variable( self.name ), "sources": self.sources, "also": self.also,
                  "run": list( self.run ) if isinstance( self.run, ( list, tuple ) ) else self.run, "native": self.native,
                  "with": [ { "tool": type( t ).__name__, **t.data() } for t in self.uses ] }
        return { "said": repr( self ), "build": { k: v for k, v in build.items() if v } }

    def __repr__( self ):
        return f"Build( {self.name!r}, sources = {self.said_sources!r} )"


def _variable( name: str ) -> str:
    return re.sub( r"[^A-Za-z0-9]", "_", name ).upper() + "_DIR"


def as_build( archive: Archive ) -> Build:
    """an archive put in an environment by itself: what it unpacks is the result"""
    return Build( archive.name, sources = archive )
