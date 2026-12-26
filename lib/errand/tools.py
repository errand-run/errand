"""What an environment is made of: one module per language or tool ( ADR 0057 ), each saying what is its own and nothing of a machine,
nor of who installs it.

    errand.add_env( "sim",   errand.Julia( "1.11" ) )
    errand.add_env( "torch", errand.Python( "3.13", pip = [ "torch" ] ), errand.Cpp( 23 ), errand.Cuda( ">=13", optional = True ) )

A module is a description, read by errand's program and never called where a run is. One of one's own is a class with the same fields, in an
`errand-conf.py` or in a package:

    class Samtools( errand.Tool ):
        packages = [ "samtools{version}", "htslib" ]
"""
from __future__ import annotations

import copy
import os
import re
from pathlib import Path

from .condition import When, check_condition, when

MANAGERS = ( "conda", )                                        # those a package may be asked of by name
SIZE     = re.compile( r"\s*\d+(\.\d+)?\s*[KMGT]?B?\s*", re.I )    # of memory: 24G, 512M, or a number of MB
SHARE    = re.compile( r"\s*(\d+(?:\.\d+)?)\s*%\s*" )              # of a card: 75%
_CLAUSE  = re.compile( r"\s*(>=|<=|==|!=|>|<|=)?\s*(\d+(?:\.\d+)*)\s*" )


class Archive:
    """One file to unpack, fixed by its hash -- the sources of a build, or, put in an environment by itself, its own result ( headers
    alone ): `errand.Archive( "https://…/eigen-3.4.0.tar.gz", sha256 = "…" )` gives the run `$EIGEN_DIR` ( `name` says another ).

    Or where the site of a tool has it, ready to be unpacked: errand takes the newest version that suits, and writes in the lock which
    it was, its files and their hashes.

        errand.Archive( index = "https://…/versions.json" )                           # { version: { "files": [ { os, arch, url, sha256 } ] } }
        errand.Archive( url = "https://…/v{version}/tool-{system}-{arch}.tar.gz" )    # the version is then to be said exactly

    `system`, `arch`: the names it has for `macos`, `linux`, `windows`, and for `arm64`, `x86_64`, when they are others."""

    def __init__( self, fixed: str = "", *, sha256: str = "", name: str = "", index: str = "", url: str = "", system: dict | None = None,
                  arch: dict | None = None ):
        self.fixed, self.url, self.sha256 = bool( fixed ), fixed or url, sha256.lower( )
        if fixed:
            if index or url or system or arch:
                raise ValueError( f"Archive( {fixed!r} ): one file, with its sha256; `index` and `url` are where a tool's site has it" )
            if not re.fullmatch( r"[0-9a-f]{64}", self.sha256 ):
                raise ValueError( f"Archive( {fixed!r} ): its sha256, 64 hexadecimal digits ( `shasum -a 256 FILE` )" )
            self.name = name or _named( fixed )
            return
        if bool( index ) == bool( url ):
            raise ValueError( "Archive( ): a file and its sha256, or `index`, or `url`" )
        self.said = { "index": index, "url": url, "system": system, "arch": arch }

    def __repr__( self ):
        return f"Archive( {self.url!r}, sha256 = {self.sha256[ :12 ]!r}… )" if self.fixed else f"Archive( {self.said!r} )"

    def data( self ) -> dict:
        return { k: v for k, v in self.said.items() if v }


def _named( url: str ) -> str:
    """what an archive is called by: the letters its file's name starts with, `eigen` for `eigen-3.4.0.tar.gz`"""
    m = re.match( r"[A-Za-z][A-Za-z_]*", url.rstrip( "/" ).rsplit( "/", 1 )[ -1 ] )
    if not m:
        raise ValueError( f"Archive( {url!r} ): a name, `name = …`, which gives the variable of the run" )
    return m.group( 0 ).rstrip( "_" )


