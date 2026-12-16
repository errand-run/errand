"""`errand-*.py`: what a project declares, held as it is read.

Ordinary Python, loaded once BY PATH, under private names: loading one can never be what shadows the package it imports from.
There is no entry point to call and nothing to return: `configure`, `envs` and `runners` hold what they are given.
"""
from __future__ import annotations

import dataclasses
import hashlib
import importlib
import importlib.util
import os
import re
import sys
import types
from dataclasses import dataclass, field
from pathlib import Path

from . import layers as L, local, runner
from .runner import check_zones

CONFIG_GLOB = "errand-*.py"            # every one at the root is read; the root is the nearest directory that has one
MACHINES_FILE = "errand-machines.py"   # the machines: read from the user's directory and every one above the root ( ADR 0052 )
CONFIG_DIR = "ERRAND_CONFIG_DIR"       # the user's directory, `~/.config/errand` unless said


def config_files( directory: Path ) -> list:
    """The project files in `directory`, in the order they are read: `errand-vars.py` first, so that the files declaring
    environments can ask it for the hosts and paths of this machine; then `errand-machines.py`, which they can build on."""
    return sorted( ( p for p in directory.glob( CONFIG_GLOB ) if p.is_file() ),
                   key = lambda p: ( p.name != local.VARS_FILE, p.name != MACHINES_FILE, p.name ) )


def user_config_dir( environ = None ) -> Path:
    """Where the user's own declarations are: `$ERRAND_CONFIG_DIR`, else `$XDG_CONFIG_HOME/errand`, else `~/.config/errand`."""
    environ = os.environ if environ is None else environ
    if environ.get( CONFIG_DIR ):
        return Path( environ[ CONFIG_DIR ] ).expanduser()
    base = environ.get( "XDG_CONFIG_HOME" )
    return ( Path( base ) if base else Path.home() / ".config" ) / "errand"


def machine_files( root: Path ) -> list:
    """The files that declare machines, in the order they are read: the user's, then those of the directories above the root,
    the farthest first -- so that the nearest says last, and wins. The root's own is a project file, read with them."""
    root = Path( root ).resolve()
    found = [ user_config_dir() / MACHINES_FILE ]
    found += [ d / MACHINES_FILE for d in reversed( root.parents ) ]
    return [ p for p in dict.fromkeys( q.resolve() for q in found ) if p.is_file() ]


# ── an environment ───────────────────────────────────────────────────────────

NEEDS = ( "cpus", "ram", "gpus", "gpu_ram", "exclusive" )
_SIZE = re.compile( r"\s*\d+(\.\d+)?\s*[KMGT]?B?\s*", re.I )
_SHARE = re.compile( r"\s*\d+(\.\d+)?\s*%\s*" )


def _check_need( name, v ):
    if name not in NEEDS:
        raise ValueError( f"needs[ {name!r} ]: one of {', '.join( NEEDS )}" )
    text = str( v )
    fits = isinstance( v, bool ) if name == "exclusive" else v is None or ( _SIZE.fullmatch( text ) if name.endswith( "ram" ) else
                                                                          re.fullmatch( r"\d+(\.\d+)?", text ) ) \
        or name == "gpu_ram" and _SHARE.fullmatch( text )
    if not fits:
        raise ValueError( f"needs[ {name!r} ] = {v!r}: not a { 'size ( 16G )' if name == 'ram' else 'size or a share ( 40G, 75% )' if name == 'gpu_ram' else 'number' if name != 'exclusive' else 'truth' }" )


