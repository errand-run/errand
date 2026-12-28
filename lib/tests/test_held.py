"""errand's own entries as a tool ( `errand.held` ): what a run says of each."""
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

import errand
from errand import test

LIB = str( Path( errand.__file__ ).resolve().parents[ 1 ] )


def held( root, name ):
    """-> ( the process, the lines of its report ) for the entry `name`, `file.py::entry`, of the project at `root`"""
    env = { k: v for k, v in os.environ.items() if not k.startswith( "ERRAND" ) }
    env.update( PYTHONPATH = LIB, PYTHONDONTWRITEBYTECODE = "1", ERRAND_ROOT = str( root ) )
    r = subprocess.run( [ sys.executable, "-m", "errand.held", "run", "--report", "report", name ], cwd = root, env = env,
                        stdout = subprocess.PIPE, stderr = subprocess.PIPE, text = True, encoding = "utf-8" )
    return r, [ json.loads( line ) for line in ( root / "report" ).read_text( encoding = "utf-8" ).splitlines() ]


# at its second reading, the one that runs it, the declaration is two lines lower
MOVES = '''import os, errand
at = 0 if os.environ.get( "ERRAND_ENTRY" ) else 1
if at and errand.test( "a" ):
    print( "ran" )
if not at and errand.test( "a" ):
    print( "ran" )
'''

if test( "an entry whose body did not run has not passed: its file read again declares it elsewhere" ):
    with tempfile.TemporaryDirectory() as tmp:
        root = Path( tmp ).resolve()
        ( root / "moves.py" ).write_text( MOVES )
        r, said = held( root, "moves.py::a" )
        assert r.returncode == 1 and "ran" not in r.stdout and "its body did not run" in r.stderr, r
        assert [ ( s[ "name" ], s[ "status" ] ) for s in said ] == [ ( "a", "FAIL" ) ] and "did not run" in said[ 0 ][ "message" ], said


if test( "an entry whose body ran has passed, one that leaves by itself too" ):
    with tempfile.TemporaryDirectory() as tmp:
        root = Path( tmp ).resolve()
        ( root / "stays.py" ).write_text( 'import sys, errand\nif errand.test( "a" ):\n    print( "ran" )\nif errand.test( "b" ):\n    sys.exit( 0 )\n' )
        for name in ( "a", "b" ):
            ( root / "report" ).unlink( missing_ok = True )
            r, said = held( root, f"stays.py::{name}" )
            assert r.returncode == 0 and [ s[ "status" ] for s in said ] == [ "PASS" ], ( r, said )


# a node that remembers the date and the size of the file before: what `stat` says there, until the file is opened
REMEMBERS = '''import os, sys
from importlib import _bootstrap_external as B
from pathlib import Path
old, new = "x = 'old'\\n", "x = 'newer'\\n"
at = Path( "part.py" )
at.write_text( old )
sys.dont_write_bytecode = False
sys.path.insert( 0, "" )
import part
before, stat = os.stat( at ), B._path_stat
at.write_text( new )
B._path_stat = lambda path: before if str( path ).endswith( "part.py" ) else stat( path )
def again():
    del sys.modules[ "part" ]
    import part
    return part.x
print( again() )
from errand import fresh
fresh.sources_under( "." )
print( again() )
'''

if test( "a source replaced a moment ago runs in its new version, where the disk's node still remembers the one before" ):
    with tempfile.TemporaryDirectory() as tmp:
        env = { k: v for k, v in os.environ.items() if k not in ( "PYTHONDONTWRITEBYTECODE", "PYTHONPYCACHEPREFIX" ) }
        r = subprocess.run( [ sys.executable, "-c", REMEMBERS ], cwd = tmp, env = { **env, "PYTHONPATH": LIB }, stdout = subprocess.PIPE, stderr = subprocess.PIPE, text = True )
        assert r.stdout.split() == [ "old", "newer" ], r
