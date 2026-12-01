"""A lock that is a directory, which every machine sharing the disk sees ( `mkdir` is atomic on NFS and Lustre ) -- the
same as errand's own ( internal/dirlock ): who holds it says so in `intent.json`, and says it is still there by the date
of that file; one that has said nothing for a minute is taken over, by one at a time ( `<lock>.break` ). errand and a
run's Python share these locks ( a download asked by both ).
"""
from __future__ import annotations

import json
import os
import secrets
import shutil
import socket
import threading
import time
from pathlib import Path

BEAT  = 10.0     # seconds between two "still there"
STALE = 60.0     # past this with nothing said, it is nobody's ( errand's own say the same )
OWNER = "intent.json"


def _said_at( path: Path ) -> float | None:
    for p in ( path / OWNER, path ):
        try:
            return p.stat().st_mtime
        except OSError:
            continue
    return None


def _said( path: Path ) -> bytes:
    try:
        return ( path / OWNER ).read_bytes()
    except OSError:
        return b""


def _break( path: Path, was: bytes ):
    """a lock that is nobody's removed, by one at a time, if it is still the one judged so"""
    breaker = Path( str( path ) + ".break" )
    try:
        os.mkdir( breaker )
    except FileExistsError:
        try:
            if time.time() - breaker.stat().st_mtime > 10:
                os.rmdir( breaker )             # one that died while it broke it
        except OSError:
            pass
        return
    except OSError:
        return
    try:
        at = _said_at( path )
        if at is None or time.time() - at <= STALE or _said( path ) != was:
            return                              # gone, or taken anew meanwhile
        aside = Path( f"{path}.{secrets.token_hex( 4 )}.broken" )
        try:
            os.rename( path, aside )
        except OSError:
            return
        shutil.rmtree( aside, ignore_errors = True )
    finally:
        try:
            os.rmdir( breaker )
        except OSError:
            pass


class DirLock:
    def __init__( self, path, what: str = "" ):
        self.path, self.what = Path( path ), what
        self.token, self.stop = secrets.token_hex( 8 ), threading.Event()

    def __enter__( self ):
        self.path.parent.mkdir( parents = True, exist_ok = True )
        while True:
            try:
                os.mkdir( self.path )
                break
            except FileExistsError:
                pass
            except FileNotFoundError:           # what holds it went meanwhile: made again
                self.path.parent.mkdir( parents = True, exist_ok = True )
                continue
            at = _said_at( self.path )
            if at is None:
                continue                        # let go of between the two
            if time.time() - at > STALE:
                _break( self.path, _said( self.path ) )
                continue
            time.sleep( 0.2 )
        # pid 0: errand does not take it for one of its own processes, whose start it would look at
        mine = { "v": 1, "what": self.what, "host": socket.gethostname().split( "." )[ 0 ], "pid": 0, "token": self.token,
                 "started": time.time() }
        part = self.path / f".{OWNER}.{self.token}.part"
        try:
            part.write_text( json.dumps( mine ) )
            os.replace( part, self.path / OWNER )
        except OSError:
            pass
        threading.Thread( target = self._beat, daemon = True ).start()
        return self

    def _beat( self ):
        while not self.stop.wait( BEAT ):
            try:
                os.utime( self.path / OWNER, None )
            except OSError:
                return

    def __exit__( self, *_ ):
        self.stop.set()
        try:
            if json.loads( _said( self.path ) or b"{}" ).get( "token" ) != self.token:
                return                          # taken over meanwhile: the other's now
        except ValueError:
            return
        aside = Path( f"{self.path}.{secrets.token_hex( 4 )}.released" )
        try:
            os.rename( self.path, aside )
        except OSError:
            return
        shutil.rmtree( aside, ignore_errors = True )
