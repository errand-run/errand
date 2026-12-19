"""What a project declares, as one document ( ADR 0031 ): written in Python, read as data.

    python -m errand.declared [ROOT]              the document of the project at ROOT, as JSON

What a declaration holds that cannot be written down is listed ( `not_data`: where, and why ): what runs it refuses it,
saying which.
"""
from __future__ import annotations

import dataclasses
import hashlib
import itertools
import json
import os
import sys
from pathlib import Path

from . import config, layers as L, local, runner
from .places import places
from .condition import When

V = 1
# What writes the document, by its contents ( the directory errand puts its Python in is named after them ): a document kept by
# another writer is made again. A module says its packages here: the same files can mean something else to the next errand.
WRITER = Path( __file__ ).parent.parent.name


class Writer:
    def __init__( self ):
        self.not_data: list = [ ]

    def refuse( self, where: str, why: str ) -> dict:
        self.not_data.append( { "where": where, "why": why } )
        return { "not_data": f"kept:{len( self.not_data ) - 1}", "why": why }

    def value( self, v, where: str, tags = None ):
        if v is None or isinstance( v, ( str, int, float, bool ) ):
            return v
        if isinstance( v, L.Layer ):
            return { "layer": self.layer( v, where, tags ) }
        if isinstance( v, When ):
            return v.data( lambda x: self.value( x, where, tags ) )
        if isinstance( v, Path ):
            return str( v )
        if isinstance( v, config.Env ) and v.name:      # an environment where one is wanted ( `build_on` ): by its name
            return v.name
        if isinstance( v, dict ) and all( isinstance( k, str ) for k in v ):
            return { k: self.value( x, f"{where}.{k}", tags ) for k, x in v.items() }
        if isinstance( v, ( list, tuple ) ) and v and all( isinstance( x, L.Layer ) for x in v ):   # layers ( `build_on` )
            return [ { "layer": l } for l in self.stack( list( v ), where, tags )[ 0 ] ]
        if isinstance( v, ( list, tuple ) ):
            return [ self.value( x, f"{where}[{i}]", tags ) for i, x in enumerate( v ) ]
        if isinstance( v, dict ):
            return self.refuse( where, "a dict whose keys are not strings" )
        if callable( v ):
            hint = " ( a table says the same: qos = [ ( \"2:00:00\", \"dev\" ), ( None, \"long\" ) ] )" if where.endswith( ".qos" ) else ""
            return self.refuse( where, f"a function{hint}" )
        return self.refuse( where, f"a {type( v ).__name__}: not a value that can be written down" )

    def layer( self, layer, where: str, tags = None ) -> dict:
        kind = type( layer )
        base = next( ( c for c in kind.__mro__ if L.CLASSES.get( c.__name__ ) is c ), None )
        if base is None:
            return self.refuse( where, f"a layer of a class of its own ( {kind.__name__} ), not one of errand's" )
        own = [ c for c in kind.__mro__ if c is not base and issubclass( c, base ) ]
        methods = sorted( { k for c in own for k, v in vars( c ).items() if callable( v ) and not k.startswith( "__" ) } )
        if methods:
            return self.refuse( where, f"{kind.__name__} changes what {base.__name__} does ( {', '.join( methods )} ): "
                                       f"behaviour is the orchestration's, not a declaration's" )
        out = { "type": base.__name__ }
        if not dataclasses.is_dataclass( base ):           # ( `Preload`: what it was given )
            return { **out, **{ k: self.value( v, f"{where}.{k}" ) for k, v in vars( layer ).items() if not k.startswith( "_" ) } }
        for f in dataclasses.fields( base ):
            v = getattr( layer, f.name )
            default = f.default_factory() if f.default_factory is not dataclasses.MISSING else f.default
            if v != default:
                out[ f.name ] = self.of_tags( v, f"{where}.{f.name}", tags ) if callable( v ) and base is L.Vars else \
                    self.value( v, f"{where}.{f.name}", tags )
        return out

    def of_tags( self, fn, where: str, tags ):
        """a function of the selected tags: its answer for every value the environment's tags declare -- those a tag that
        stands for several ( `"32|64"` ) stands for, and itself"""
        tags, table = tags or { }, [ ]
        values = [ [ *( p.strip() for p in v.split( "|" ) ), v ] if isinstance( v, str ) and "|" in v else [ v ]
                   for _, v in sorted( tags.items() ) ]
        for combo in itertools.product( *values ):
            given = dict( zip( sorted( tags ), combo ) )
            try:
                table.append( [ given, self.value( dict( fn( dict( given ) ) ), where ) ] )
            except Exception as err:
                return self.refuse( where, f"a function of the tags that fails for {given}: {type( err ).__name__}: {err}" )
        return { "by_tags": sorted( tags ), "of": table }

    def stack( self, layers: list, where: str, tags, same: dict | None = None ) -> tuple[ list, dict ]:
        """A list of layers written down, a `Store` folded into the `Ssh` before it ( ADR 0050 ): said to the machine the
        layers before it reach, which is how errand's program reads it. None before it: the machine one launches from, whose
        store is `errand.local_store`. `same`: the layers of the environment's own stack, a prepare list says by their index
        there. -> the list, and where each layer is in it."""
        out, at = [ ], { }
        for i, l in enumerate( layers ):
            if same is not None and id( l ) in same:
                if same[ id( l ) ] is not None:         # ( the environment's own Store is in the Ssh it shares with it )
                    at[ id( l ) ] = len( out )
                    out.append( { "same": same[ id( l ) ] } )
                continue
            d = self.layer( l, f"{where}[{i}]", tags )
            if not isinstance( l, L.Store ):
                at[ id( l ) ] = len( out )
                out.append( d )
                continue
            ssh = next( ( p for p in reversed( out ) if p.get( "type" ) == "Ssh" or "same" in p ), None )
            if ssh is None:
                out.append( self.refuse( f"{where}[{i}]", "a Store with no Ssh before it: here, the store is "
                                                          "`errand.local_store = errand.Store( … )` ( ADR 0050 )" ) )
            elif "same" in ssh:
                out.append( self.refuse( f"{where}[{i}]", "a Store of its own after the environment's Ssh: give the prepare "
                                                          "list the environment's Store, or an Ssh of its own" ) )
            elif ssh.get( "store" ):
                out.append( self.refuse( f"{where}[{i}]", "a second Store for the same machine" ) )
            else:
                at[ id( l ) ] = None
                dirs = d.get( "dirs" ) or [ ]
                ssh[ "store" ] = dirs[ 0 ][ "path" ] if dirs else ""
                ssh[ "store_dirs" ] = dirs
        return out, at

    def env( self, name: str, env ) -> dict:
        stack, at = self.stack( env.stack, f"envs.{name}.stack", env.tags )
        prepare = None
        if env.prepare is not None:
            prepare, _ = self.stack( env.prepare, f"envs.{name}.prepare", env.tags, same = at )
        asks = env.asks and self.value( env.asks.said(), f"envs.{name}" )
        return { "stack": stack, "prepare": prepare, "asks": asks, "provided": id( env ) in config.provided,
                 **{ k: self.value( getattr( env, k ), f"envs.{name}.{k}" ) for k in ( "tags", "tools", "needs" ) } }

    def runner( self, name: str, r ) -> dict:
        """A runner of a class of the project's own that does more than say what it is, is refused in its own record: a
        project is not refused for a runner no command uses."""
        kind = type( r )
        base = next( ( c for c in kind.__mro__ if c in runner.BUILTIN ), runner.Runner )
        out = { "type": base.__name__ }
        try:
            data = Writer()
            out.update( data.value( r.data(), f"runners.{name}" ) )
            if data.not_data:
                out[ "not_data" ] = "; ".join( f"{n[ 'where' ]}: {n[ 'why' ]}" for n in data.not_data )
        except Exception as err:
            out[ "not_data" ] = f"what it is cannot be written down: {type( err ).__name__}: {err}"
        own = [ c for c in kind.__mro__ if c is not base and issubclass( c, base ) ]
        methods = sorted( { k for c in own for k, v in vars( c ).items() if callable( v ) and k != "data" and not k.startswith( "__" ) } )
        if methods or base is runner.Runner and "data" not in { k for c in own for k in vars( c ) }:
            out[ "not_data" ] = ( f"{kind.__name__} is a runner of a class of its own"
                                  + ( f", which changes {', '.join( methods )}" if methods else ", which says no `data()`" )
                                  + ": what a runner does is the orchestration's; as data, it is what it takes, its commands "
                                    "and its report ( ADR 0036 )" )
        return out


