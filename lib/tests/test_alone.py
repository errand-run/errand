"""errand's Python with no errand: no program, no run -- what a library may call by hand, and what it gets."""
import os
import subprocess
import sys
import tempfile
from pathlib import Path

from errand import test

import errand
from errand import layers, stacks

LIB = str( Path( errand.__file__ ).resolve().parents[ 1 ] )


def alone( code: str, cwd, **env ):
    """`code` in a Python that knows of no run and of no program"""
    e = { k: v for k, v in os.environ.items() if not k.startswith( "ERRAND" ) and k not in ( "PATH", "PYTHONPATH" ) }
    e.update( { "PATH": str( cwd ), "PYTHONPATH": LIB, "PYTHONIOENCODING": "utf-8", **env } )
    # ( the program of the environment the tests run in is beside its Python: hidden )
    head = "import sys, errand.launcher as L\nsys.executable = '/nowhere/python'\n"
    return subprocess.run( [ sys.executable, "-c", head + code ], cwd = cwd, env = e, stdout = subprocess.PIPE, stderr = subprocess.PIPE, text = True, encoding = "utf-8" )


if test( "with no errand: a step, a result are nothing; a view says where it is; a build directory is the project's" ):
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path( tmp ).resolve()
        r = alone( "import errand\nfrom errand import layers, stacks\nerrand.step( 'a', done = .5 ); errand.result( x = 1 )\nassert errand.require( gpus = 1 ) == [ ]\n"
                   "assert errand.view( 'v.html', title = 'V', content = '<p>' )\nassert errand.view( 'v.html' )\n"
                   "assert errand.view( 's.sviz', open = errand.Static() )\nprint( errand.out_dir(), errand.has_tag( 'cuda' ) )", tmp )
        assert r.returncode == 0 and r.stdout == "out True\n", r
        lines = r.stderr.splitlines()
        assert len( lines ) == 2 and "V  file:///" in lines[ 0 ] and "s.sviz  file:///" in lines[ 1 ] and "errand open" not in r.stderr, r.stderr
        assert ( tmp / "v.html" ).read_text() == "<p>"
        # a stream that has not the letter, or is closed: the program goes on
        r = alone( "import errand\nfrom errand import layers, stacks\nassert errand.view( 'v.html' )\nprint( 'on' )", tmp, PYTHONIOENCODING = "ascii:strict" )
        assert r.returncode == 0 and r.stdout == "on\n" and "v.html" in r.stderr, r
        r = alone( "import errand, sys\nsys.stderr = None\nassert errand.view( 'v.html' )\nprint( 'on' )", tmp )
        assert r.returncode == 0 and r.stdout == "on\n", r

        where = "import errand\nfrom errand import layers, stacks\nprint( errand.build_dir(), errand.build_dir( 'cmake' ), errand.build_dir( '../up' ), sep = '\\n' )"
        # ( in the store here, by project, never in the sources: ADR 0050 )
        key = "-" + str( tmp ).lstrip( "/" ).replace( os.sep, "--" ).replace( ":", "_" )
        base = tmp / "store" / "main" / "projects" / key / "caches" / "build" / "local"
        ( tmp / "sub" ).mkdir()
        ( tmp / "errand-conf.py" ).write_text( "errand.project( )\n" )
        alone_ = alone
        alone = lambda code, cwd, **env: alone_( code, cwd, **{ "ERRAND_CACHE_DIR": str( tmp / "store" ), **env } )
        r = alone( where, tmp / "sub" )
        assert r.returncode == 0 and r.stdout.splitlines() == [ str( base / "main" ), str( base / "cmake" ), str( base / ".._up" ) ], r
        assert ( base / "cmake" ).is_dir()
        # another program of that name says nothing of use; a run in a place without errand knows its place
        fake = tmp / "sub" / "errand"
        fake.write_text( "#!/bin/sh\necho hello\n" )
        fake.chmod( 0o755 )
        if os.name != "nt":
            assert alone( where, tmp / "sub" ).stdout.splitlines()[ 0 ] == str( base / "main" )
        r = alone( where, tmp / "sub", ERRAND_BUILDS = str( tmp / "b" ), ERRAND_BUILD_DIR = str( tmp / "b" / "main" ) )
        assert r.stdout.splitlines()[ :2 ] == [ str( tmp / "b" / "main" ), str( tmp / "b" / "cmake" ) ], r
        assert not ( tmp / "errand-outputs" ).exists()
        alone = alone_