class Tool:
    """The fields, each a list or a value which may hold an `errand.when( … )`:

    packages    what brings it, by the names of conda-forge's catalogue; `{version}` is the version it takes, as that catalogue writes it
    pip         packages of PyPI
    programs    the variables that say where its programs are: { "CXX": "c++" }
    vars        variables of the run; `{root}` is the project's root there, `{project}` the directory of its files, `{caches}` where the
                tools errand runs keep their caches, and a list is a path, as `PATH` is one, put before what the variable has there
    needs       what the place must have for it, as a condition of `errand.when`: "cuda >= 13"
    gpu         it can make use of a card: a run in its environment takes one where there is one
    share       of such a card, what a run takes of it when its command says nothing: "75%", "24G"; "": the whole card

    and, for a language with tools of its own:

    files       the files of the project that say what it needs of it: [ "Project.toml" ]
    lock        the one its own tool writes from them, which says it exactly: "Manifest.toml"
    versions    where they say which version it takes: [ ( file, a pattern whose group is the version, "==" or ">=" ), … ]
    prepare     the command that installs what they say, before a run: [ "julia", "-e", "using Pkg; Pkg.instantiate( )" ]
    finds       the command that says the version of the one a machine has already, which is taken when it is the right one
    archive     where its own site has it ( `errand.Archive` ); `packages` is then for where that has none
    modules     the names of the modules of a cluster that give it, `module load julia/1.11.6`, taken when one is the version wanted

    `optional`: where the place has not what it needs, the environment is made without it. Otherwise it does not go there."""

    packages: list = [ ]
    pip     : list = [ ]
    programs: dict = { }
    vars    : dict = { }
    needs   : str  = ""
    gpu            = False
    share          = ""
    files   : list = [ ]
    lock    : str  = ""
    versions: list = [ ]
    prepare : list = [ ]
    finds   : list = [ ]
    modules : list = [ ]
    archive        = None
    project        = "."        # the directory its files are in, from the project's root

    LISTS = ( "packages", "pip", "files", "prepare", "finds", "modules" )

    def __init__( self, version: str | None = None, *, optional: bool = False ):
        if version is not None and not isinstance( version, When ):
            clauses( version, type( self ).__name__ )
        self.version, self.optional = version, optional

    def data( self ) -> dict:
        """as errand's program reads it: what it has to say, and nothing of the rest"""
        name = type( self ).__name__
        for field in self.LISTS:
            check_list( name, field, getattr( self, field ) )
        for p in leaves( self.packages ):
            check_package( name, p )
        if self.needs:
            check_condition( self.needs )
        check_share( name, self.share )
        out = { "said": repr( self ), "version": self.version, "optional": bool( self.optional ), "needs": self.needs, "gpu": self.gpu, "share": self.share,
                "project": Path( self.project ).as_posix() if self.files else "", "archive": self.archive and self.archive.data(),
                **{ k: getattr( self, k ) for k in ( "packages", "pip", "programs", "vars", "files", "lock", "versions", "prepare", "finds",
                                                     "modules" ) } }
        return { k: v for k, v in out.items() if v }

    def seen_from( self, root: Path, where: Path ) -> "Tool":
        """the same, declared in the directory `where` above the project"""
        if not self.files:
            return self
        seen = copy.copy( self )
        seen.project = os.path.relpath( where / self.project, root )
        return seen

    def args( self ) -> list:
        """what it was given, for whoever reads it"""
        return [ repr( self.version ) ] if self.version is not None else [ ]

    def __repr__( self ):
        said = ", ".join( [ *self.args(), *( [ "optional = True" ] if self.optional else [ ] ) ] )
        return f"{type( self ).__name__}( {said} )" if said else f"{type( self ).__name__}( )"


# ── the languages ────────────────────────────────────────────────────────────

class Python( Tool ):
    """`errand.Python( "3.13", pip = [ "torch", "numpy>=2" ], develop = [ "." ] )`. `develop`: the project itself, or what is in it, installed
    as it is edited; the packages one works on are `errand.checkout`'s. A path in place of the version is an interpreter of one's own,
    in which errand installs nothing.

    In what a module of a cluster provides, its Python and the packages it comes with, by their versions:
    `errand.Module( "pytorch-gpu/py3/2.13.0", provides = [ errand.Python( "3.12.13", packages = { "torch": "2.13.0" } ) ] )`."""

    LISTS = ( "packages", "pip", "develop" )

    def __init__( self, version = None, *, pip = ( ), develop = ( ), packages = None, optional = False ):
        for v in leaves( [ version ] ):
            if v is not None and not isinstance( v, str ):
                raise TypeError( f"Python( {v!r} ): a version, as \"3.13\"" )
        super().__init__( optional = optional )
        self.version, self.pip, self.develop = version, pip, develop
        for field in ( "pip", "develop" ):
            check_list( "Python", field, getattr( self, field ) )
        self.module_packages = provided_packages( packages )

    def data( self ) -> dict:
        if self.module_packages:
            raise TypeError( f"{self!r}: `packages = {{ … }}` says what a module provides, in its `provides`; an environment asks for packages "
                             f"by `pip = [ … ]`" )
        out = { **super().data(), "python": self.version, "develop": self.develop, "version": None }
        return { k: v for k, v in out.items() if v }

    def seen_from( self, root, where ):
        here = lambda p: Path( os.path.relpath( where / p, root ) ).as_posix()
        return Python( self.version, pip = self.pip, develop = each( self.develop, here ), optional = self.optional )