def local_store( w: Writer, said ) -> str | None:
    """`errand.local_store` as a path ( ADR 0050 ): a `Store` or a string; `~` and `$NAME` are expanded by errand"""
    if said is None:
        return None
    if isinstance( said, str ):
        said = L.Store( said )
    if not isinstance( said, L.Store ):
        w.refuse( "local_store", f"a {type( said ).__name__}: a path, or `errand.Store( … )`" )
        return None
    return said.path


# the fields of a layer that name a file of the project that declares it
PATHS = ( "recipe", "requirements", "flake", "manifest", "project", "also" )


def bound( env, root: Path ) -> str | None:
    """Why an environment declared above the project can only run from where it is declared: it names files of that directory, which a
    run of this project does not bring. `develop` is not one of them: what it names goes with the project."""
    for layer in ( *env.stack, *( env.prepare or ( ) ) ):
        for k in PATHS:
            if getattr( layer, k, None ):
                return f"{type( layer ).__name__}( {k} = … )"
        image = getattr( layer, "image", None )
        if isinstance( image, str ) and isinstance( layer, L.Apptainer ) and image and not image.startswith( ( "/", "~", "$" ) ) and "://" not in image:
            return f"{type( layer ).__name__}( image = … )"
        if "{root}" in repr( layer ):
            return "`{root}`"
    return None


