"""What only this machine can say: the plain values of the `errand-conf.py` files ( the user's, in `~/.errand`, is not versioned ),
and what an entry does without them -- it is SKIPPED, loudly, saying what to write and where.

    # ~/.errand/errand-conf.py               if test( "it runs over ssh" ):
    ssh_host = "gpu-box"                          host = need( "ssh_host", "a machine you can ssh to" )

A run is given them by whoever launched it ( `$ERRAND_VALUES` ): it reads no declaration, here or on another machine.
"""
from __future__ import annotations

import inspect
import json
import os
from pathlib import Path

GIVEN = "ERRAND_VALUES"

_values: dict = { }
_files: list = [ ]
_root: Path | None = None


class Skipped( Exception ):
    """Raised by `skip` and `need`: neither a failure nor a pass."""

    def __init__( self, reason, hint = None ):
        super().__init__( reason )
        self.reason = reason
        self.hint   = hint


def reset( files = ( ), root: Path | None = None ):
    global _files, _root
    _values.clear()
    _files, _root = list( files ), root


def offer( module ):
    """Keep what a project file defined that is plain data."""
    _values.update( { k: v for k, v in vars( module ).items() if not k.startswith( "_" )
                      and not inspect.ismodule( v ) and not inspect.isclass( v ) and not inspect.isroutine( v ) } )


def given( environ = None ) -> bool:
    """The values whoever launched the run gave it -> whether it was given any"""
    text = ( os.environ if environ is None else environ ).get( GIVEN )
    if not text:
        return False
    reset()
    _values.update( json.loads( text ) )
    return True


def values( ) -> dict:
    return dict( _values )


def skip( reason, hint = None ):
    """Stop this entry, and say why."""
    raise Skipped( reason, hint )


def have( key: str ) -> bool:
    return key in _values


def value( key: str, default = None ):
    """The value of `key`, or `default`: what a project file asks, which has no option of not being read."""
    return _values.get( key, default )


def need( key: str, what: str = "", *, example = None ):
    """The value of `key`, or a skip that says what is missing."""
    if key in _values:
        return _values[ key ]
    shown = f"{key} = {example!r}" if example is not None else f"{key} = ..."
    raise Skipped( f"needs `{key}`" + ( f" -- {what}" if what else "" ), f"add it to ~/.errand/errand-conf.py ( it is yours, not the project's ):\n    {shown}" )


# what makes a directory a project, beside `errand.project( … )` in its errand-conf.py
MANIFESTS = ( "pyproject.toml", "uv.lock", "environment.yml", "environment.yaml" )


def project_root( start = None ) -> Path:
    """The nearest project from `start` ( the current directory ) up."""
    from .config import CONF_FILE, PROJECT_CALL
    here = Path( start or Path.cwd() ).resolve()
    for d in ( here, *here.parents ):
        conf = d / CONF_FILE
        if conf.is_file() and PROJECT_CALL.search( conf.read_text( encoding = "utf-8" ) ):
            return d
        if d != Path.home() and any( ( d / m ).is_file() for m in MANIFESTS ) and not _tools_only( d ):
            return d
    raise FileNotFoundError( f"no project in {here} or above: `errand.project()` in its {CONF_FILE} says where it starts" )


def _tools_only( d: Path ) -> bool:
    """a `pyproject.toml` alone, that only configures tools"""
    if any( ( d / m ).is_file() for m in MANIFESTS[ 2: ] ):
        return False
    try:
        return "\n[project]" not in "\n" + ( d / "pyproject.toml" ).read_text( encoding = "utf-8" )
    except OSError:
        return True
