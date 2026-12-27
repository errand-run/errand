"""The same work, run in whichever environment you ask for.

Nothing below mentions a machine or an environment. Where it runs is a property of the invocation, not of the code --
which is what lets one command line run it in several places at once.
"""
import time

from errand import bench, experiment, test, has_tag, tag, Param

from solver import solve, residual


# A file that must not even be IMPORTED under the wrong environment says so
# here, at the top, before the import that would fail. Finding entries means
# importing every candidate file, so an import at module level runs whatever
# was selected -- and on a machine where the GPU stack is broken that takes
# down the session, not just this file.
#
#   if not has_tag( "cuda" ):
#       sys.exit( 0 )
#   import cupy


if test( "it converges" ):
    x = solve( n = 200 )
    assert residual( x ) < 1e-8


# --- the benchmark ----------------------------------------------------------
#
#   errand run -x "bench_solver.py::*"                      the default environment, the machine to itself
#   errand run --env gpu --on gpu-box "bench_solver.py::*"  there
#   errand run --grid=, bench_solver.py::solve --fp=32,64   a matrix over a parameter
#   errand run --grid=, --env local,gpu --on gpu-box bench_solver.py::solve --n=10000,100000
#                                                           two axes, four runs
#
# `-x` gives each run the machine to itself. Other errands on this host wait,
# whichever terminal or project they came from.

if p := bench( "solve", n = Param( 10_000, help = "number of unknowns" ),
                        method = Param( "cg", choices = [ "cg", "direct" ] ),
                        fp = Param( "64", choices = [ "32", "64" ] ) ):
    t = time.perf_counter( )
    x = solve( n = p.n, method = p.method, fp = p.fp )
    p.results[ "seconds" ]  = time.perf_counter( ) - t
    p.results[ "residual" ] = residual( x )


# A command can ask for something short of the whole machine:
#
#   errand run --cpus 2 --ram 1G bench_solver.py::warm*

if p := bench( "warm cache probe" ):
    t = time.perf_counter( )
    solve( n = 500 )
    p.results[ "seconds" ] = time.perf_counter( ) - t


# --- something to look at ---------------------------------------------------
#
#   errand run --grid=, --env local,gpu --on gpu-box bench_solver.py::convergence
#
# Two environments, two directories, two pictures to put side by side -- and a
# `latest/` symlink in each, so the tabs stay valid.

if p := experiment( "convergence", n = Param( 10_000 ) ):
    history = solve( n = p.n, record = True )
    svg = "".join( f'<circle cx="{ i * 8 }" cy="{ 200 + 20 * __import__( "math" ).log10( r ) }" r="2"/>'
                   for i, r in enumerate( history ) )
    ( p.out_dir / "convergence.svg" ).write_text(
        f'<svg xmlns="http://www.w3.org/2000/svg" width="800" height="220">{svg}</svg>' )
    print( f"{ len( history ) } iterations, on { tag( 'driver' ) }" )
