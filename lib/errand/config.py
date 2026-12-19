"""`errand-conf.py`: what a directory declares for all that is under it, held as it is read ( ADR 0055 ).

Ordinary Python, loaded once BY PATH, under private names: loading one can never be what shadows the package it imports from.
There is no entry point to call and nothing to return: `project`, `envs`, `machines` and `runners` hold what they are given.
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

from . import layers as L, local, marks, runner
from .images import Images
from .machine import Group, Machine, check_name, check_system, check_via
from .runner import check_zones
from .builds import as_build
from .tools import Archive, Asks, Tool

CONF_FILE  = "errand-conf.py"
CONFIG_DIR = "ERRAND_CONFIG_DIR"       # the user's directory, `~/.errand` unless said


def user_dir( environ = None ) -> Path:
    """Where the user's own file is, read for every project: `$ERRAND_CONFIG_DIR`, else `~/.errand`."""
    environ = os.environ if environ is None else environ
    return Path( environ[ CONFIG_DIR ] ).expanduser() if environ.get( CONFIG_DIR ) else Path.home() / ".errand"


def conf_files( root: Path ) -> list:
    """The files read for a project, in order: the user's, then those of the directories above it, the farthest first, then its
    own -- so that the nearest says last, and wins."""
    root = Path( root ).resolve()
    found = [ d / CONF_FILE for d in ( user_dir().resolve(), *reversed( ( root, *root.parents ) ) ) ]
    return [ p for p in dict.fromkeys( found ) if p.is_file() ]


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
    """What work needs: modules, one per language or tool ( `errand.tools` ), the variables of its runs, and the tags saying what it is.
    errand finds how to have it where it runs. `errand.add_env( name, … )` declares one:

        errand.add_env( "torch", errand.Python( "3.13", pip = [ "torch" ] ), errand.Cpp( 23 ), vars = { "LOOM_FRAMEWORK": "torch" } )

    The other way, a stack of layers, will go:

        errand.envs[ "gpu" ] = errand.Env( [ errand.Apptainer( ... ) ], driver = "cuda" )

    The preparation ( setting up, building ) goes through the same layers, unless `prepare` gives it its own: another
    allocation, another machine. Copy what both share:

        base = [ errand.Ssh( host = "login.hpc", root = "/scratch/me/proj" ) ]
        errand.Env( base + [ errand.Slurm( gpus = 1 ) ], prepare = base + [ errand.Slurm( cpus = 16 ) ] )

    `needs` is what every run in it takes of the machine, known before anything starts ( ADR 0014 ): `{ "gpus": 1, "gpu_ram":
    "75%", "ram": "16G" }`; the command line is over it. An environment of modules does not say it: it is the run's to say.

    `tools` names what the runners start in this environment, where its usual name is wrong: `{ "python": "python3.12" }`. `via = "image"`
    puts it in an image errand makes, wherever it runs; `"direct"`, never. `system = "windows"`: its runs are on Windows, the one errand boots
    on a machine that has `errand.Qemu()`."""

    def __init__( self, *said, stack = None, prepare = None, tools = None, needs = None, vars = None, via = None, system = None, **tags ):
        if len( said ) == 1 and isinstance( said[ 0 ], ( list, tuple ) ) and stack is None:
            stack, said = said[ 0 ], ( )
        said = tuple( as_build( t ) if isinstance( t, Archive ) and t.fixed else t for t in said )   # ( what it unpacks is the result )
        for t in said:
            if not isinstance( t, Tool ):
                raise TypeError( f"Env( … {t!r} … ): a module, as errand.Python( \"3.13\" )" + ( ": a class, called to make one" if isinstance( t, type ) else "" ) )
        check_via( via, "Env" )
        check_system( system, "Env" )
        if via and not said:
            raise ValueError( f"Env( via = {via!r} ): an environment of modules is put in an image; a list of layers says its own" )
        if system and not said:
            raise ValueError( f"Env( system = {system!r} ): an environment of modules; a list of layers says its own, errand.Windows( … )" )
        self.asks  = Asks( said, vars, via, system ) if said or vars else None
        if self.asks and ( stack or prepare ):
            raise ValueError( "Env( … ): modules, with their variables, or a list of layers: not both" )
        if self.asks and needs:
            raise ValueError( f"Env( needs = {needs!r} ): what a run takes is the run's to say, `--gpus 1` or `errand.require( gpus = 1 )`; what the "
                              f"environment can use is a module's: `errand.Gpu( optional = True )`" )
        for k, v in tags.items():
            if isinstance( v, str ) and "," in v:
                raise ValueError( f"tag {k} = {v!r}: a tag value cannot hold a comma, which means several values on the command line" )
        self.name    = ""
        self.where   = _reading              # the directory of the file that says it: its paths are from there
        self.stack   = list( stack or ( ) )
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
        if name in self and self[ name ].where != env.where:    # ( declared above too: its place is that of the nearest, whose first is the default )
            del self[ name ]
        super().__setitem__( name, env )


