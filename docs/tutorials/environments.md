# 1 · Needs and machines

A project says what it needs; your file says what machines you have; one benchmark names neither.
Do it in a directory of your own: it takes two small files, and runs here with no machine declared.

## The work

```python
# src/solver.py -- a stand-in for your real work; it knows nothing about errand
def solve( n, tol = 1e-12 ):
    """Pretend to solve something of size `n`; the residuals of the iterations."""
    r, history = 1.0, [ ]
    while r > tol:
        r *= 0.7
        sum( i * i for i in range( n // 10 ) )   # something for the clock to measure
        history.append( r )
    return history
```

```python
# bench_solver.py
import sys
import time

from errand import bench, tag, Param

from solver import solve

if p := bench( "solve", n = Param( 10_000, help = "number of unknowns" ) ):
    t = time.perf_counter( )
    history = solve( p.n )
    p.results[ "seconds" ]    = time.perf_counter( ) - t
    p.results[ "iterations" ] = len( history )
    p.results[ "python" ]     = sys.version.split( )[ 0 ]
```

`bench` and `Param` are errand's own entries, which are optional: a plain script or a pytest suite
works the same way. → [Writing entries](/guide/declaring-work)

## The needs

```python
# errand-conf.py
import errand

errand.project( src = [ "src" ] )          # prepended to every child's PYTHONPATH

errand.add_env( "py313", errand.Python( "3.13", pip = [ "numpy" ] ), line = "new" )
errand.add_env( "py312", errand.Python( "3.12", pip = [ "numpy" ] ), line = "old" )
```

Two environments, each a list of needs. Nothing says how to install a Python, nor where to run.
`line` is a [tag](/guide/tags), a word of yours to choose them by. → [What a project needs](/guide/environments)

```bash
errand envs
```

```text
  py312            not built    uv:py312  line=old
  py313            not built    uv:py313  line=new  <- default
```

One line per environment: its name, its state, how errand gets there on this machine ( here a venv
made by uv, which errand fetches if need be ), its tags. The first one declared is the default.

You do not have to act on `not built`: the next run that needs the environment builds it first.
`errand setup` builds it now; `errand setup py313,py312` builds both; `errand setup --dry-run` says what
it would do.

## Run

```bash
errand run 'bench_solver.py::*'
```

```text
    │ PASS bench_solver.py::*  79 ms · iterations 78 · python 3.13.18 · seconds 0.001837
```

`bench_solver.py::*` is every entry of that file, in one run. Without the `::`, `bench_solver.py`
would run as a plain script, which is what a `train.py` wants.

```bash
errand run --env py312 python -c "import numpy; print( numpy.__version__ )"   # any command, there
errand run --line old 'bench_solver.py::*'                                    # by tag
errand run -t 'line=new' 'bench_solver.py::*'                                 # by expression
```

## Several at once

```bash
errand run --grid=, --env py313,py312 'bench_solver.py::*' --n=10000,100000
```

```text
  4 runs: env = py313 | py312
    │ PASS bench_solver.py::* --n=10000  · py313  31 ms · python 3.13.18 · seconds 0.001747 · iterations 78
    │ PASS bench_solver.py::* --n=100000  · py313  48 ms · seconds 0.01897 · iterations 78 · python 3.13.18
    │ PASS bench_solver.py::* --n=10000  · py312  26 ms · python 3.12.13 · seconds 0.001651 · iterations 78
    │ PASS bench_solver.py::* --n=100000  · py312  41 ms · iterations 78 · python 3.12.13 · seconds 0.01721
```

`--grid=,` says that a comma separates values. Without it, a value is one value.
→ [Grids](/guide/matrices). Each run gets a directory of its own, in errand's store, never among your
sources; `errand runs path bench_solver.py` says where, and `summary.json` there holds one row per run.
`errand web` shows them all. → [Results and records](/guide/output)

## A machine

Say once, in your own file, what you have:

```python
# ~/.errand/errand-conf.py
from errand import add_machine, Ssh

add_machine( "gpu-box", access = Ssh() )       # `ssh gpu-box` works: nothing else to say
```

```bash
errand run --on gpu-box 'bench_solver.py::*'            # the default environment, there
errand run --grid=, --on gpu-box --env py313,py312 'bench_solver.py::*'
```

The project does not change. errand pushes it, sends its own program, builds the environment over
there, runs, and brings the run back. → [Your machines](/guide/machines)

## Letting it run

```bash
errand run --grid=, --batch --env py313,py312 'bench_solver.py::*'
```

```text
  2 runs: env = py313 | py312
2980661c6ecd77be  bench_solver.py::*  · py313
  launched: errand attach 2980661c6ecd77be to follow it, errand status to see how it goes
66956a259f5bbdef  bench_solver.py::*  · py312
  launched: errand attach 66956a259f5bbdef to follow it, errand status to see how it goes
```

`--batch` is a mode, not an environment: errand's agent holds the run, and the terminal is free.
→ [Let it run](/guide/detached)

## Next

[2 · Numbers over two machines](./two-machines) puts this to work on a real server.
[3 · A cluster and a virtual machine](./cluster-and-vm) goes further: an allocation kept warm, a build
in a virtual machine, and `errand status`.
