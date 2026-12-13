"""chan ( ADR 0051 ): errand's copy of the reference parser gives what the conformance vectors say; the copy is the project's."""
import hashlib
import json
from pathlib import Path

from errand import test
from errand import chan

HERE = Path( __file__ ).resolve().parent
VECTORS = HERE / "chan" / "cases.json"
CHAN = Path.home() / "Projects" / "chan"            # the project the format lives in, when it is beside


def cases( ):
    return json.loads( VECTORS.read_text() )


if test( "every vector parses to its records, and what is encoded parses back to them" ):
    for c in cases():
        assert chan.parse( c[ "text" ] ) == c[ "records" ], c[ "name" ]
        assert chan.parse( chan.encode( c[ "records" ] ) ) == c[ "records" ], c[ "name" ]


if test( "the incremental reader gives the same records, however the lines come" ):
    for c in cases():
        p, got = chan.Parser(), [ ]
        for line in c[ "text" ].split( "\n" ):
            got += p.feed( line )
        assert got + p.flush() == c[ "records" ], c[ "name" ]


if test( "a run's output mixes raw lines and records: n3's error, as it says it" ):
    text = "\n".join( [ "starting",
                        "error[n3]      | operands",
                        " v             | 1",
                        " message       | no",
                        " note          | left",
                        "  at           | f.tl:2:5-6",
                        " note          | right",
                        "done" ] )
    got = chan.parse( text )
    assert [ r.get( "name", "raw" ) for r in got ] == [ "raw", "error", "raw" ], got
    e = got[ 1 ]
    assert e[ "tag" ] == "n3" and e[ "fields" ][ "message" ][ 0 ][ "value" ] == "no"
    assert [ n[ "value" ] for n in e[ "fields" ][ "note" ] ] == [ "left", "right" ]
    assert e[ "fields" ][ "note" ][ 0 ][ "fields" ][ "at" ][ 0 ][ "value" ] == "f.tl:2:5-6"


if test( "the copy is the project's: the same bytes as chan.py, and the same vectors" ):
    if not ( CHAN / "chan.py" ).is_file():
        pass                                         # chan is not beside: the copy is what there is
    else:
        digest = lambda p: hashlib.sha256( Path( p ).read_bytes() ).hexdigest()
        assert digest( chan.__file__ ) == digest( CHAN / "chan.py" ), "errand/chan.py is not ~/Projects/chan/chan.py: copy it again"
        assert digest( VECTORS ) == digest( CHAN / "vectors" / "cases.json" ), "lib/tests/chan/cases.json is not chan's vectors: copy it again"