def add_env( name: str, *tools, **said ) -> Env:
    """`errand.add_env( "torch", errand.Python( "3.13", pip = [ "torch" ] ), errand.Cpp( 23 ), vars = { … } )`: an environment of the project,
    which `errand.envs[ "torch" ]` gives back; anything else that is named is a tag"""
    env = Env( *tools, **said )
    envs[ name ] = env
    return env


def add_machine( name: str, **said ) -> Machine:
    """`errand.add_machine( "lmo", access = errand.Ssh(), store = "/data/errand" )`: a computer work can run on ( `errand.Machine` )"""
    machine = Machine( **_with_marks( name, said, sys._getframe( 1 ) ) )
    machines[ name ] = machine
    return machine


def add_partition( name: str, **said ) -> Group:
    """`errand.add_partition( "jz-h100", access = errand.Slurm( "jz", partition = "gpu_p6" ) )`: nodes alike a scheduler chooses among"""
    group = Group( **_with_marks( name, said, sys._getframe( 1 ) ) )
    machines[ name ] = group
    return group


def _with_marks( name: str, said: dict, frame ) -> dict:
    """what is said of a machine, what errand wrote between its marks apart ( `marks.py` )"""
    where = ( frame.f_code.co_filename, frame.f_lineno )
    said[ "file" ] = where[ 0 ]
    for what in ( "hardware", "tools" ):
        if isinstance( said.get( what ), ( list, tuple ) ):
            said[ what ], said[ f"seen_{what}" ] = marks.split( where, name, what, list( said[ what ] ) )
    return said


class Machines( dict ):
    """Where work can run, by name ( `add_machine`, `add_partition` ), written once for whoever uses the machine ( ADR 0052, 0057 ). What
    runs there is an environment's, and `errand run --on lmo` puts the one on the other. A list of the layers that reach it, the first an
    `Ssh`, says it too, and will go."""

    def __setitem__( self, name, layers ):
        if isinstance( layers, ( Machine, Group ) ):
            check_name( name, "machines", pattern = isinstance( layers, Machine ) )
            super().__setitem__( name, layers )
            return
        check_name( name, "machines" )
        if isinstance( layers, L.Layer ):
            layers = [ layers ]
        layers = list( layers )
        if not layers or not all( isinstance( l, L.Layer ) for l in layers ):
            raise TypeError( f"machines[ {name!r} ] is a list of layers that reach the machine, the first an errand.Ssh" )
        if not isinstance( layers[ 0 ], L.Ssh ) or not layers[ 0 ].host:
            raise ValueError( f"machines[ {name!r} ]: a machine starts with its `Ssh( host = … )` ( {type( layers[ 0 ] ).__name__} first )" )
        for l in layers[ 1 : ]:
            if isinstance( l, ( L.Micromamba, L.Conda, L.Venv, L.Uv, L.Apptainer, L.Docker, L.Podman ) ):
                raise ValueError( f"machines[ {name!r} ]: {type( l ).__name__} says what runs there, which is an environment's: "
                                  f"a machine is how it is reached ( Ssh, Store, Slurm, ModuleLoad )" )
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


def project( **kw ):
    """This directory is a project: where its runs are kept, and what a run brings to another machine. With what is true of it alone:
    the fields of `Settings`, `default_env` ( the environment its work runs in ), `default_run` ( what a bare `errand run` runs ), `lock = True`
    ( the versions an environment comes to, the same everywhere, written in `errand-envs.lock`; unsaid, each machine keeps what it took ).

    It is said for its own directory: read from a project below, it says nothing. A directory with a `pyproject.toml` is a
    project without it."""
    import errand
    said = _reading is not None and _said.setdefault( _reading, True )
    if said and _root is not None and _reading != _root:
        return
    for k, v in kw.items():
        if k == "lock":
            if not isinstance( v, bool ):
                raise TypeError( f"project( lock = {v!r} ): True, for the same versions everywhere, written in errand-envs.lock" )
            errand._lock = v
            continue
        if k in ( "default_env", "default_run" ):
            if v is not None and not isinstance( v, str if k == "default_env" else ( list, tuple ) ):
                raise TypeError( f"project( {k} = {v!r} ): " + ( "the name of an environment" if k == "default_env" else "a list of targets" ) )
            setattr( errand, "_" + k, v if v is None or isinstance( v, str ) else list( v ) )
            continue
        if k == "outputs_directory":
            raise TypeError( f"project( outputs_directory = {v!r} ) is gone: what errand writes for a project ( runs, "
                             f"snapshots ) is in the store here, `errand.local_store` ( ADR 0050 ); `errand runs path` says where" )
        if not hasattr( settings, k ):
            raise TypeError( f"project(): unknown setting {k!r}; expected one of {', '.join( [ 'default_env', 'default_run', 'lock', *vars( settings ) ] )}" )
        if k == "zones":
            check_zones( v, "project( zones = ... )" )
        if k == "output" and v not in ( "bar", "spaces", "off", "plain" ):
            raise ValueError( f"project( output = {v!r} ): bar, spaces, off or plain" )
        setattr( settings, k, v )


