# 2 · Numbers over two machines

The goal: **numbers taken here and on another machine, in a form you can still compare a month from
now.** Timings are the obvious case; an error or a residual works the same way.

This one is not an example directory: do it in a project of your own. You need an ssh host you can
reach without a password. That is all.

## The work

```python
# bench/solvers.py
import time
from errand import bench, Param
from mypkg import solve, residual

if p := bench( "cost", n      = Param( 100_000, help = "number of unknowns" ),
                       method = Param( "newton", choices = [ "newton", "lbfgs" ] ) ):
    t = time.perf_counter( )
    x = solve( n = p.n, method = p.method )
    p.results[ "seconds" ]  = time.perf_counter( ) - t
    p.results[ "residual" ] = residual( x )
```

This uses errand's own entries. What `p.results` holds is kept with the run, and gathered with the
other runs' numbers. `bench` says what the entry is for; `track`, `test` and `experiment` declare
the same way. That these are timings is said on the command line, with `-x`: the run then has the
machine to itself. → [Writing entries](/guide/declaring-work)

`mypkg` is the project's own code, under `src/`. `errand-conf.py`, versioned with it, says so:

```python
# errand-conf.py
import errand

errand.project( src = [ "src" ] )          # prepended to every child's PYTHONPATH
```

## The needs, and the machine

```python
# errand-conf.py, continued
errand.add_env( "bench", errand.Python( "3.13", pip = [ "numpy" ], develop = [ "." ] ) )
```

```python
# ~/.errand/errand-conf.py: yours, for every project. errand reads it before the project's.
from errand import add_machine, Ssh

add_machine( "bigbox", access = Ssh( hostname = "bigbox.lab.example" ), store = "/home/me/scratch/errand" )
```

The project says what it needs; your file says where the machine is, which is not committed. Over
there, the environment is `bigbox-bench`: the same needs, on that machine. → [Your machines](/guide/machines)

## Get the places ready

```bash
errand envs                                      # the environments, the machines, and their state
errand setup --env bench --on bigbox --dry-run   # what getting it ready there would do
errand setup --env bench --on bigbox             # do it, and nothing else
errand list bench/solvers.py::cost               # what errand sees in the file, here
```

The first time a command reaches a machine, errand puts its own program there, in its store. Nothing
is installed by hand. With `errand.project( lock = True )`, what was resolved is written in
`errand-envs.lock`: commit it, and both machines install the same versions.

Then run something over there:

```bash
errand run --env bench --on bigbox python -c "import sys; print( sys.version )"
```

Everything after errand's options is a command to run in the environment. The project is pushed,
the environment prepared if needed, the command run over there and its output shown here. Add `-v`
to see the commands errand starts.

## Take the number, in both places

```bash
errand run -x --env bench bench/solvers.py::cost --n=100000                 # here
errand run -x --env bench --on bigbox bench/solvers.py::cost --n=100000     # there
```

`-x` gives each run its machine to itself: another errand there, from any terminal or project, waits
for it to end. The first line of a run says where it goes and what pushing the project there took. The
run's own directory is here: once the run ends over there, it is brought back. `errand web` shows the
same runs in a browser.

Every run is recorded in errand's store:

```bash
cat $( errand runs path bench/solvers.py/cost/summary.json )
```

One row per run, and each number across them. It is recomputed from the `result.json` files beside it on
every run, so it is always right. → [Results and records](/guide/output)

## Make it a sweep, and let go of it

```bash
errand run --grid=, --batch -x --env bench --on bigbox bench/solvers.py::cost --n=100000,200000 --method=newton,lbfgs
```

Four runs, and your shell back: each prints its id. Over there, errand's agent holds them, and they
wait their turn, since each has the machine to itself. → [Let it run](/guide/detached)

```bash
errand watch
```

A line each time a run starts, waits, or ends, until Ctrl-C. `errand watch` keeps nothing of its own:
stop it, restart it, run two.

Close the terminal and come back tomorrow: `errand status` says what still runs, on every machine work
was sent to, and what ended since. `errand attach ID` shows a run's output from the start, and brings
its directory back from over there. → [What is running](/guide/status)

## A month later

The same commands, new rows. The old runs are still there: only a run's own directory is cleared,
everything above it accumulates. Each run records its `date`, its `place`, its `host` and the `commit`
it was taken at, with `dirty: true` if the tree was not clean.

::: warning What errand will not decide for you
A grid that spans your laptop and a cluster partition produces numbers that are not comparable, and
errand will not stop you. It runs what you ask where you ask, and records where each number came
from. Deciding what may be compared is yours.
:::

## What you have now

- A number declared next to the code that produces it, and nowhere else.
- One list of needs, built on each machine that runs it.
- A path per run that you could have written down in advance, which is why the remote ones could be
  brought back.
- With `-x`, a queue that keeps a second terminal from spoiling the measurement.

## Next

- [3 · A cluster and a virtual machine](./cluster-and-vm): the same over Slurm,
  plus a build in a virtual machine.
- [Sharing the machine](/guide/machine): what `-x`, `--cpus` and `--gpus` do.
- [Adopting a suite](/guide/runners/adopting): the same treatment for a pytest, Catch2 or cargo suite.