def provided_packages( packages ) -> dict:
    """`{ "torch": "2.13.0" }`: packages a module provides and their versions, each a string"""
    if packages is None:
        return { }
    if not isinstance( packages, dict ) or not all( isinstance( k, str ) and isinstance( v, str ) for k, v in packages.items() ):
        raise TypeError( f"Python( …, packages = {packages!r} ): the packages of a module's Python by their versions, {{ \"torch\": \"2.13.0\" }}" )
    return dict( packages )


class _Compiled( Tool ):
    """a compiled language; `norm`: the one the sources are written in, which the compiler is told by the variable `flags` names, as make and
    CMake read it"""

    norms: tuple = ( )
    flags: tuple = ( )        # ( the variable, the flag with the norm as two digits ): ( "CXXFLAGS", "-std=c++{:02d}" )

    def __init__( self, norm: int | None = None, *, optional = False ):
        super().__init__( optional = optional )
        if norm is not None and norm not in self.norms:
            raise ValueError( f"{type( self ).__name__}( {norm!r} ): a norm of the language: {', '.join( map( str, self.norms ) )}" )
        self.norm = norm
        if norm is not None and self.flags:
            variable, flag = self.flags
            self.vars = { **self.vars, variable: flag.format( norm ) }

    def args( self ):
        return [ str( self.norm ) ] if self.norm is not None else [ ]


# conda-forge's glibc 2.39 for the compilers ( `sysroot_linux-64` ) starts every program it links with code that needs x86-64-v3: on a
# node with AVX but not AVX2 ( cinaps's node18 ), the program does not start, "CPU ISA level is lower than required". 2.28's does not
SYSROOT = when( "linux, x86_64", "sysroot_linux-64=2.28" )

# the families of compilers one may ask for: the program of each language, and conda-forge's package of it
FAMILIES = { "gcc"  : { "C": ( "gcc", "gcc" ), "Cpp": ( "g++", "gxx" ) },
             "clang": { "C": ( "clang", "clang" ), "Cpp": ( "clang++", "clangxx" ) } }


class _OfTheMachine( _Compiled ):
    """a language whose compiler is the machine's, the first that accepts the norm, else errand's ( conda-forge's ); `compiler = "gcc >=
    14"` asks for a family, and a version of it"""

    def __init__( self, norm: int | None = None, *, compiler: str | None = None, optional = False ):
        super().__init__( norm, optional = optional )
        self.compiler = compiler
        if compiler is not None:
            family, _, version = ( compiler if isinstance( compiler, str ) else "" ).strip().partition( " " )
            if family not in FAMILIES:
                raise ValueError( f"{type( self ).__name__}( compiler = {compiler!r} ): a family, {' or '.join( map( repr, FAMILIES ) )}, and a "
                                  f"version if one is needed: \"gcc >= 14\"" )
            clauses( version.strip(), type( self ).__name__ )
            languages = FAMILIES[ family ]
            program, package = languages[ type( self ).__name__ ]
            spec = version.replace( " ", "" )
            self.packages = [ package + ( "=" + spec if spec[ :1 ].isdigit() else spec ), SYSROOT ]
            self.programs = { "CC": languages[ "C" ][ 0 ], **( { "CXX": program } if type( self ).__name__ == "Cpp" else { } ) }

    def data( self ) -> dict:
        return { **super().data(), **{ k: v for k, v in { "norm": self.norm, "compiler": self.compiler }.items() if v } }

    def args( self ):
        return [ *super().args(), *( [ f"compiler = {self.compiler!r}" ] if self.compiler else [ ] ) ]


# conda-forge's `c-compiler` and `cxx-compiler` bring to macOS the clang its own packages are built with, two versions behind its newest:
# what 21 makes with `-fsanitize=thread` crashes as it starts on macOS 27, where 23's runs
class C( _OfTheMachine ):
    """`errand.C( 17 )`: the run reads `$CC`, and `$CFLAGS` says the norm"""
    norms, packages, programs = ( 89, 99, 11, 17, 23 ), [ when( "macos", "clang", otherwise = "c-compiler" ), SYSROOT ], { "CC": "cc" }
    flags = ( "CFLAGS", "-std=c{:02d}" )