def configure( **kw ):
    raise TypeError( "errand.configure( … ) is now errand.project( … ), which also says that the directory is a project ( ADR 0055 )" )


# ── the checkouts ────────────────────────────────────────────────────────────

def checkout( path, name: str | None = None ):
    """Where one's working copy of something is, from this file: `errand.checkout( "./loom" )`. An environment errand builds that
    needs it takes it from there, in place of the published one. `name`: what it is called, when no `pyproject.toml`,
    `Cargo.toml` or `package.json` in it says it."""
    at = Path( path ).expanduser()
    at = at if at.is_absolute() or _reading is None else _reading / at
    checkouts[ os.path.normpath( at ) ] = name


def uses( *names: str ):
    """What the project under this file needs of the checkouts, where no file of its own says it: it goes with the project, and its
    path is in `$ERRAND_CHECKOUT_<NAME>`."""
    for n in names:
        if not isinstance( n, str ) or not n:
            raise TypeError( f"uses( {n!r} ): the name of a checkout" )
        if n not in used:
            used.append( n )


checkouts: dict = { }          # path -> the name said, or None
used: list      = [ ]
_reading: Path | None = None   # the directory of the file being read
_root: Path | None    = None   # that of the project it is read for
_said: dict = { }              # the directories whose file calls `project`
settings = Settings()
envs     = Envs()
machines = Machines()
images   = Images()
# What declares environments before the project does: functions of the project's root that fill `envs`. An installed package
# declares one under the entry point group `errand.envs`. They run before the project's own file, which can then redefine what they
# declared, and after the user's and those above, whose values they may read. One that reads files of its own answers their paths: a document kept of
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
    errand._default_env = errand._default_run = errand.local_store = None
    errand._lock = False
    vars( errand ).pop( "default_env", None ), vars( errand ).pop( "default_run", None )
    envs.clear()
    machines.clear()
    images.clear()
    checkouts.clear()
    used.clear()
    _said.clear()
    imported.clear()
    provided.clear()
    read_too.clear()
    runner.reset()


def load( root: Path ) -> bool:
    """Read the files there are for the project at `root` -> were there any? Each one's plain values are offered to the files after
    it, and to entries ( `errand.value`, `errand.need` )."""
    global _reading, _root
    root = Path( root ).resolve()
    reset()
    files = conf_files( root )
    local.reset( files, root )
    _root = root
    try:
        own = root / CONF_FILE
        for path in ( *( f for f in files if f != own ), None, *( f for f in files if f == own ) ):
            if path is None:            # ( after what the user and the directories above say, which a provider may read )
                _reading = None
                _provide( root )
                continue
            _reading = path.parent
            package = _package( path.parent )
            _read( path, f"{package}._errand_conf" )
            imported.extend( Path( m.__file__ ) for n, m in list( sys.modules.items() ) if n.startswith( package + "." ) and getattr( m, "__file__", None )
                             and Path( m.__file__ ) != path )
    finally:
        _reading = None
    import errand
    for k in ( "default_env", "default_run" ):
        if vars( errand ).get( k ) is not None:
            raise TypeError( f"errand.{k} = … is now errand.project( {k} = … ), in the project's own {CONF_FILE} ( ADR 0055 )" )
    for d in _said:         # errand's program finds the projects without starting a Python: it looks for the call in the file
        if not PROJECT_CALL.search( ( d / CONF_FILE ).read_text( encoding = "utf-8" ) ):
            raise ValueError( f"{d / CONF_FILE}: `errand.project( … )` is called from another file: write it in this one, at the start of a line" )
    return bool( files )


PROJECT_CALL = re.compile( r"^errand\.project\s*\(", re.M )
imported: list = [ ]           # what the files import of beside them


def _read( path: Path, name: str ):
    spec = importlib.util.spec_from_file_location( name, path )
    module = importlib.util.module_from_spec( spec )
    sys.modules[ name ] = module
    spec.loader.exec_module( module )
    local.offer( module )


def _package( root: Path ) -> str:
    """A private package whose directory is the root: `from .helpers import X` in an `errand-conf.py` reads `helpers.py` beside it,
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
