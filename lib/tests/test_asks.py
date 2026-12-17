"""What a project needs and what a machine allows are two things ( ADR 0057 ): how each is said, and written for errand's program."""
import json

import errand
from errand import config as C, declared as D, test

from declaring import project, refused

NEEDS = '''
import errand
errand.envs[ "jax" ] = errand.Env( python = "3.13", compilers = [ "c++23", "cuda" ], packages = [ "cmake" ],
                                   pip = [ "optax", errand.when( "cuda >= 13", "jax[cuda13]", otherwise = "jax" ) ],
                                   vars = { "SETS": errand.when( "machine = lmo", "/data/sets", "linux, not cuda", "{root}/sets" ) },
                                   needs = { "gpus": 1 }, fp = "32|64" )
'''
MACHINES = '''
import errand
errand.machines[ "lmo" ] = errand.Machine( ssh = "lmo", store = "/data/errand", vars = { "HF_HOME": "/data/hf" } )
errand.machines[ "cinaps" ] = errand.Machine( ssh = errand.Ssh( host = "cinaps", options = [ "-C" ] ), store = "/work/errand", slurm = errand.Slurm( time = "2:00:00" ),
    nodes = { "n22": errand.Node( "node22", gpus = 2, cuda = "13", partition = "gpu" ), "n15": errand.Node( [ "node15", "node17" ], cpus = 56 ),
              "n14": errand.Node( ssh = "node14", vars = { "OMP_NUM_THREADS": "8" } ) } )
'''

if test( "a project says what it needs in named fields, and what changes with the place by a condition" ):
    with project( NEEDS ) as root:
        doc = json.loads( json.dumps( D.document( root ) ) )
        jax = doc[ "envs" ][ "jax" ]
        assert doc[ "not_data" ] == [ ] and jax[ "stack" ] == [ ] and jax[ "tags" ] == { "fp": "32|64" } and jax[ "needs" ] == { "gpus": 1 }, jax
        assert jax[ "asks" ] == {
            "python": "3.13", "packages": [ "cmake" ], "compilers": [ "c++23", "cuda" ],
            "pip" : [ "optax", { "when": [ [ "cuda >= 13", "jax[cuda13]" ] ], "otherwise": "jax" } ],
            "vars": { "SETS": { "when": [ [ "machine = lmo", "/data/sets" ], [ "linux, not cuda", "{root}/sets" ] ] } } }, jax[ "asks" ]

if test( "what is asked is checked where it is written" ):
    layer = errand.Vars( { "A": "1" } )
    refused( lambda: errand.Env( [ layer ], pip = [ "numpy" ] ), "not both" )
    refused( lambda: errand.Env( pip = "numpy" ), "a list", kind = TypeError )
    refused( lambda: errand.Env( pip = errand.when( "cuda", [ "cupy" ] ) ), "a list", kind = TypeError )
    refused( lambda: errand.Env( pip = [ 3 ] ), "each one is a string", kind = TypeError )
    refused( lambda: errand.Env( python = 3.13 ), '"3.13"', kind = TypeError )
    refused( lambda: errand.Env( compilers = [ "g++" ] ), "a language" )
    refused( lambda: errand.Env( packages = [ "brew:gmp" ] ), "nothing of 'brew'" )
    refused( lambda: errand.when( "cuda 13", "x" ), "'cuda 13' is no condition" )
    refused( lambda: errand.when( "linux, solaris", "x" ), "'solaris'" )
    refused( lambda: errand.when( "linux" ), "goes with its value", kind = TypeError )

if test( "a machine is written once, and each of its nodes is a place: the layers that lead there, and what is said of it" ):
    with project( MACHINES ) as root:
        doc = json.loads( json.dumps( D.document( root ) ) )
        assert doc[ "not_data" ] == [ ] and list( doc[ "machines" ] ) == [ "lmo", "cinaps", "n22", "n15", "n14" ], doc[ "machines" ]
        assert doc[ "offers" ][ "lmo" ] == { "machine": "lmo", "cuda": None, "vars": { "HF_HOME": "/data/hf" }, "nodes": [ ] }
        assert doc[ "offers" ][ "cinaps" ][ "nodes" ] == [ "n22", "n15", "n14" ]
        ssh, slurm = doc[ "machines" ][ "n22" ]
        assert ssh[ "host" ] == "cinaps" and ssh[ "options" ] == [ "-C" ] and ssh[ "store" ] == "/work/errand", ssh
        assert slurm == { "type": "Slurm", "time": "2:00:00", "partition": "gpu", "nodelist": "node22" }, "what it has is not what a run asks: %s" % slurm
        assert doc[ "machines" ][ "n15" ][ 1 ][ "nodelist" ] == [ "node15", "node17" ]
        assert [ l[ "type" ] for l in doc[ "machines" ][ "cinaps" ] ] == [ "Ssh" ], "the machine itself is where one logs in"
        assert [ ( l[ "type" ], l[ "host" ], l[ "store" ] ) for l in doc[ "machines" ][ "n14" ] ] == [ ( "Ssh", "node14", "/work/errand" ) ]
        n22, n15, n14 = ( doc[ "offers" ][ n ] for n in ( "n22", "n15", "n14" ) )
        assert ( n22[ "machine" ], n22[ "cuda" ], n22[ "gpus" ] ) == ( "cinaps", "13", 2 ), n22
        assert n15[ "cuda" ] is False and n15[ "cpus" ] == 56, "no card said of a node of the scheduler: none, nothing can be asked of it"
        assert n14[ "cuda" ] is None and n14[ "vars" ] == { "OMP_NUM_THREADS": "8" }, "seen there"

if test( "a machine is refused where it is written: a node nobody leads to, a name that is another's, a card that is no version" ):
    refused( lambda: errand.Machine( ssh = "h", nodes = { "n": errand.Node( "node1" ) } ), "Machine( slurm = errand.Slurm( ) )" )
    refused( lambda: errand.Machine( ssh = "h", slurm = errand.Slurm(), nodes = { "n": errand.Node( "node1", gpus = 2 ) } ), "how far their driver goes" )
    refused( lambda: errand.Machine( ssh = "h", cuda = 13 ), 'as "13"' )
    refused( lambda: errand.Machine( ssh = None ), "the host", kind = TypeError )
    refused( lambda: errand.Node( "node1", store = "/x" ), "store", kind = TypeError )
    refused( lambda: errand.Node( "node1", ssh = "node1", partition = "gpu" ), "no scheduler" )
    C.machines[ "a" ] = errand.Machine( ssh = "a", slurm = errand.Slurm(), nodes = { "n": errand.Node( "x" ) } )
    refused( lambda: C.machines.__setitem__( "b", errand.Machine( ssh = "b", slurm = errand.Slurm(), nodes = { "n": errand.Node( "y" ) } ) ), "another machine's" )
    C.reset()

if test( "what is installed as it is edited is found from the project, wherever the environment is written" ):
    with project( above = 'import errand\nerrand.envs[ "e" ] = errand.Env( develop = [ "lib", errand.when( "linux", "proj" ) ] )\n' ) as root:
        asks = D.document( root )[ "envs" ][ "e" ][ "asks" ]
        assert asks[ "develop" ] == [ "../lib", { "when": [ [ "linux", "." ] ] } ], asks
