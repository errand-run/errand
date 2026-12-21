"""What a machine was seen to have goes between errand's marks in the file that declares it, and nothing else of the file moves."""
import tempfile
from pathlib import Path

from errand import marks as M, noted as N, test

CONF = '''"""My machines — à moi."""
from errand import add_machine, add_partition, Ssh, Slurm, Partition, Gpu

add_machine( "lmo", access = Ssh(), store = "/data/errand" )   # mine
add_machine( "cinaps", access = Ssh(), computes = False )
add_partition( "cinaps-nodes", access = Slurm( "cinaps" ) )
add_machine( "node*", access = Partition( "cinaps-nodes" ) )
add_machine( "node22", hardware = [ Gpu( ram = "46G", cuda = "?" ) ] )
add_machine( "node23", hardware = [
    Gpu( ram = "46G" ),   # what I say of it
] )
for i in range( 3 ):
    add_machine( f"a{i}", access = Ssh() )
'''
HW = '[ errand.Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ), errand.Cpu( 56, "avx512vl" ) ]'
SEEN = '''    # ---- written by errand ----
    Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ),
    Cpu( 56, "avx512vl" ),
    # ---- end ----
'''

if test( "what is seen goes between the marks, in a list of the call that declares the machine, and the rest stays as it was" ):
    out = N.noted( CONF, "lmo", HW, "[ errand.Apptainer() ]" )
    assert out.splitlines()[ 1 ].endswith( "Gpu, Apptainer, Cpu" ), "named as the file names errand's"
    assert 'store = "/data/errand", hardware = [\n' + SEEN + '], tools = [\n    # ---- written by errand ----\n    Apptainer(),\n' in out, out
    assert out.count( "# mine" ) == 1 and out.endswith( CONF.split( "# mine\n" )[ 1 ] )

if test( "the modules of a cluster are written as the tools it has" ):
    out = N.noted( CONF, "lmo", HW, '[ errand.Singularity(), errand.Module( "Julia/1.11.6" ) ]' )
    assert 'tools = [\n    # ---- written by errand ----\n    Singularity(),\n    Module( "Julia/1.11.6" ),\n' in out and "Module, Singularity" in out.splitlines()[ 1 ], out
    out = N.noted( CONF, "lmo", HW, '[ errand.Module( "cuda/12.8.0", provides = [ errand.Cuda( "12.8" ) ] ), errand.Module( "Julia/1.11.6", provides = [ ] ) ]' )
    assert '    Module( "cuda/12.8.0", provides = [ Cuda( "12.8" ) ] ),\n    Module( "Julia/1.11.6", provides = [ ] ),\n' in out, out
    assert out.splitlines()[ 1 ].endswith( "Gpu, Cpu, Cuda, Module" ), "what a module provides, imported too"

if test( "what errand wrote is written again when it sees otherwise, and not when it sees the same" ):
    once = N.noted( CONF, "lmo", HW, "[ ]" )
    assert N.noted( once, "lmo", HW, "[ ]" ) == once and "tools" not in once, "nothing seen of its tools: no list for it"
    again = N.noted( once, "lmo", HW.replace( "13.2", "13.3" ), "[ ]" )
    assert again.count( "written by errand" ) == 1 and 'cuda = "13.3"' in again and "13.2" not in again

if test( "what errand leaves out of the modules it saw is said in a comment, at the end of the tools" ):
    # Jean Zay: 1400 modules, most of which nothing of errand's asks for; before, each had its line
    out = N.noted( CONF, "lmo", HW, '[ errand.Module( "cuda/12.8.0", provides = [ errand.Cuda( "12.8" ) ] ) ]', "", "and 1385 other modules" )
    assert '    Module( "cuda/12.8.0", provides = [ Cuda( "12.8" ) ] ),\n    # and 1385 other modules\n    # ---- end ----\n' in out, out
    assert N.noted( out, "lmo", HW, '[ errand.Module( "cuda/12.8.0", provides = [ errand.Cuda( "12.8" ) ] ) ]', "", "and 1385 other modules" ) == out

if test( "what the user wrote stays first, which wins; a \"?\" of theirs is replaced by what is seen" ):
    out = N.noted( CONF, "node22", HW, "[ ]" )
    assert 'hardware = [ Gpu( ram = "46G", cuda = "13.2" ),\n' + SEEN + "] )" in out, out
    out = N.noted( CONF, "node23", HW, "[ ]" )
    assert 'Gpu( ram = "46G" ),   # what I say of it\n' + SEEN + "] )" in out, out
    assert N.noted( 'from errand import add_machine, Cpu\nadd_machine( "c", hardware = [ Cpu( 8, "?" ) ] )\n', "c", HW, "[ ]" ).startswith(
        'from errand import add_machine, Cpu, Gpu\nadd_machine( "c", hardware = [ Cpu( 8, "avx512vl" ),' )

if test( "a machine a name with a `*` stands for gets a call of its own, after that one's" ):
    out = N.noted( CONF, "node17", HW, "[ ]", "node*" )
    assert 'Partition( "cinaps-nodes" ) )\nadd_machine( "node17", hardware = [\n' + SEEN + '] )\nadd_machine( "node22"' in out, out

if test( "the marks are read back: which of the items of a list are errand's" ):
    out = N.noted( CONF, "node23", HW, "[ ]" )
    import ast
    call = M.declaring( ast.parse( out ), "node23" )[ 0 ]
    assert M.errands( out, M.keyword( call, "hardware" ).elts ) == [ False, True, True ]

if test( "what has nowhere to be written is left" ):
    for name in ( "a1", "nobody" ):
        assert N.noted( CONF, name, HW, "[ ]" ) is None, name
    assert N.noted( CONF + 'add_machine( "lmo", access = Ssh() )\n', "lmo", HW, "[ ]" ) is None, "two machines of one name"

if test( "the file is written whole, with the name its modules have there" ):
    with tempfile.TemporaryDirectory() as tmp:
        at = Path( tmp ) / "errand-conf.py"
        at.write_text( 'import errand as e\ne.add_machine( "m", access = e.Ssh() )\n' )
        at.chmod( 0o640 )
        assert N.main( [ str( at ), "m", HW, "[ ]" ] ) == 0 and '    e.Cpu( 56, "avx512vl" ),\n' in at.read_text()
        assert at.stat().st_mode & 0o777 == 0o640 and [ p.name for p in Path( tmp ).iterdir() ] == [ "errand-conf.py" ]
        assert N.main( [ str( at ), "m", HW, "[ ]" ] ) == N.UNCHANGED
        assert N.main( [ str( at ), "n", HW, "[ ]" ] ) == N.NOWHERE
