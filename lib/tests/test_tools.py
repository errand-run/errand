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
from errand import add_machine, add_partition, Ssh, Slurm, Partition, Gpu, Cpu, Singularity, Module, Cuda, Qemu, Apptainer, Sudo, Apt, Compiler
add_machine( "lmo", access = Ssh(), store = "/data/errand", vars = { "HF_HOME": "/data/hf" }, tools = [
    # ---- written by errand ----
    Apptainer( path = "/usr/bin/apptainer", version = "1.4.1", build = "fakeroot" ),
    Qemu( path = "/usr/bin/qemu-system-x86_64", version = "8.2.2" ),
    Compiler( "g++", path = "/usr/bin/g++", version = "13.3.0", cpp = 23, c = 17 ),
    Sudo(),
    Apt(),
    # ---- end ----
] )
add_machine( "cinaps", access = Ssh( options = [ "-C" ] ), store = "/work/errand", computes = False, vars = { "SCRATCH": "/work" }, tools = [
    # ---- written by errand ----
    Module( "Julia/1.11.6", provides = [ ] ),
    Module( "go/1.25.2" ),
    # ---- end ----
] )
add_partition( "cinaps-gpu", access = Slurm( "cinaps", partition = "gpu", time = "2:00:00" ) )
add_machine( "node*", access = Partition( "cinaps-gpu" ) )
add_machine( "node22", hardware = [
    Gpu( ram = "46G", cuda = "?" ),
    # ---- written by errand ----
    Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ),
    Cpu( 64, "avx2" ),
    # ---- end ----
] )
add_machine( "node14", access = Ssh( jump = "cinaps" ), vars = { "OMP_NUM_THREADS": "8" } )
add_machine( "jz", access = Ssh( hostname = "jean-zay.idris.fr" ), store = "$WORK/errand", computes = False, via = "image", tools = [
    Singularity( module = "singularity", install = "idrcontmgr cp {image}", run_from = "$SINGULARITY_ALLOWED_DIR" ),
    Module( "cuda/12.8.0", provides = [ Cuda( "12.8" ) ] ) ] )
