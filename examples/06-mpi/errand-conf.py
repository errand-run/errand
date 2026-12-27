"""What this example needs, and where it may run besides here: the two nodes of a Slurm cluster.

Committed because it IS the example; in a project of yours, the machines go in `~/.errand/errand-conf.py`, and the host,
the store and the partition are yours to adapt.
"""
import errand

errand.project( )

# MPICH and mpi4py, from conda-forge. `--ranks N` starts the ranks with the `mpiexec` of this environment.
errand.add_env( "mpi", errand.Python( "3.12" ), errand.Packages( "numpy", "mpi4py", "mpich" ) )

# The front of the cluster, and 2 nodes of it with 4 tasks on each: `--on hpc-cpu`. errand runs once, on the first node,
# and starts the ranks with `srun` over both. How many of them is the work's to say ( `--ranks`, `ranks =` ).
errand.add_machine( "hpc", access = errand.Ssh( hostname = "login.hpc" ), store = "/scratch/me/errand", computes = False )
errand.add_partition( "hpc-cpu", access = errand.Slurm( "hpc", nodes = 2, ntasks_per_node = 4, time = "0:30:00" ) )