class Env:
    """Where work runs: a stack of layers, and the tags saying what it is.

        errand.envs[ "gpu" ] = errand.Env( [ errand.Apptainer( ... ) ], driver = "cuda" )

    The preparation ( setting up, building ) goes through the same layers, unless `prepare` gives it its own: another
    allocation, another machine. Copy what both share:

        base = [ errand.Ssh( host = "login.hpc", root = "/scratch/me/proj" ) ]
        errand.Env( base + [ errand.Slurm( gpus = 1 ) ], prepare = base + [ errand.Slurm( cpus = 16 ) ] )

    `tools` names what the runners start in this environment, where its usual name is wrong: `{ "python": "python3.12" }`.
    `needs` is what every run in it takes of the machine, known before anything starts ( ADR 0014 ): `{ "gpus": 1, "gpu_ram":
    "75%", "ram": "16G" }`; the command line is over it. The name is the key it is stored under."""

    def __init__( self, stack = ( ), prepare = None, tools = None, needs = None, **tags ):
        for k, v in tags.items():
            if isinstance( v, str ) and "," in v:
                raise ValueError( f"tag {k} = {v!r}: a tag value cannot hold a comma, which means several values on the command line" )
        self.name    = ""
        self.stack   = list( stack )
        self.prepare = None if prepare is None else list( prepare )
        self.tags    = dict( tags )
        self.tools   = dict( tools or { } )
        self.needs   = dict( needs or { } )
        for name, v in self.needs.items():
            _check_need( name, v )
        for name, argv in self.tools.items():
            if not isinstance( argv, ( str, list, tuple ) ) or not argv:
                raise ValueError( f"tools[ {name!r} ]: a command, as a string or a list of words" )
        check_stack( self.stack )
        if self.prepare is not None:
            check_stack( self.prepare, " ( in `prepare` )" )
            if L.first( self.stack, L.Windows ) != L.first( self.prepare, L.Windows ):
                raise ValueError( "`prepare` and the run boot different machines: one errand boots is the same for both -- copy the first layer" )

    @property
    def ssh( self ):
        return L.ssh_of( self.stack )

    @property
    def vm( self ):
        return L.vm_of( self.stack )

    @property
    def container( self ):
        return L.container_of( self.stack )

    @property
    def missing( self ):
        """The `Missing` layer that says why this environment cannot be reached from here, or None."""
        return L.missing_of( [ *self.stack, *( self.prepare or ( ) ) ] )

    def __repr__( self ):
        return f"Env( {self.name!r}, {self.stack!r} )"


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
        if isinstance( layer, L.Micromamba ) and not layer.name and not ( layer.python or layer.packages or layer.pip
                                                                          or layer.requirements or layer.develop ):
            raise ValueError( f"{kind}( name = ... ) is empty: name the environment, or declare what it holds" )
    if sum( isinstance( l, L.Slurm ) for l in stack ) > 1:
        raise ValueError( f"several schedulers{where}: one allocation per list; to prepare in another one, give it its own "
                          f"layers: Env( [ ... ], prepare = [ ... ] )" )


class Envs( dict ):
    """`errand.envs[ "name" ] = errand.Env( ... )`: the key becomes the environment's name."""

    def __setitem__( self, name, env ):
        if not isinstance( env, Env ):
            raise TypeError( f"envs[ {name!r} ] must be an errand.Env, not {type( env ).__name__}" )
        if "," in name:
            raise ValueError( f"envs[ {name!r} ]: an environment name cannot hold a comma, which means several on the command line" )
        env.name = name
        super().__setitem__( name, env )