if test( "what declares environments may be named by the surroundings, and says what it read" ):
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path( tmp ).resolve()
        ( tmp / "mine.py" ).write_text( "import errand\nfrom errand import layers, stacks\ndef provide( root ):\n    said = root / 'places.txt'\n"
                                        "    errand.envs[ said.read_text().strip() ] = stacks.Stack( [ ] )\n    return [ said ]\n" )
        ( tmp / "places.txt" ).write_text( "there\n" )
        e = { **os.environ, "PYTHONPATH": os.pathsep.join( [ LIB, str( tmp ) ] ), "ERRAND_PROVIDERS": "mine:provide, nothing.there" }
        r = subprocess.run( [ sys.executable, "-m", "errand.declared", str( tmp ) ], env = e, stdout = subprocess.PIPE, stderr = subprocess.PIPE, text = True )
        import json
        doc = json.loads( r.stdout )
        assert doc[ "envs" ][ "there" ][ "provided" ] and [ f[ "path" ] for f in doc[ "files" ] ] == [ str( tmp / "places.txt" ) ], doc
        assert "nothing.there" in r.stderr, r.stderr


if test( "with no program: data at a URL is fetched to the copies the program keeps, whole or not there; a path is itself" ):
    import hashlib
    import http.server
    import json
    import threading
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path( tmp ).resolve()
        ( tmp / "here" ).mkdir()
        ( tmp / "srv" ).mkdir()
        ( tmp / "srv" / "a b.bin" ).write_bytes( b"data" * 1000 )
        ( tmp / "srv" / "c.bin" ).write_bytes( b"other" )
        handler = lambda *a, **k: http.server.SimpleHTTPRequestHandler( *a, directory = str( tmp / "srv" ), **k )
        http.server.SimpleHTTPRequestHandler.log_message = lambda *a: None
        server = http.server.ThreadingHTTPServer( ( "127.0.0.1", 0 ), handler )
        threading.Thread( target = server.serve_forever, daemon = True ).start()
        base = f"http://127.0.0.1:{server.server_address[ 1 ]}"
        url, sha = base + "/a%20b.bin", hashlib.sha256( b"data" * 1000 ).hexdigest()
        cache = tmp / "cache"
        get = lambda *a, **env: alone( f"import errand\nfrom errand import layers, stacks\nprint( errand.local_path( { ', '.join( map( repr, a ) ) } ) )", tmp / "here",
                                       **{ "ERRAND_CACHE_DIR": str( cache ), **env } )
        d = cache / "main" / "held" / "data"
        want = d / sha / "a_b.bin"
        r = get( url )
        assert r.returncode == 0 and r.stdout.strip() == str( want ) and want.read_bytes() == b"data" * 1000, r
        index = json.loads( ( d / "by-address" / ( hashlib.sha256( url.encode() ).hexdigest()[ :32 ] + ".json" ) ).read_text() )
        assert index[ "sha256" ] == sha and index[ "name" ] == "a_b.bin", index
        journal = [ json.loads( l ) for f in ( d / "errand-cache-journal" ).iterdir() for l in f.read_text().splitlines() ]
        assert [ l[ "op" ] for l in journal ] == [ "create", "use" ] and journal[ 0 ][ "entry" ] == sha, journal
        ( tmp / "srv" / "a b.bin" ).unlink()                            # there already: not asked again, by its URL or by its hash
        assert get( url ).stdout.strip() == str( want ) and get( base + "/gone.bin", sha, "a_b.bin" ).stdout.strip() == str( want )
        r = alone( f"import errand\nfrom errand import layers, stacks\nprint( errand.download( {url!r} ) )", tmp / "here", ERRAND_CACHE_DIR = str( cache ) )
        assert r.stdout.strip() == str( want ), r                       # its name of before
        r = get( base + "/nowhere.bin" )
        assert r.returncode != 0 and "404" in r.stderr, r
        r = get( base + "/c.bin", sha.replace( sha[ 0 ], "0" ) )
        assert r.returncode != 0 and "as asked -- removed" in r.stderr, r
        assert not list( ( d / ".errand-work" / "parts" ).iterdir() ) and not list( ( d / ".errand-work" / "locks" ).iterdir() )
        r = get( "http://127.0.0.1:9/x" )                               # nobody answers there
        assert r.returncode != 0 and "RuntimeError: http://127.0.0.1:9/x" in r.stderr, r
        r = get( "http://127.0.0.1:9/x", ERRAND_NO_INTERNET = "1" )
        assert r.returncode != 0 and "ERRAND_NO_INTERNET" in r.stderr, r
        r = get( base + "/c.bin", None, "../up" )
        assert r.returncode != 0 and "the name of a file" in r.stderr, r
        # the project's downloads of before are read, and not filled
        old = tmp / "here" / "errand-cache" / "downloads"
        ( old / ( "f" * 64 ) ).mkdir( parents = True )
        ( old / ( "f" * 64 ) / "old.bin" ).write_text( "old" )
        ( old / "by-url" ).mkdir()
        ( old / "by-url" / ( hashlib.sha256( ( base + "/old.bin" ).encode() ).hexdigest()[ :32 ] + ".json" ) ).write_text(
            json.dumps( { "url": base + "/old.bin", "sha256": "f" * 64, "name": "old.bin" } ) )
        assert get( base + "/old.bin" ).stdout.strip() == str( old / ( "f" * 64 ) / "old.bin" )
        # a path of this machine is itself; another machine's needs the program
        assert get( ( tmp / "srv" / "c.bin" ).as_uri() ).stdout.strip() == str( tmp / "srv" / "c.bin" )
        r = get( "file:///nowhere/other.bin" )
        assert r.returncode != 0 and "RuntimeError: file:///nowhere/other.bin" in r.stderr, r
        r = get( "errand://lmo/data/x" )
        assert r.returncode != 0 and "program is needed" in r.stderr, r
        server.shutdown()


