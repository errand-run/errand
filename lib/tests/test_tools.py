"""What a project needs and what a machine allows are two things ( ADR 0057 ): how each is said, and written for errand's program."""
import json

import errand
from errand import config as C, declared as D, test

from declaring import project, refused

NEEDS = '''
import errand
errand.add_env( "jax", errand.Python( "3.13", pip = [ "optax", errand.when( "cuda >= 13", "jax[cuda13]", otherwise = "jax" ) ] ), errand.Cpp( 23 ),
    errand.Cuda( ">=13.3, <13.4", optional = True ), errand.Packages( "cmake" ), errand.Gpu( arch = ">=sm75", ram = "24G" ), errand.Cpu( "avx2" ),
    vars = { "SETS": errand.when( "machine = lmo", "/data/sets", "linux, not cuda", "{root}/sets" ) }, fp = "32|64" )

class Samtools( errand.Tool ):
    packages = [ "samtools{version}", "htslib" ]

errand.add_env( "bio", Samtools( "1.21" ) )
'''
MACHINES = '''
import errand
errand.add_machine( "lmo", ssh = "lmo", store = "/data/errand", vars = { "HF_HOME": "/data/hf" } )
errand.add_machine( "cinaps", ssh = errand.Ssh( host = "cinaps", options = [ "-C" ] ), store = "/work/errand", slurm = errand.Slurm( time = "2:00:00" ),
    nodes = { "n22": errand.Node( "node22", has = [ errand.Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ), errand.Cpu( 64, "avx2" ) ], partition = "gpu" ),
              "n15": errand.Node( [ "node15", "node17" ], has = errand.Cpu( 56 ) ),
              "n14": errand.Node( ssh = "node14", vars = { "OMP_NUM_THREADS": "8" } ) } )
'''

if test( "an environment is a list of modules, each with what is its own, and what changes with the place by a condition" ):
    with project( NEEDS ) as root:
        doc = json.loads( json.dumps( D.document( root ) ) )
        jax = doc[ "envs" ][ "jax" ]
        assert doc[ "not_data" ] == [ ] and jax[ "stack" ] == [ ] and jax[ "tags" ] == { "fp": "32|64" } and doc[ "first_env" ] == "jax", jax
        assert jax[ "asks" ] == { "vars": { "SETS": { "when": [ [ "machine = lmo", "/data/sets" ], [ "linux, not cuda", "{root}/sets" ] ] } }, "tools": [
            { "tool": "Python", "said": "Python( '3.13' )", "python": "3.13", "pip": [ "optax", { "when": [ [ "cuda >= 13", "jax[cuda13]" ] ], "otherwise": "jax" } ] },
            { "tool": "Cpp", "said": "Cpp( 23 )", "packages": [ { "when": [ [ "macos", "clangxx" ] ], "otherwise": "cxx-compiler" } ], "programs": { "CC": "cc", "CXX": "c++" }, "vars": { "CXXFLAGS": "-std=c++23" } },
            { "tool": "Cuda", "said": "Cuda( '>=13.3, <13.4', optional = True )", "version": ">=13.3, <13.4", "optional": True, "needs": "cuda >= 13", "gpu": True,
              "packages": [ "cuda-nvcc{version}" ], "programs": { "CUDACXX": "nvcc" } },
            { "tool": "Packages", "said": "Packages( 'cmake' )", "packages": [ "cmake" ] },
            { "tool": "Gpu", "said": "Gpu( arch = '>=sm75', ram = '24G' )", "needs": "gpu, sm >= 75, gpu_ram >= 24G", "gpu": True },
            { "tool": "Cpu", "said": "Cpu( 'avx2' )", "needs": "avx2" } ] }, jax[ "asks" ]
        bio = doc[ "envs" ][ "bio" ][ "asks" ][ "tools" ]
        assert bio == [ { "tool": "Samtools", "said": "Samtools( '1.21' )", "version": "1.21", "packages": [ "samtools{version}", "htslib" ] } ], bio