class Machines( dict ):
    """`errand.machines[ "lmo" ] = [ errand.Ssh( host = "lmo" ), errand.Store( "/data/errand" ) ]`: where work can run, written
    once for whoever uses the machine ( ADR 0052 ). A machine is the layers that reach it, the first an `Ssh`; what runs there
    is an environment's, and `errand run --on lmo` puts the one in front of the other."""

    def __setitem__( self, name, layers ):
        if not isinstance( name, str ) or not re.fullmatch( r"[A-Za-z0-9][A-Za-z0-9_.\-]*", name ):
            raise ValueError( f"machines[ {name!r} ]: a name of letters, digits, `-`, `_` and `.`" )
        if isinstance( layers, L.Layer ):
            layers = [ layers ]
        layers = list( layers )
        if not layers or not all( isinstance( l, L.Layer ) for l in layers ):
            raise TypeError( f"machines[ {name!r} ] is a list of layers that reach the machine, the first an errand.Ssh" )
        if not isinstance( layers[ 0 ], L.Ssh ):
            raise ValueError( f"machines[ {name!r} ]: a machine starts with its `Ssh` ( {type( layers[ 0 ] ).__name__} first )" )
        for l in layers[ 1 : ]:
            if isinstance( l, ( L.Micromamba, L.Conda, L.Venv, L.Uv, L.Apptainer, L.Docker, L.Podman ) ):
                raise ValueError( f"machines[ {name!r} ]: {type( l ).__name__} says what runs there, which is an environment's: "
                                  f"a machine is how it is reached ( Ssh, Store, Slurm, Module )" )
        check_stack( layers, f" ( machines[ {name!r} ] )" )
        super().__setitem__( name, layers )


# ── a project's settings ─────────────────────────────────────────────────────

@dataclass
class Settings:
    # Where the project's own code is, from its root, put in front of any other checkout of it ( `src` when there is one )
    src    : list = field( default_factory = list )
    # Directories a target never walks into: vendored code, fixtures
    exclude: list = field( default_factory = list )
    # Where what is built goes, one directory per environment under it: two never share a binary. None: in errand's caches for
    # the project ( `errand.build_dir`, ADR 0039 ), which keeps them tidy; a path from the root: the project's to tidy
    build  : str | None = None
    # What errand builds ( `builds/` above ) somewhere else: another disk, or one directory several projects share
    builds_directory : str | None = None
    # Where a run writes in the project's copy over there ( ADR 0006 ). `{ "results": "back" }`: path patterns ( `results`, a
    # name anywhere; `/results`, at the root ), each a kind -- `back`, written there and brought back; `build`, built there;
    # `cache`, added to on both sides, never replaced nor deleted ( ADR 0012 ). A path may name `{env}` or `{build_dir}`.
    zones            : dict = field( default_factory = dict )
    # How `errand run` draws a run's output ( ADR 0016 ): behind a `bar`, behind `spaces`, or `off`; `plain`: no colors
    output           : str = "bar"
    # Each run's page opened in the browser as it starts ( ADR 0017 §5 )
    open             : bool = False


def configure( **kw ):
    """Project-wide settings: the fields of `Settings`."""
    for k, v in kw.items():
        if k == "outputs_directory":
            raise TypeError( f"configure( outputs_directory = {v!r} ) is gone: what errand writes for a project ( runs, "
                             f"snapshots ) is in the store here, `errand.local_store` ( ADR 0050 ); `errand runs path` says where" )
        if not hasattr( settings, k ):
            raise TypeError( f"configure(): unknown setting {k!r}; expected one of {', '.join( vars( settings ) )}" )
        if k == "zones":
            check_zones( v, "configure( zones = ... )" )
        if k == "output" and v not in ( "bar", "spaces", "off", "plain" ):
            raise ValueError( f"configure( output = {v!r} ): bar, spaces, off or plain" )
        setattr( settings, k, v )


settings = Settings()
envs     = Envs()
machines = Machines()
# What declares environments before the project does: functions of the project's root that fill `envs`. An installed package
# declares one under the entry point group `errand.envs`. They run after `errand-vars.py`, and before the project's other
# files, which can then redefine what they declared. One that reads files of its own answers their paths: a document kept of
# the project is made again when one changes. `$ERRAND_PROVIDERS` ( `module:function`, separated by commas ) names more, for a
# package that is on the path without being installed.
providers = [ ]
GROUP     = "errand.envs"
NAMED     = "ERRAND_PROVIDERS"
read_too: list = [ ]           # the files the providers read
provided: set = set()          # id() of the environments a provider declared: never the default