if test( "a cache zone outside any project, a library's cache by hand, in a run, and with nowhere of one's own" ):
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path( tmp ).resolve()
        r = alone( "import errand\nfrom errand import layers, stacks\nprint( errand.cache_dir( '/data-cache' ) )", tmp )
        assert r.stdout.strip() == str( tmp / "data-cache" ) and ( tmp / "data-cache" ).is_dir(), r
        where = lambda **env: alone( "import errand\nfrom errand import layers, stacks\nprint( errand.library_cache( 'mylib' ) )", tmp, **{ "HOME": str( tmp / "home" ), "XDG_CACHE_HOME": "", **env } )
        if os.name != "nt":
            r = where()
            own = tmp / "home" / ( "Library/Caches/mylib" if sys.platform == "darwin" else ".cache/mylib" )
            assert r.returncode == 0 and r.stdout.strip() == str( own ) and not r.stderr, r
            assert ( own / "CACHEDIR.TAG" ).read_text().startswith( "Signature: 8a477f597d28d172789f06886806bc55" )
            r = where( ERRAND_CACHES = str( tmp / "caches" ) )
            assert r.stdout.strip() == str( tmp / "caches" / "mylib" ), r
            ( tmp / "file" ).write_text( "" )
            r = where( ERRAND_CACHES = str( tmp / "file" / "x" ) )
            assert r.stdout.strip() == str( own ) and "cannot be written" in r.stderr, r
            ( tmp / "t" ).mkdir()
            nowhere = { "HOME": str( tmp / "file" / "h" ), "XDG_CACHE_HOME": str( tmp / "file" / "c" ), "TMPDIR": str( tmp / "t" ) }
            last = tmp / "t" / f"mylib-cache-{os.getuid()}"
            r = where( **nowhere )
            assert r.stdout.strip() == str( last ) and last.stat().st_mode & 0o777 == 0o700, r
            last.chmod( 0o777 )                                          # others may write in it: what it holds is run
            r = where( **nowhere )
            assert r.returncode != 0 and "no cache directory for mylib" in r.stderr, r
        for bad in ( "", "..", "a/b" ):
            assert "the name of a library" in alone( f"import errand\nfrom errand import layers, stacks\nerrand.library_cache( {bad!r} )", tmp ).stderr


if test( "a step's line: the scales said, merged between two writes; what JSON cannot say left out" ):
    import json
    with tempfile.TemporaryDirectory() as tmp:
        journal = Path( tmp ) / "steps.jsonl"
        r = alone( "import errand\nfrom errand import layers, stacks\nerrand.step( 'a', residual = errand.Log( 1 ) )\nerrand.step( loss = float( 'nan' ), cfl = errand.Lin( 2 ), done = float( 'inf' ) )\n"
                   "errand.step( residual = errand.Log( .5 ) )", tmp, ERRAND_STEPS = str( journal ) )
        assert r.returncode == 0, r
        said = { }
        for line in journal.read_text().splitlines():
            one = json.loads( line, parse_constant = lambda word: 1 / 0 )         # NaN, Infinity: no JSON
            said.update( one, scales = { **said.get( "scales", { } ), **one.get( "scales", { } ) } )
        del said[ "t" ]
        assert said == { "text": "a", "residual": .5, "cfl": 2.0, "scales": { "residual": "log", "cfl": "lin" } }, said