class Cpp( _OfTheMachine ):
    """`errand.Cpp( 23 )`: the run reads `$CXX`, `$CC`, the norm in `$CXXFLAGS`, and the family of the compiler in `$ERRAND_CXX_KIND` ( gcc,
    clang, msvc ), since their flags differ"""
    norms, packages, programs = ( 98, 3, 11, 14, 17, 20, 23, 26 ), [ when( "macos", "clangxx", otherwise = "cxx-compiler" ), SYSROOT ], { "CC": "cc", "CXX": "c++" }
    flags = ( "CXXFLAGS", "-std=c++{:02d}" )


class Fortran( _Compiled ):
    """`errand.Fortran( )`: the run reads `$FC`. The norm is not told the compiler: gfortran's `-std=` refuses what is outside it"""
    norms, packages, programs = ( 77, 90, 95, 2003, 2008, 2018, 2023 ), [ "fortran-compiler", SYSROOT ], { "FC": "gfortran" }


class _Project( Tool ):
    """a language whose own tool knows what a project needs, from files of its own; `project`: the directory they are in"""

    def __init__( self, version = None, *, project: str = ".", optional = False ):
        super().__init__( version, optional = optional )
        self.project = project

    def args( self ):
        return [ *super().args(), *( [ f"project = {self.project!r}" ] if self.project != "." else [ ] ) ]


class Julia( _Project ):
    """`errand.Julia( "1.11" )`: the packages are those of `Project.toml`, as `Manifest.toml` says them"""

    files, lock = [ "Project.toml" ], "Manifest.toml"
    versions    = [ ( "Manifest.toml", r'(?m)^julia_version = "([^"]+)"', "==" ), ( "Project.toml", r'(?m)^julia = "\^?([\d.]+)"', ">=" ) ]
    finds       = [ "julia", "--version" ]
    modules     = [ "julia" ]
    archive     = Archive( index = "https://julialang-s3.julialang.org/bin/versions.json", system = { "macos": "mac", "windows": "winnt" },
                           arch = { "arm64": "aarch64" } )
    prepare     = [ "julia", "--startup-file=no", "-e", "using Pkg; Pkg.instantiate()" ]
    vars        = { "JULIA_PROJECT": "{project}", "JULIA_DEPOT_PATH": [ "{caches}/julia", "" ] }       # ( "": those that come with julia )


class Rust( _Project ):
    """`errand.Rust( "1.92" )`: the packages are those of `Cargo.toml`, as `Cargo.lock` says them"""

    files, lock = [ "Cargo.toml" ], "Cargo.lock"
    versions    = [ ( "rust-toolchain.toml", r'(?m)^channel\s*=\s*"([\d.]+)"', "=" ), ( "Cargo.toml", r'(?m)^rust-version\s*=\s*"([\d.]+)"', ">=" ) ]
    finds       = [ "cargo", "--version" ]
    modules     = [ "rust" ]
    packages    = [ "rust{version}" ]
    prepare     = [ "cargo", "fetch", "--manifest-path", "{project}/Cargo.toml" ]


class Cuda( Tool ):
    """`errand.Cuda( ">=13.3, <13.4" )`: CUDA's compiler, in `$CUDACXX`, where there is a card whose driver runs what it makes: one that
    goes to the same major version. `share = "75%"`: what a run takes of the card when its command says nothing."""

    packages, programs, gpu = [ "cuda-nvcc{version}" ], { "CUDACXX": "nvcc" }, True
    modules = [ "cuda" ]

    def __init__( self, version = None, *, share = "", optional = False ):
        super().__init__( version, optional = optional )
        self.share = share
        least = [ v.split( "." )[ 0 ] for op, v in clauses( version or "", "Cuda" ) if op in ( "", "=", "==", ">=", ">" ) ]
        self.needs = f"cuda >= {max( least, key = int )}" if least else "cuda"

    def args( self ):
        return [ *super().args(), *_said_share( self.share ) ]


# ── what has no language ─────────────────────────────────────────────────────

class Packages( Tool ):
    """`errand.Packages( "cmake", "gmp" )`: tools and libraries, by their names in conda-forge's catalogue ( bioconda's too ), errand choosing
    who installs them. A prefix says by whom: `"conda:pytorch=2.14.1=*cuda129*"`."""

    def __init__( self, *packages, optional = False ):
        super().__init__( optional = optional )
        self.packages = list( packages )
        self.data()

    def args( self ):
        return [ repr( p ) for p in self.packages ]


