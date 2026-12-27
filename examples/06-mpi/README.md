# 06 — a parallel computation: MPI and Slurm

An MPI program that exchanges data between its ranks, run here and on two nodes of a cluster.

```
heat.py               the heat equation on [0, 1], split over the ranks: halo swaps, an allreduce
test_heat.py          two entries whose bodies are the program of one rank: a test, a benchmark
errand-conf.py        what it needs ( Python, MPICH, mpi4py ) and a cluster it may run on
```

`heat.py` knows nothing about errand: `mpiexec -n 4 python heat.py` runs it too.

## Here

```bash
cd examples/06-mpi
errand setup                            # the environment, once
errand run --ranks 4 heat.py            # mpiexec -n 4, from that environment
errand run 'test_heat.py::*'            # each entry on the 4 ranks it asks for
errand run --ranks 2 'test_heat.py::heat' --n 2000000
```

## On a cluster

Change the host, the store and, if needed, the partition in `errand-conf.py`, then:

```bash
errand setup --on hpc-cpu               # the environment, over there
errand run --on hpc-cpu --ranks 8 heat.py 100000000 200
errand run --on hpc-cpu 'test_heat.py::*'
```

errand runs once, on the first node of a 2-node allocation, and starts the ranks with the allocation's own `srun`,
over both nodes. Every `block … on <node>` line says where a rank ran. Where the cluster has no internet, the
environment goes there in an image. MPICH from conda-forge does not use a cluster's fast network.

The walkthrough: [Tutorial 4 · A parallel computation](https://errand-run.github.io/errand/tutorials/parallel).
