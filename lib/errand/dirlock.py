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
from contextlib import contextmanager, suppress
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


def _gone_here( said: bytes ) -> bool:
    """whether who holds it is a process of this machine that is no more: killed, it said nothing on its way out"""
    try:
        said = json.loads( said or b"{}" )
        pid, host = int( said.get( "python_pid" ) or 0 ), said.get( "host" )
    except ( ValueError, TypeError ):
        return False
    return pid > 0 and host == _host() and not _running( pid )


def _running( pid: int ) -> bool:
    """whether a process of this machine is there, one's own or another's"""
    if os.name == "nt":
        return _running_on_windows( pid )
    try:
        os.kill( pid, 0 )
    except ProcessLookupError:
        return False
    except OSError:                             # there, someone else's
        return True
    return True


def _running_on_windows( pid: int ) -> bool:
    """( `os.kill( pid, 0 )` asks nothing there: 0 is Ctrl-C, sent to the process )"""
    import ctypes
    from ctypes import wintypes
    QUERY_LIMITED_INFORMATION, STILL_ACTIVE, ACCESS_DENIED = 0x1000, 259, 5
    kernel32 = ctypes.WinDLL( "kernel32", use_last_error = True )
    kernel32.OpenProcess.restype = wintypes.HANDLE
    process = kernel32.OpenProcess( QUERY_LIMITED_INFORMATION, False, pid )
    if not process:
        return ctypes.get_last_error() == ACCESS_DENIED
    code = wintypes.DWORD()
    asked = kernel32.GetExitCodeProcess( wintypes.HANDLE( process ), ctypes.byref( code ) )
    kernel32.CloseHandle( wintypes.HANDLE( process ) )
    return not asked or code.value == STILL_ACTIVE


def _host() -> str:
    return socket.gethostname().split( "." )[ 0 ]


def _break( path: Path, was: bytes, dead: bool = False ):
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
        if at is None or ( not dead and time.time() - at <= STALE ) or _said( path ) != was:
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


def _move_away( path: Path, aside: Path ):
    """`path` renamed to `aside`. Windows refuses while a file in it is open, as by who waits for the lock and looks at who
    holds it: tried again, or the lock would stay, held by a process that lives."""
    until = time.monotonic() + 5            # far more than a look at who holds a lock takes
    while True:
        try:
            return os.rename( path, aside )
        except FileNotFoundError:
            raise
        except OSError:
            if time.monotonic() > until:
                raise
        time.sleep( 0.01 )


class DirLock:
    """`with DirLock( path, what ):` holds it alone; `lock.acquire( until = done )` gives up once `done()` is true ( another
    made what this one would ); `with lock.shared():` holds it with others that read, while nobody holds it alone."""

    def __init__( self, path, what: str = "" ):
        self.path, self.what = Path( path ), what
        self.token, self.stop = secrets.token_hex( 8 ), threading.Event()

    def __enter__( self ):
        self.acquire()
        return self

    def __exit__( self, *_ ):
        self.release()

    def acquire( self, until = None, waiting = None, every: float = 30.0 ) -> bool:
        """Takes it alone, once those that hold it shared are gone; False if `until()` became true first. `waiting( seconds )`
        is called every `every` seconds spent waiting."""
        if not self._take( until, waiting, every ):
            return False
        while _readers( self._shared_dir() ):
            if until is not None and until():
                self.release()
                return False
            time.sleep( 0.2 )
        return True

    def _take( self, until, waiting, every: float ) -> bool:
        """Takes the directory, whoever reads under it."""
        started = said = time.monotonic()
        while not self._took():
            if until is not None and until():
                return False
            if waiting is not None and time.monotonic() - said >= every:
                said = time.monotonic()
                waiting( said - started )
            time.sleep( 0.2 )
        self._say()
        return True

    def release( self ):
        self.stop.set()
        try:
            if json.loads( _said( self.path ) or b"{}" ).get( "token" ) != self.token:
                return                          # taken over meanwhile: the other's now
        except ValueError:
            return
        aside = Path( f"{self.path}.{secrets.token_hex( 4 )}.released" )
        try:
            _move_away( self.path, aside )
        except OSError:
            return
        shutil.rmtree( aside, ignore_errors = True )

    def holder( self ) -> str:
        """Who holds it, as it says: "<what> on <host>", or "another process"."""
        try:
            said = json.loads( _said( self.path ) or b"{}" )
        except ValueError:
            said = {}
        if not said.get( "host" ):
            return "another process"
        return f"{ said.get( 'what' ) or 'a process' } on { said[ 'host' ] }"

    @contextmanager
    def shared( self ):
        """Held with others that read: one enters while nobody holds it alone, and who takes it alone waits for them all."""
        self._take( None, None, 30.0 )
        mine = self._shared_dir() / self.token
        try:
            mine.parent.mkdir( parents = True, exist_ok = True )
            mine.touch()
        finally:
            self.release()
        stop = threading.Event()
        threading.Thread( target = _beat, args = ( mine, stop ), daemon = True ).start()
        try:
            yield self
        finally:
            stop.set()
            with suppress( OSError ):
                mine.unlink()

    def _shared_dir( self ) -> Path:
        return Path( f"{self.path}.shared" )

    def _took( self ) -> bool:
        self.path.parent.mkdir( parents = True, exist_ok = True )
        try:
            os.mkdir( self.path )
            return True
        except FileExistsError:
            pass
        except FileNotFoundError:               # what holds it went meanwhile: tried again
            return False
        at, said = _said_at( self.path ), _said( self.path )
        if at is not None and time.time() - at > STALE:
            _break( self.path, said )
        elif said and _gone_here( said ):
            _break( self.path, said, dead = True )
        return False

    def _say( self ):
        # pid 0: errand does not take it for one of its own processes, whose start it would look at
        self.stop = threading.Event()
        mine = { "v": 1, "what": self.what, "host": _host(), "pid": 0, "python_pid": os.getpid(), "token": self.token,
                 "started": time.time() }
        part = self.path / f".{OWNER}.{self.token}.part"
        try:
            part.write_text( json.dumps( mine ) )
            os.replace( part, self.path / OWNER )
        except OSError:
            pass
        threading.Thread( target = _beat, args = ( self.path / OWNER, self.stop ), daemon = True ).start()


def _beat( path: Path, stop: threading.Event ):
    """`path` dated again every BEAT seconds, until `stop`: who holds it is still there."""
    while not stop.wait( BEAT ):
        try:
            os.utime( path, None )
        except OSError:
            return


def _readers( shared: Path ) -> bool:
    """Whether some still hold the lock shared; those that have said nothing for STALE seconds are gone."""
    try:
        entries = list( shared.iterdir() )
    except OSError:
        return False
    alive = False
    for e in entries:
        try:
            if time.time() - e.stat().st_mtime > STALE:
                e.unlink()
            else:
                alive = True
        except OSError:
            continue
    return alive
