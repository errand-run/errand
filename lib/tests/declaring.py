"""A project and what it declares, for the tests."""
import contextlib
import os
import tempfile
from pathlib import Path

from errand import config as C, local


@contextlib.contextmanager
def project( text = None, /, user = None, above = None, **beside ):
    """a project whose own file is `text`, under a directory whose file is `above`, with the user's -> its root; `beside`: modules
    next to its file. What they declare, and what is read here of the suite's own, is put back"""
    kept = dict( local._values ), list( local._files ), local._root, os.environ.get( C.CONFIG_DIR )
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path( tmp ).resolve()
        root = tmp / "up" / "proj"
        for d in ( root, tmp / "user" ):
            d.mkdir( parents = True )
        for at, said in ( ( tmp / "user", user ), ( tmp / "up", above ), ( root, text ) ):
            if said is not None:
                ( at / C.CONF_FILE ).write_text( said )
        for name, said in beside.items():
            ( root / f"{name}.py" ).write_text( said )
        os.environ[ C.CONFIG_DIR ] = str( tmp / "user" )
        try:
            yield root
        finally:
            os.environ.pop( C.CONFIG_DIR, None ) if kept[ 3 ] is None else os.environ.__setitem__( C.CONFIG_DIR, kept[ 3 ] )
            C.reset()
            local._values.clear()
            local._values.update( kept[ 0 ] )
            local._files, local._root = kept[ 1 : 3 ]


def refused( fn, *said, kind = ValueError ):
    try:
        fn()
    except kind as err:
        for s in said:
            assert s in str( err ), err
    else:
        assert False, f"not refused: {said}"