if test( "what is asked is checked where it is written" ):
    layer = errand.Vars( { "A": "1" } )
    refused( lambda: errand.Env( errand.Python( ), stack = [ layer ] ), "not both" )
    refused( lambda: errand.Env( errand.Python ), "called to make one", kind = TypeError )
    refused( lambda: errand.Env( errand.Python( "3.12" ), errand.Python( "3.13" ) ), "two versions of Python" )
    refused( lambda: errand.Env( errand.Python( ), needs = { "gpus": 1 } ), "the run's to say" )
    refused( lambda: errand.Python( pip = "numpy" ), "a list", kind = TypeError )
    refused( lambda: errand.Python( pip = errand.when( "cuda", [ "cupy" ] ) ), "a list", kind = TypeError )
    refused( lambda: errand.Python( pip = [ 3 ] ), "each one is a string", kind = TypeError )
    refused( lambda: errand.Python( 3.13 ), '"3.13"', kind = TypeError )
    refused( lambda: errand.Cpp( 21 ), "a norm of the language" )
    refused( lambda: errand.Cuda( "thirteen" ), "a version" )
    refused( lambda: errand.Packages( "brew:gmp" ), "nothing of 'brew'" )
    refused( lambda: errand.Env( errand.Gpu( 2 ) ), "--gpus 2" )
    refused( lambda: errand.Env( errand.Cpu( 8, "avx2" ) ), "--cpus 8" )
    refused( lambda: errand.Gpu( arch = "ampere" ), '"sm75"' )
    refused( lambda: errand.Cpu( "avx3" ), "'avx3' is no condition" )
    refused( lambda: errand.when( "cuda 13", "x" ), "'cuda 13' is no condition" )
    refused( lambda: errand.when( "linux, solaris", "x" ), "'solaris'" )
    refused( lambda: errand.when( "linux" ), "goes with its value", kind = TypeError )

if test( "a machine is written once, and each of its nodes is a place: the layers that lead there, and what is said of it" ):
    with project( MACHINES ) as root:
        doc = json.loads( json.dumps( D.document( root ) ) )
        assert doc[ "not_data" ] == [ ] and list( doc[ "machines" ] ) == [ "lmo", "cinaps", "n22", "n15", "n14" ], doc[ "machines" ]
        assert doc[ "offers" ][ "lmo" ] == { "machine": "lmo", "has": { }, "vars": { "HF_HOME": "/data/hf" }, "nodes": [ ] }
        assert doc[ "offers" ][ "cinaps" ][ "nodes" ] == [ "n22", "n15", "n14" ]
        ssh, slurm = doc[ "machines" ][ "n22" ]
        assert ssh[ "host" ] == "cinaps" and ssh[ "options" ] == [ "-C" ] and ssh[ "store" ] == "/work/errand", ssh
        assert slurm == { "type": "Slurm", "time": "2:00:00", "partition": "gpu", "nodelist": "node22" }, "what it has is not what a run asks: %s" % slurm
        assert doc[ "machines" ][ "n15" ][ 1 ][ "nodelist" ] == [ "node15", "node17" ]
        assert [ l[ "type" ] for l in doc[ "machines" ][ "cinaps" ] ] == [ "Ssh" ], "the machine itself is where one logs in"
        assert [ ( l[ "type" ], l[ "host" ], l[ "store" ] ) for l in doc[ "machines" ][ "n14" ] ] == [ ( "Ssh", "node14", "/work/errand" ) ]
        n22, n15, n14 = ( doc[ "offers" ][ n ] for n in ( "n22", "n15", "n14" ) )
        assert n22[ "machine" ] == "cinaps" and n22[ "has" ] == { "gpu": { "count": 2, "arch": "sm86", "ram": "48G", "cuda": "13.2" },
                                                                   "cpu": { "count": 64, "flags": [ "avx2" ] } }, n22
        assert n15[ "has" ] == { "cpu": { "count": 56 } } and n14[ "has" ] == { }, "what is not said is seen there"
        assert n14[ "vars" ] == { "OMP_NUM_THREADS": "8" }