# ── what is of the machine: needed by an environment, or had by a place ──────

class Gpu( Tool ):
    """A card: in an environment, one that work needs, or can use ( `optional = True` ); in what a machine has, those that are there.

        errand.add_env( "torch", errand.Python( pip = [ "torch" ] ), errand.Gpu( optional = True ) )
        errand.Gpu( arch = ">=sm75", ram = "24G" )
        errand.add_machine( "node22", hardware = [ errand.Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ) ] )

    `arch`: CUDA's compute capability; `ram`: of one card; `cuda`: how far its driver goes. How many a run takes is the run's to say:
    `--gpus 2`, `errand.require( gpus = 2 )`. How much of each it takes is its to say too ( `--gpu-ram 75%` ); `share = "75%"` says what
    it takes when it says nothing. In what a machine has, `"?"` asks errand to write what it sees in its place."""

    gpu = True

    def __init__( self, count: int | None = None, *, arch: str | None = None, ram: str | None = None, cuda: str | None = None,
                  share = "", optional = False ):
        super().__init__( optional = optional )
        self.share = share
        if count is not None and count != ASKED and ( not isinstance( count, int ) or count < 0 ):
            raise TypeError( f"Gpu( {count!r} ): how many cards a machine has" )
        self.count, self.arch, self.ram, self.cuda = count, arch, ram, cuda
        self._arch = _matched( r"(>=|<=|>|<|=)?\s*(?:sm_?)?(\d\d+)", arch, "arch", '"sm75", ">=sm75"' )
        self._ram  = _matched( r"(\d+(?:\.\d+)?)\s*([GT])B?", ram, "ram", '"24G"' )
        self._cuda = _matched( r"(\d+(?:\.\d+)?)", cuda, "cuda", '"13"' )
        if self.asks():
            self.needs = "gpu"
            return
        wants = [ "gpu", *( [ f"sm {self._arch[ 0 ] or '='} {self._arch[ 1 ]}" ] if arch else [ ] ), *( [ f"gpu_ram >= {''.join( self._ram )}" ] if ram else [ ] ),
                  *( [ f"cuda >= {cuda}" ] if cuda else [ ] ) ]
        self.needs = ", ".join( wants )

    def data( self ):
        if self.count is not None:
            raise ValueError( f"{self!r}: how many cards is the run's to say, `--gpus {self.count}` or `errand.require( gpus = {self.count} )`: "
                              f"an environment says what it needs of one" )
        return super().data()

    def had( self ) -> dict:
        if self._arch and self._arch[ 0 ] or self.optional or self.share:
            raise ValueError( f"{self!r}: what a machine has, not what is asked of it: `errand.Gpu( 2, arch = \"sm86\", ram = \"48G\" )`" )
        out = { "count": self.count, "arch": self._arch and "sm" + self._arch[ 1 ], "ram": self._ram and self.ram,
                "cuda": self._cuda and self.cuda }
        return { "gpu": { k: v for k, v in out.items() if v not in ( None, ASKED ) } }

    def asks( self ) -> bool:
        return ASKED in ( self.count, self.arch, self.ram, self.cuda )

    def args( self ):
        return [ *( [ str( self.count ) ] if self.count is not None else [ ] ), *( f"{k} = {v!r}" for k in ( "arch", "ram", "cuda" ) if ( v := getattr( self, k ) ) ),
                 *_said_share( self.share ) ]


class Cpu( Tool ):
    """The processor: in an environment, the instructions work needs, `errand.Cpu( "avx2", "fma" )`; in what a machine has, how many there
    are and theirs, `errand.Cpu( 64, "avx2" )`."""

    def __init__( self, *said, optional = False ):
        super().__init__( optional = optional )
        counts = [ s for s in said if isinstance( s, int ) ]
        self.count, self.flags = counts[ 0 ] if counts else None, [ s for s in said if not isinstance( s, int ) and s != ASKED ]
        self._asks = ASKED in said
        if self._asks and not self.flags and not counts:
            self.needs = ""
            return
        if len( counts ) > 1 or not said or not all( isinstance( f, str ) for f in self.flags ):
            raise TypeError( f"Cpu( {', '.join( map( repr, said ) )} ): how many, and the names of their instructions: Cpu( 64, \"avx2\" )" )
        self.needs = ", ".join( self.flags )
        check_condition( self.needs or "linux" )

    def data( self ):
        if self.count is not None:
            raise ValueError( f"{self!r}: how many processors is the run's to say, `--cpus {self.count}`: an environment says what instructions it needs" )
        return super().data()

    def had( self ) -> dict:
        if self.optional:
            raise ValueError( f"{self!r}: what a machine has, not what is asked of it" )
        return { "cpu": { **( { "count": self.count } if self.count is not None else { } ), **( { "flags": self.flags } if self.flags else { } ) } }

    def asks( self ) -> bool:
        return self._asks

    def args( self ):
        return [ *( [ str( self.count ) ] if self.count is not None else [ ] ), *map( repr, self.flags ) ]