add_partition( "jz-h100", access = Slurm( "jz", partition = "gpu_p6", account = "vst@h100" ), builds = False, modules = [ "arch/h100" ] )
'''

if test( "an environment is a list of modules, each with what is its own, and what changes with the place by a condition" ):
    with project( NEEDS ) as root:
        doc = json.loads( json.dumps( D.document( root ) ) )
        jax = doc[ "envs" ][ "jax" ]
        assert doc[ "not_data" ] == [ ] and jax[ "stack" ] == [ ] and jax[ "tags" ] == { "fp": "32|64" } and doc[ "first_env" ] == "jax", jax
        assert jax[ "asks" ] == { "vars": { "SETS": { "when": [ [ "machine = lmo", "/data/sets" ], [ "linux, not cuda", "{root}/sets" ] ] } }, "tools": [
            { "tool": "Python", "said": "Python( '3.13' )", "python": "3.13", "pip": [ "optax", { "when": [ [ "cuda >= 13", "jax[cuda13]" ] ], "otherwise": "jax" } ] },
            { "tool": "Cpp", "said": "Cpp( 23 )", "packages": [ { "when": [ [ "macos", "clangxx" ] ], "otherwise": "cxx-compiler" }, { "when": [ [ "linux, x86_64", "sysroot_linux-64=2.28" ] ] } ], "programs": { "CC": "cc", "CXX": "c++" }, "vars": { "CXXFLAGS": "-std=c++23" }, "norm": 23 },
            { "tool": "Cuda", "said": "Cuda( '>=13.3, <13.4', optional = True )", "version": ">=13.3, <13.4", "optional": True, "needs": "cuda >= 13", "gpu": True,
              "packages": [ "cuda-nvcc{version}" ], "programs": { "CUDACXX": "nvcc" }, "modules": [ "cuda" ] },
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

if test( "a machine is written once; one reached through another takes what it says, and is a place with the layers that lead there" ):
    with project( MACHINES ) as root:
        doc = json.loads( json.dumps( D.document( root ) ) )
        assert doc[ "not_data" ] == [ ] and list( doc[ "machines" ] ) == [ "lmo", "cinaps", "cinaps-gpu", "node*", "node22", "node14", "jz", "jz-h100" ]
        lmo = doc[ "offers" ][ "lmo" ]
        assert lmo[ "machine" ] == "lmo" and lmo[ "has" ] == { } and lmo[ "vars" ] == { "HF_HOME": "/data/hf" } and lmo[ "through" ] == [ ], lmo
        assert doc[ "offers" ][ "cinaps" ][ "nodes" ] == [ "cinaps-gpu", "node22", "node14" ], "a name with `*`: its partition, which Slurm chooses in"
        assert doc[ "offers" ][ "cinaps" ][ "computes" ] is False and doc[ "offers" ][ "jz" ][ "nodes" ] == [ "jz-h100" ]
        ssh, slurm = doc[ "machines" ][ "node22" ]
        assert ssh[ "host" ] == "cinaps" and ssh[ "options" ] == [ "-C" ] and ssh[ "store" ] == "/work/errand", ssh
        assert slurm == { "type": "Slurm", "partition": "gpu", "time": "2:00:00", "nodelist": "node22" }, slurm
        assert "nodelist" not in doc[ "machines" ][ "node*" ][ 1 ] and doc[ "offers" ][ "node*" ][ "kind" ] == "pattern"
        n22 = doc[ "offers" ][ "node22" ]
        assert n22[ "through" ] == [ "cinaps-gpu", "cinaps" ] and n22[ "vars" ] == { "SCRATCH": "/work" } and n22[ "asks" ] is True, n22
        assert n22[ "has" ] == { "gpu": { "ram": "46G" } }, "what is said wins, and a \"?\" is not said"
        assert n22[ "seen" ] == { "gpu": { "count": 2, "arch": "sm86", "ram": "48G", "cuda": "13.2" }, "cpu": { "count": 64, "flags": [ "avx2" ] } }, n22
        ( n14, ), n14o = doc[ "machines" ][ "node14" ], doc[ "offers" ][ "node14" ]
        assert n14[ "host" ] == "node14" and n14[ "options" ] == [ "-J", "cinaps" ], n14
        assert n14[ "store" ] == "/work/errand" and n14o[ "vars" ] == { "SCRATCH": "/work", "OMP_NUM_THREADS": "8" } and n14o[ "through" ] == [ "cinaps" ]
        assert doc[ "machines" ][ "jz" ][ 0 ][ "host" ] == "jean-zay.idris.fr"
        h100 = doc[ "offers" ][ "jz-h100" ]
        assert h100[ "kind" ] == "partition" and h100[ "via" ] == "image" and h100[ "builds" ] is False and h100[ "image_tool" ] == {
            "program": "singularity", "module": "singularity", "install": "idrcontmgr cp {image}", "run_from": "$SINGULARITY_ALLOWED_DIR" }, h100
        assert doc[ "machines" ][ "jz-h100" ][ 1 ] == { "type": "Slurm", "partition": "gpu_p6", "account": "vst@h100" }
        assert h100[ "modules" ] == [ { "name": "cuda/12.8.0", "provides": [ { "tool": "Cuda", "version": "12.8" } ] } ], "a node takes the modules of its front"
        assert "modules" not in n22, "what errand saw on a front may not be on its nodes: a module of /usr/local"
        assert h100[ "modules_first" ] == [ "arch/h100" ] and "modules_first" not in n22, "loaded before any other module on the partition's nodes"
        assert doc[ "offers" ][ "cinaps" ][ "modules" ] == [ { "name": "Julia/1.11.6", "provides": [ ], "seen": True }, { "name": "go/1.25.2", "seen": True } ]
        assert doc[ "offers" ][ "cinaps" ][ "seen_tools" ] == [ { "kind": "Module", "name": "Julia/1.11.6", "provides": [ ] }, { "kind": "Module", "name": "go/1.25.2" } ]
        assert "builds" not in doc[ "offers" ][ "jz" ]
        assert lmo[ "seen_tools" ] == [ { "kind": "Apptainer", "path": "/usr/bin/apptainer", "version": "1.4.1", "build": "fakeroot" },
                                        { "kind": "Qemu", "path": "/usr/bin/qemu-system-x86_64", "version": "8.2.2" },
                                        { "kind": "Compiler", "name": "g++", "path": "/usr/bin/g++", "version": "13.3.0", "cpp": 23, "c": 17 }, { "kind": "Sudo" },
                                        { "kind": "Apt" } ], lmo[ "seen_tools" ]
        assert lmo[ "image_tool" ] == { "program": "apptainer", "path": "/usr/bin/apptainer", "version": "1.4.1", "build": "fakeroot" }
        assert lmo[ "qemu" ] is True and "qemu" not in doc[ "offers" ][ "jz" ], "it boots the Windows errand installs"

if test( "a machine is refused where it is written: what it is reached by, what is asked in place of what is had, a chain that leads nowhere" ):
    refused( lambda: errand.add_machine( "h", access = "h" ), "errand.Ssh", kind = TypeError )
    refused( lambda: errand.add_machine( "h", hardware = [ errand.Gpu( arch = ">=sm75" ) ] ), "not what is asked of it" )
    refused( lambda: errand.add_machine( "h", hardware = [ "2 gpus" ] ), "hardware", kind = TypeError )
    refused( lambda: errand.add_machine( "h", hardware = errand.Cpu( 4 ) ), "a list", kind = TypeError )
    refused( lambda: errand.add_machine( "h", tools = [ errand.Singularity( image = "x.sif" ) ] ), "which image is errand's" )
    refused( lambda: errand.add_machine( "h", tools = [ errand.Singularity( install = "idrcontmgr cp {image}" ) ] ), "the two together" )
    refused( lambda: errand.add_machine( "h", via = "a sif" ), "the name of an image" )
    refused( lambda: errand.add_machine( "h", tools = [ errand.Apptainer( build = "root" ) ] ), "'fakeroot' or 'sudo' or 'none'" )
    refused( lambda: errand.add_machine( "h", tools = [ "apt" ] ), "errand.Apt()", kind = TypeError )
    refused( lambda: errand.Module( "cuda/12.8.0", provides = errand.Cuda( "12.8" ) ), "a list of modules", kind = TypeError )
    refused( lambda: errand.Cpp( 23, compiler = "icc" ), "'gcc' or 'clang'" )
    refused( lambda: errand.Compiler( "g++", cpp = "23" ), "a norm is a number", kind = TypeError )
    assert errand.Cpp( 23, compiler = "gcc >= 14" ).data()[ "packages" ][ 0 ] == "gxx>=14" and errand.C( 17, compiler = "clang 19" ).data()[ "packages" ][ 0 ] == "clang=19"
    assert errand.Module( "gcc/14.2.0", provides = [ errand.Compiler( "g++", version = "14.2.0", cpp = 26 ) ] ).tool() == [
        { "name": "gcc/14.2.0", "provides": [ { "tool": "Compiler", "name": "g++", "version": "14.2.0", "cpp": 26 } ] } ]
    assert errand.Module( "pytorch-gpu/py3/2.13.0", provides = [ errand.Python( "3.12.13", packages = { "torch": "2.13.0", "numpy": "2.4.4" } ) ] ).tool() == [
        { "name": "pytorch-gpu/py3/2.13.0", "provides": [ { "tool": "Python", "version": "3.12.13", "packages": { "torch": "2.13.0", "numpy": "2.4.4" } } ] } ]
    refused( lambda: errand.Python( "3.12", packages = [ "torch" ] ), "by their versions", kind = TypeError )
    refused( lambda: errand.Python( "3.12", packages = { "torch": "2.13.0" } ).data(), "an environment asks for packages by `pip", kind = TypeError )
    refused( lambda: errand.add_partition( "p", access = errand.Slurm() ), "the scheduler of a machine", kind = TypeError )
    refused( lambda: errand.add_partition( "p*", access = errand.Slurm( "x" ) ), "a name of letters" )
    refused( lambda: errand.add_partition( "p", access = errand.Slurm( "x" ), modules = "arch/h100" ), "a list", kind = TypeError )
    refused( lambda: errand.add_partition( "p", access = errand.Slurm( "x" ), modules = [ errand.Module( "arch/h100" ) ] ), "the names of modules loaded before any other", kind = TypeError )
    refused( lambda: errand.add_machine( "h", modules = [ "arch/h100" ] ), "modules", kind = TypeError )
    refused( lambda: errand.Env( [ errand.Vars( { } ) ], via = "image" ), "a list of layers says its own" )
    refused( lambda: errand.Env( errand.Python( "3.13" ), system = "linux" ), "'windows'" )
    refused( lambda: errand.Env( [ errand.Vars( { } ) ], system = "windows" ), "errand.Windows" )
    from errand.places import places
    errand.add_machine( "n*", access = errand.Partition( "nowhere" ) )
    refused( lambda: places( C.machines ), "no add_partition( 'nowhere'" )
    C.reset()
    errand.add_machine( "n*", access = errand.Ssh() )
    refused( lambda: places( C.machines ), "errand.Partition" )
    C.reset()
    errand.add_machine( "f", access = errand.Ssh() )
    errand.add_partition( "f-h100", access = errand.Slurm( "f" ), modules = [ "arch/h100" ] )
    errand.add_machine( "fn*", access = errand.Partition( "f-h100" ) )
    assert places( C.machines )[ "fn*" ][ 1 ][ "modules_first" ] == [ "arch/h100" ], "a node takes what its partition loads first"
    C.reset()

if test( "how an environment goes there is written for errand's program" ):
    assert errand.Env( errand.Python( "3.13" ), via = "image" ).asks.said()[ "via" ] == "image"
    assert errand.Env( errand.Python( "3.13" ), system = "windows" ).asks.said()[ "system" ] == "windows"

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