if test( "a machine is refused where it is written: a node nobody leads to, a name that is another's, what is asked in place of what is had" ):
    refused( lambda: errand.Machine( ssh = "h", nodes = { "n": errand.Node( "node1" ) } ), "Machine( slurm = errand.Slurm( ) )" )
    refused( lambda: errand.Machine( ssh = "h", has = [ errand.Gpu( arch = ">=sm75" ) ] ), "not what is asked of it" )
    refused( lambda: errand.Machine( ssh = "h", has = [ errand.Cpu( 4 ), errand.Cpu( "avx2" ) ] ), "two Cpu" )
    refused( lambda: errand.Node( "node1", has = [ "2 gpus" ] ), "what it has", kind = TypeError )
    refused( lambda: errand.Machine( ssh = None ), "the host", kind = TypeError )
    refused( lambda: errand.Node( "node1", store = "/x" ), "store", kind = TypeError )
    refused( lambda: errand.Node( "node1", ssh = "node1", partition = "gpu" ), "no scheduler" )
    errand.add_machine( "a", ssh = "a", slurm = errand.Slurm(), nodes = { "n": errand.Node( "x" ) } )
    refused( lambda: errand.add_machine( "b", ssh = "b", slurm = errand.Slurm(), nodes = { "n": errand.Node( "y" ) } ), "another machine's" )
    refused( lambda: errand.Machine( ssh = "h", via = "sif" ), "'direct' or 'image'" )
    refused( lambda: errand.Machine( ssh = "h", image_tool = "singularity" ), "errand.ImageTool", kind = TypeError )
    refused( lambda: errand.ImageTool( "docker" ), "apptainer or singularity" )
    refused( lambda: errand.ImageTool( "singularity", install = "idrcontmgr cp {image}" ), "the two together" )
    refused( lambda: errand.Env( [ errand.Vars( { } ) ], via = "image" ), "a list of layers says its own" )
    C.reset()

if test( "how a machine runs images, and how an environment goes there, are written for errand's program" ):
    errand.add_machine( "jz", ssh = "jz", via = "image", image_tool = errand.ImageTool( "singularity", module = "singularity", install = "idrcontmgr cp {image}",
                                                                                         run_from = "$SINGULARITY_ALLOWED_DIR" ) )
    errand.add_machine( "lmo", ssh = "lmo", builds = False )
    _, offer = C.machines[ "jz" ].places( "jz" )[ "jz" ]
    assert offer[ "via" ] == "image" and "builds" not in offer and offer[ "image_tool" ] == {
        "program": "singularity", "module": "singularity", "install": "idrcontmgr cp {image}", "run_from": "$SINGULARITY_ALLOWED_DIR" }, offer
    assert C.machines[ "lmo" ].places( "lmo" )[ "lmo" ][ 1 ][ "builds" ] is False
    assert errand.Env( errand.Python( "3.13" ), via = "image" ).asks.said()[ "via" ] == "image"
    C.reset()

if test( "what is installed as it is edited is found from the project, wherever the environment is written" ):
    with project( above = 'import errand\nerrand.add_env( "e", errand.Python( develop = [ "lib", errand.when( "linux", "proj" ) ] ) )\n' ) as root:
        tool, = D.document( root )[ "envs" ][ "e" ][ "asks" ][ "tools" ]
        assert tool[ "develop" ] == [ "../lib", { "when": [ [ "linux", "." ] ] } ], tool

if test( "a language with tools of its own says where its files are, seen from the project" ):
    julia = errand.Julia( "1.11", project = "sim" ).data()
    assert julia[ "project" ] == "sim" and julia[ "version" ] == "1.11" and julia[ "said" ] == "Julia( '1.11', project = 'sim' )", julia
    with project( above = 'import errand\nerrand.add_env( "e", errand.Julia( ), errand.Rust( project = "proj/core" ) )\n' ) as root:
        tools = D.document( root )[ "envs" ][ "e" ][ "asks" ][ "tools" ]
        assert [ t[ "project" ] for t in tools ] == [ "..", "core" ], tools
    refused( lambda: errand.Archive( ), "`index`, or `url`" )