def reset( ):
    for f in dataclasses.fields( Settings ):
        setattr( settings, f.name, getattr( Settings(), f.name ) )
    errand = sys.modules[ "errand" ]
    errand.default_env = errand.default_run = errand.local_store = None
    envs.clear()
    machines.clear()
    provided.clear()
    read_too.clear()
    runner.reset()


def load( root: Path, provide: bool = True ) -> bool:
    """Read the project's files, if there are any -> were there? Each one's plain values are offered to the files after it,
    and to entries ( `errand.value`, `errand.need` ).

    `provide = False`: without the environments installed packages declare ( `errand.envs` entry points ). A run reads the
    files for their values only, and a provider is a package imported: loom's would be, before the entry's own code, which
    could then no longer set what loom reads at import ( `LOOM_DEVICE` )."""
    root = Path( root )
    reset()
    files = config_files( root )
    local.reset( files, root )
    package, asked, known = _package( root ), not provide, False
    for path in files:
        if path.name != local.VARS_FILE:
            if not known:
                _machines( root )
                known = True
            if not asked:
                _provide( root )
                asked = True
        _read( path, f"{package}._errand_" + re.sub( r"\W", "_", path.stem ) )
    if not known:
        _machines( root )
    if not asked:
        _provide( root )
    return bool( files )


def _read( path: Path, name: str ):
    spec = importlib.util.spec_from_file_location( name, path )
    module = importlib.util.module_from_spec( spec )
    spec.loader.exec_module( module )
    local.offer( module )


def _machines( root: Path ):
    """The files that declare machines, before the project's own ( which can use what they say, `errand.machines[ "lmo" ]` )"""
    for path in machine_files( root ):
        if path.resolve().parent != root.resolve():           # ( the root's own is read with the project's )
            _read( path, "_errand_machines_" + hashlib.sha1( str( path ).encode() ).hexdigest()[ :12 ] )


def _package( root: Path ) -> str:
    """A private package whose directory is the root: `from .helpers import X` in a project file reads `helpers.py` beside it,
    and nothing is put on `sys.path`."""
    name = "_errand_root_" + hashlib.sha1( str( root.resolve() ).encode() ).hexdigest()[ :12 ]
    for key in [ k for k in sys.modules if k == name or k.startswith( name + "." ) ]:
        del sys.modules[ key ]
    package = types.ModuleType( name )
    package.__path__ = [ str( root ) ]
    sys.modules[ name ] = package
    return name


def _provide( root: Path ):
    """The providers, then those installed packages declare. One that fails is said and skipped."""
    def say( text ):
        print( f"errand: {text}", file = sys.stderr )
    found = list( providers )
    for name in filter( None, ( n.strip() for n in os.environ.get( NAMED, "" ).split( "," ) ) ):
        module, _, attr = name.partition( ":" )
        try:
            fn = getattr( importlib.import_module( module ), attr or "provide" )
        except Exception as err:
            say( f"the environments of `{name}` ( ${NAMED} ) are not loaded: {err}" )
            continue
        if fn not in found:
            found.append( fn )
    try:
        from importlib.metadata import entry_points
        installed = entry_points( group = GROUP ) if sys.version_info >= ( 3, 10 ) else entry_points().get( GROUP, ( ) )
    except Exception:
        installed = ( )
    for ep in installed:
        try:
            fn = ep.load()
        except Exception as err:
            say( f"the environments of `{ep.value}` ( entry point {GROUP} ) are not loaded: {err}" )
            continue
        if fn not in found:
            found.append( fn )
    for fn in found:
        before = set( map( id, envs.values() ) )
        try:
            read_too.extend( Path( p ) for p in fn( root ) or ( ) )
        except Exception as err:
            say( f"`{getattr( fn, '__module__', '' )}.{getattr( fn, '__qualname__', fn )}` failed to declare its environments: {err}" )
        provided.update( id( e ) for e in envs.values() if id( e ) not in before )