def moved( stack: list, where: Path, root: Path ) -> list:
    """a stack declared above the project, its `develop` said from the project's root"""
    out = [ ]
    for l in stack:
        if getattr( l, "develop", None ):
            l = dataclasses.replace( l, develop = [ Path( os.path.relpath( where / p, root ) ).as_posix() for p in l.develop ] )
        out.append( l )
    return out


def seen( p: Path, root: Path ) -> dict:
    st = p.stat()
    return { "path": p.name if p.parent == root else str( p ), "size": st.st_size, "mtime": st.st_mtime, "sha256": hashlib.sha256( p.read_bytes() ).hexdigest() }


def plain( v ):
    """a value that can be written down whole, or None"""
    if isinstance( v, ( list, tuple ) ):
        return [ plain( x ) for x in v ]
    if isinstance( v, dict ):
        return { k: plain( x ) for k, x in v.items() if isinstance( k, str ) }
    if isinstance( v, Path ):
        return str( v )
    return v if isinstance( v, ( str, int, float, bool ) ) else None


def document( root: Path ) -> dict:
    import errand
    root = Path( root ).resolve()
    files = [ seen( p, root ) for p in config.conf_files( root ) ]
    config.load( root )
    files += [ seen( p, root ) for p in dict.fromkeys( config.imported ) if p.is_file() ]
    for p in dict.fromkeys( config.read_too ):          # what the providers read: said by its whole path
        p = p if p.is_absolute() else root / p
        if p.is_file():
            files.append( { **seen( p, root ), "path": str( p ) } )
    w, envs, own = Writer(), { }, [ ]
    for name, env in config.envs.items():
        above = env.where is not None and env.where != root and id( env ) not in config.provided
        if above and not bound( env, root ):
            env.stack, env.prepare = moved( env.stack, env.where, root ), env.prepare and moved( env.prepare, env.where, root )
            env.asks = env.asks and env.asks.seen_from( root, env.where )
        envs[ name ] = w.env( name, env )
        if above:
            envs[ name ][ "above" ] = str( env.where )
            envs[ name ][ "bound" ] = bound( env, root )
        elif not envs[ name ][ "provided" ]:
            own.append( name )
    machines, offers = { }, { }
    for at, ( layers, offer ) in places( config.machines ).items():
        machines[ at ] = w.stack( layers, f"machines.{at}", None )[ 0 ]
        if offer:
            offers[ at ] = w.value( offer, f"machines.{at}" )
    images = { }
    for name, image in config.images.items():
        script, path = image.script()
        if path is not None:
            files.append( { **seen( path, root ), "path": str( path ) } )
        images[ name ] = { "base": image.base, **( { "setup": script } if script else { } ), **( { "arch": image.arch } if image.arch else { } ) }
    return { "v": V, "writer": WRITER, "errand": errand.__version__, "root": str( root ),
             "files": files, "settings": w.value( dataclasses.asdict( config.settings ), "settings" ),
             "default_env": errand._default_env, "default_run": errand._default_run, "lock": getattr( errand, "_lock", False ),
             "local_store": local_store( w, errand.local_store ),
             "first_env": own[ 0 ] if own else None,      # the default, when none is named: the project's own first
             "envs": envs, "images": images, "machines": machines, "machine_order": list( machines ), "offers": offers, "checkouts": [ { "path": p, "name": n } for p, n in config.checkouts.items() ],
             "uses": list( config.used ), "values": { k: plain( v ) for k, v in local.values().items() if plain( v ) is not None },
             "runners": { name: w.runner( name, r ) for name, r in runner.runners.items() }, "not_data": w.not_data }


def main( argv = None ) -> int:
    argv = list( sys.argv[ 1 : ] if argv is None else argv )
    out, sys.stdout = sys.stdout, sys.stderr                # ( what a project's file prints is not the document )
    doc = document( Path( argv[ 0 ] ) if argv else local.project_root() )
    print( json.dumps( doc, indent = 1 ), file = out )
    return 0


if __name__ == "__main__":
    sys.exit( main() )