if test( "a lock of directories: one holder at a time; one left by a process that died is taken over; errand's own is waited for" ):
    import json
    import threading
    import time
    from errand.dirlock import DirLock, STALE
    with tempfile.TemporaryDirectory() as tmp:
        lock, count = Path( tmp ) / "l.lock", Path( tmp ) / "count"
        count.write_text( "0" )

        def add( ):
            for _ in range( 10 ):
                with DirLock( lock ):
                    count.write_text( str( int( count.read_text() ) + 1 ) )

        workers = [ threading.Thread( target = add ) for _ in range( 8 ) ]
        for w in workers:
            w.start()
        for w in workers:
            w.join()
        assert count.read_text() == "80" and sorted( p.name for p in Path( tmp ).iterdir() ) == [ "count" ]
        # left by one that died: silent for longer than STALE
        lock.mkdir()
        ( lock / "intent.json" ).write_text( json.dumps( { "host": "elsewhere", "pid": 4242 } ) )
        old = time.time() - 2 * STALE
        os.utime( lock / "intent.json", ( old, old ) )
        with DirLock( lock ):
            assert json.loads( ( lock / "intent.json" ).read_text() ).get( "pid" ) == 0
        assert not lock.exists()
        # one that says it is there ( errand's own, every 10 s ): waited for
        lock.mkdir()
        ( lock / "intent.json" ).write_text( json.dumps( { "host": "elsewhere", "pid": 4242 } ) )
        took = [ ]
        t = threading.Thread( target = lambda: took.append( DirLock( lock ).__enter__() ) )
        t.start()
        t.join( 1 )
        assert not took
        import shutil
        shutil.rmtree( lock )
        t.join( 5 )
        assert took
        took[ 0 ].__exit__( None, None, None )


if test( "a lock of directories: who waits gives up once what it waited for is made; shared holders keep out who takes it alone" ):
    import threading
    import time
    from errand.dirlock import DirLock
    with tempfile.TemporaryDirectory() as tmp:
        lock, made = Path( tmp ) / "kernel", Path( tmp ) / "made"
        first = DirLock( lock, "a kernel" )
        assert first.acquire()
        assert DirLock( lock ).holder().startswith( "a kernel on " )
        gave_up = [ ]
        t = threading.Thread( target = lambda: gave_up.append( not DirLock( lock ).acquire( until = made.exists ) ) )
        t.start()
        time.sleep( .5 )
        made.mkdir()
        t.join( 5 )
        assert gave_up == [ True ]
        first.release()
        assert not lock.exists()
        # two read at once; who writes waits for both
        order = [ ]
        def read( name ):
            with DirLock( lock ).shared():
                order.append( f"{name} in" )
                time.sleep( .6 )
                order.append( f"{name} out" )
        readers = [ threading.Thread( target = read, args = ( n, ) ) for n in "ab" ]
        for r in readers:
            r.start()
        time.sleep( .3 )
        with DirLock( lock ):
            order.append( "write" )
        for r in readers:
            r.join()
        assert order.index( "write" ) == 4 and sorted( order[ :2 ] ) == [ "a in", "b in" ], order
        assert sorted( p.name for p in Path( tmp ).iterdir() ) == [ "kernel.shared", "made" ]


if test( "a file of entries run as a script says that none of them ran, and fails" ):
    import subprocess
    with tempfile.TemporaryDirectory() as tmp:
        f = Path( tmp ) / "test_x.py"
        f.write_text( 'from errand import test\n\nif test( "a" ):\n    print( "ran a" )\n' )
        done = subprocess.run( [ sys.executable, str( f ) ], capture_output = True, text = True, cwd = tmp,
                               env = { **os.environ, "PYTHONPATH": str( Path( errand.__file__ ).resolve().parent.parent ) } )
        assert done.returncode == 1 and "ran a" not in done.stdout, done
        assert "its 1 entry did not run ( errand run 'test_x.py::*' runs them )" in done.stderr, done.stderr


if test( "a lock of directories whose holder was killed is taken at once on the same machine" ):
    import subprocess
    import time
    from errand.dirlock import DirLock
    with tempfile.TemporaryDirectory() as tmp:
        lock = Path( tmp ) / "l.lock"
        code = f"from errand.dirlock import DirLock\nimport time\nDirLock( {str( lock )!r} ).acquire()\nprint( 'held', flush = True )\ntime.sleep( 60 )\n"
        child = subprocess.Popen( [ sys.executable, "-c", code ], stdout = subprocess.PIPE, text = True,
                                  env = { **os.environ, "PYTHONPATH": str( Path( errand.__file__ ).resolve().parent.parent ) } )
        assert child.stdout.readline().strip() == "held"
        child.kill()
        child.wait()
        t0 = time.time()
        with DirLock( lock ):
            pass
        assert time.time() - t0 < 5, time.time() - t0
