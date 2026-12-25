# 4 · A parallel computation

An MPI program whose ranks talk to each other: first on your laptop, then on two nodes of a Slurm
cluster. Neither the code nor the needs change between the two; only `--on` does.

::: info What was run
The local part was run as written, on a Mac with MPICH from conda-forge. The cluster part is written
from errand's source, not recorded from a session.
:::

The files are in
[`examples/06-mpi`](https://github.com/errand-run/errand/tree/main/examples/06-mpi) ( its `errand-conf.py`
still uses the older writing: use the one below ).

## The program

`heat.py` solves the heat equation on [0, 1]. Each rank holds one block of the grid, and one
"ghost" value at each end for its neighbours' edges:

```python
def solve( n, steps, comm = MPI.COMM_WORLD ):
    rank, size = comm.Get_rank(), comm.Get_size()
    lo, hi = block( n, rank, size )
    u = np.zeros( hi - lo + 2 )              # u[ 0 ] and u[ -1 ]: the neighbours' edge values
    u[ 1 : -1 ] = np.sin( np.pi * np.arange( lo + 1, hi + 1 ) / ( n + 1 ) )
    left  = rank - 1 if rank > 0 else MPI.PROC_NULL
    right = rank + 1 if rank < size - 1 else MPI.PROC_NULL
    for _ in range( steps ):
        comm.Sendrecv( u[ 1 : 2 ],   dest = left,  recvbuf = u[ -1 : ], source = right )
        comm.Sendrecv( u[ -2 : -1 ], dest = right, recvbuf = u[ : 1 ],  source = left )
        u[ 1 : -1 ] += NU * ( u[ : -2 ] - 2 * u[ 1 : -1 ] + u[ 2 : ] )
    energy = comm.allreduce( float( np.sum( u[ 1 : -1 ] ** 2 ) ) / ( n + 1 ) )
    return u[ 1 : -1 ], lo, energy
```

Two kinds of communication: point to point between neighbours ( `Sendrecv`, every step ), and
collective ( `allreduce`, at the end ). The start is chosen so that the exact discrete answer is
known: whatever the number of ranks, the error must be at round-off level.

It is a plain MPI program. errand does not wrap it, and `mpiexec -n 4 python heat.py` runs it too.

## The needs and the machine

```python
# errand-conf.py
import errand

errand.project( )

errand.add_env( "mpi", errand.Python( "3.12" ), errand.Packages( "numpy", "mpi4py", "mpich" ) )
```

```python
# ~/.errand/errand-conf.py
from errand import add_machine, add_partition, Ssh, Slurm

add_machine( "hpc", access = Ssh( hostname = "login.hpc" ), store = "/scratch/me/errand", computes = False )
add_partition( "hpc-cpu", access = Slurm( "hpc", nodes = 2, ntasks_per_node = 4, time = "0:30:00" ) )
```

Neither says how many processes to start. That is the work's to say, with `--ranks`, or with
`ranks =` on an entry. The partition says only where the processes go: 2 nodes, 4 tasks on each.

## Here

```bash
errand setup
errand run --ranks 3 -o heat.py 300000 100
```

```text
3 ranks on my-laptop, n = 300000, 100 steps: 0.015 s, energy 0.500000, error 6.7e-15
block 100000..200000 on my-laptop
block 200000..300000 on my-laptop
block 0..100000 on my-laptop
    │ PASS heat.py 300000 100  2.1 s
```

`--ranks 3` starts the script under the `mpiexec` of the environment: the MPI mpi4py was built
against. The three ranks' output arrives in one stream, as the launcher gathers it. The run has its
own directory and its page. `-o` hands that directory to the script
as `$ERRAND_OUT_DIR`, and rank 0 writes `heat.txt` there, beside errand's record of the run.
`-v` prints the command errand starts, `mpiexec -n 3 python …/heat.py 300000 100` inside the
environment.

