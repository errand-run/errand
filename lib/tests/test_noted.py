"""What a node was seen to have goes in the file that declares it, and nothing else of the file moves."""
import tempfile
from pathlib import Path

from errand import noted as N, test

CONF = '''"""My machines — à moi."""
import errand

errand.add_machine( "lab", ssh = "lab", slurm = errand.Slurm( ), nodes = {
    # two cards
    "n22": errand.Node( "node22" ),
    "é21": errand.Node( "node21", time = "2-00:00:00" ),   # no card
    "said": errand.Node( "node3", has = errand.Cpu( 4 ) ),
    "split": errand.Node(
        "node4",
        partition = ( "gpu" ),
    ),
    **{ f"a{i}": errand.Node( f"nodea{i}" ) for i in range( 3 ) },
} )
errand.machines[ "one" ] = errand.Machine( ssh = "one" )
'''
HAS = '[ errand.Cpu( 64, "avx2" ) ]'

if test( "one thing is added to the declaration of a node, and the rest of the file stays as it was" ):
    for place, before in { "n22": 'Node( "node22"', "é21": 'time = "2-00:00:00"', "one": 'Machine( ssh = "one"', "lab": "range( 3 ) },\n}" }.items():
        assert N.noted( CONF, place, HAS ) == CONF.replace( before, f"{before}, has = {HAS}" ), place

if test( "what is said already, or has nowhere to be written, is left" ):
    for place in ( "said", "a1", "nobody" ):
        assert N.noted( CONF, place, HAS ) is None, place
    assert N.noted( CONF + 'errand.add_machine( "two", ssh = "x", nodes = { "n22": errand.Node( "y" ) } )\n', "n22", HAS ) is None, "two places of one name"
    assert N.noted( CONF, "split", HAS ) is None, "where it cannot be added safely, it is not"

if test( "the file is written whole, with the name its modules have there" ):
    with tempfile.TemporaryDirectory() as tmp:
        at = Path( tmp ) / "errand-conf.py"
        at.write_text( 'import errand as e\ne.add_machine( "m", ssh = "m" )\n' )
        at.chmod( 0o640 )
        assert N.main( [ str( at ), "m", HAS ] ) == 0 and at.read_text().endswith( 'ssh = "m", has = [ e.Cpu( 64, "avx2" ) ] )\n' )
        assert at.stat().st_mode & 0o777 == 0o640 and [ p.name for p in Path( tmp ).iterdir() ] == [ "errand-conf.py" ]
        assert N.main( [ str( at ), "m", HAS ] ) == N.NOWHERE