# ── an environment's ─────────────────────────────────────────────────────────

class Asks:
    """What an environment is asked to be: its modules, and the variables of its runs; in these, `{root}` is the project's root where it
    runs"""

    def __init__( self, tools = ( ), vars = None, via = None, system = None ):
        self.tools, self.vars, self.via, self.system = list( tools ), dict( vars or { } ), via, system
        for t in self.tools:
            t.data()                                           # ( refused where it is written )
        versions = { repr( t.version ) for t in self.tools if isinstance( t, Python ) and t.version }
        if len( versions ) > 1:
            raise ValueError( f"two versions of Python in one environment: {' and '.join( sorted( versions ) )}" )

    def said( self ) -> dict:
        return { "tools": [ { "tool": type( t ).__name__, **t.data() } for t in self.tools ], "vars": self.vars,
                 **( { "via": self.via } if self.via else { } ), **( { "system": self.system } if self.system else { } ) }

    def seen_from( self, root: Path, where: Path ) -> "Asks":
        return Asks( [ t.seen_from( root, where ) for t in self.tools ], self.vars, self.via, self.system )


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


def each( v, fn ):
    """the same, `fn` of each thing it can be"""
    if isinstance( v, When ):
        return v.each( lambda x: each( x, fn ) )
    return [ each( x, fn ) for x in v ] if isinstance( v, ( list, tuple ) ) else fn( v )


def check_list( name: str, field: str, said ):
    if not isinstance( said, ( list, tuple ) ):
        raise TypeError( f"{name}( {field} = {said!r} ): a list" )
    for item in leaves( said ):
        if not isinstance( item, str ) or not item.strip():
            raise TypeError( f"{name}( {field} = [ … {item!r} … ] ): each one is a string, or an errand.when( … )" )


def check_package( name: str, p: str ):
    manager, colon, _ = p.partition( ":" )
    if colon and not p.startswith( f"{manager}::" ) and manager not in MANAGERS:
        raise ValueError( f"{name}( {p!r} ): errand asks nothing of {manager!r}: {', '.join( MANAGERS )}, or no prefix, and errand chooses" )


def clauses( version: str, name: str ) -> list:
    """`>=13.3, <13.4` -> [ ( ">=", "13.3" ), ( "<", "13.4" ) ]"""
    if not isinstance( version, str ):
        raise TypeError( f"{name}( {version!r} ): a version is a string, as \"1.11\" or \">=13.3, <13.4\"" )
    out = [ ]
    for part in version.split( "," ) if version.strip() else [ ]:
        m = _CLAUSE.fullmatch( part )
        if not m:
            raise ValueError( f"{name}( {version!r} ): a version, as \"1.11\" or \">=13.3, <13.4\"" )
        out.append( ( m[ 1 ] or "", m[ 2 ] ) )
    return out


ASKED = "?"                                                # in what a machine has: errand writes what it sees in its place


def check_share( name: str, share ) -> None:
    """of a card, what `--gpu-ram` takes: a share of it or a size"""
    for v in leaves( [ share ] ):
        if v in ( None, "" ):
            continue
        part = SHARE.fullmatch( v ) if isinstance( v, str ) else None
        if not ( 0 < float( part[ 1 ] ) <= 100 if part else isinstance( v, str ) and SIZE.fullmatch( v ) ):
            raise ValueError( f"{name}( share = {v!r} ): a share of a card or a size, as \"75%\" or \"24G\"" )


def _said_share( share ) -> list:
    return [ f"share = {share!r}" ] if share else [ ]


def _matched( pattern: str, said, field: str, example: str ):
    if said is None or said == ASKED:
        return None
    m = re.fullmatch( r"\s*" + pattern + r"\s*", said ) if isinstance( said, str ) else None
    if not m:
        raise ValueError( f"Gpu( {field} = {said!r} ): as {example}" )
    return m.groups()