## Entries on several ranks

`test_heat.py` declares two entries. The body of each is the program of **one** rank:

```python
if test( "the parallel solution is the exact one", ranks = 4 ):
    import numpy as np
    from mpi4py import MPI
    from heat import exact, solve
    comm = MPI.COMM_WORLD
    u, lo, energy = solve( 1000, 200, comm )
    assert np.max( np.abs( u - exact( 1000, 200, lo, lo + len( u ) ) ) ) < 1e-12
    assert comm.allgather( energy ) == [ energy ] * comm.Get_size()

if p := bench( "heat", ranks = 4, n = Param( 1_000_000 ), steps = Param( 500 ) ):
    …
    p.results[ "seconds" ] = seconds          # the results kept are rank 0's
```

```bash
errand run 'test_heat.py::*'
```

```text
errand require: 4 ranks asked, this run has 1: stopped, to be run again with what it asks for
SKIP the parallel solution is the exact one  11 ms  asks for what this run does not have
…
errand: asked for 4 ranks: run again
PASS heat  522 ms · seconds 0.468 · ranks 4 · energy 0.5
PASS the parallel solution is the exact one  4 ms
    │ PASS test_heat.py::*  · again, 4 ranks  617 ms · 2 passed · heat.seconds 0.468 · heat.energy 0.5 · heat.ranks 4
```

`ranks = 4` is what the entry needs, at least. Run without `--ranks`, the file starts on one
process; each entry sees that it has fewer ranks than it asks for, and stops before its body. errand
then runs the entries again, together, on 4 ranks. `--ranks` asks for them up front, and more ranks
than an entry asks for are kept:

```bash
errand run --ranks 4 'test_heat.py::*'                     # no first pass
errand run --ranks 8 'test_heat.py::heat' --n 2000000      # 8 ranks
```

Each rank imports the file and runs the body of each entry in turn. What comes back is one result
per entry, rank 0's: its `PASS` or `FAIL`, its numbers. The other ranks' output is shown as it
comes, without a prefix.

A rank that fails while the others wait in a collective leaves them waiting: nothing aborts the
others. Ctrl-C stops them all, or `errand stop` from another terminal.

→ [Several processes (MPI)](/guide/mpi)

## On two nodes

```bash
errand setup --env mpi --on hpc-cpu                                  # the environment, over there
errand run --env mpi --on hpc-cpu --ranks 8 heat.py 10000000 200
errand run --env mpi --on hpc-cpu --ranks 4 'test_heat.py::*'        # the entries, with no first pass
```

Slurm gives an allocation of 2 nodes, with an errand agent on the first one. errand runs in it once,
and starts the 8 ranks with `srun --overlap` over the whole allocation, with the PMI the MPI of the
environment speaks ( `pmi2` for MPICH, `pmix` for Open MPI ). Where the cluster has no internet, the
environment goes there [in an image](/guide/means#in-an-image), and each rank enters it on its node.

The MPI of conda-forge works over TCP everywhere; on InfiniBand or Slingshot it does not use the fast
network. errand has no way yet to build against a site's MPI in such an environment.

### Jobs that wait in the queue

With `--batch`, the job is submitted and errand gives the shell back. An entry's own `ranks = 4` then
costs a job: the first one, on one rank, stops at once, and the agent of the login node submits another
with 4 ranks, which waits in the queue in its turn. `--ranks` on the command line sizes the first job:

```bash
errand run --env mpi --on hpc-cpu --batch --ranks 4 'test_heat.py::*'
```

## Ctrl-C

Ctrl-C reaches the agent on the node, which stops `srun` and, through it, every rank on every
node: nothing is left running on either node.

Closing the laptop, on the other hand, leaves the run going: `errand attach` follows it again, and
brings back what it wrote.

## Next

[Several processes (MPI)](/guide/mpi) · [Slurm clusters](/guide/slurm) · [How errand gets there](/guide/means)
