# Slurm clusters

A partition is declared as a machine is, and reached through the cluster's front:

```python
# ~/.errand/errand-conf.py
from errand import add_machine, add_partition, Ssh, Slurm

add_machine( "hpc", access = Ssh( hostname = "login.hpc" ), store = "$WORK/errand", computes = False )   # NOT /tmp
add_partition( "hpc-gpu", access = Slurm( "hpc", partition = "gpu", account = "me@gpu", time = "2:00:00" ) )
```

```bash
errand run --env train --on hpc-gpu train.py
```

Every run goes to an **allocation**, asked with `sbatch`, whose step is errand's agent on its first
node; it is shared by the commands that fit in it ( below ). What runs in the allocation is owned by
its agent, stopped by it, and listed by `errand status`. Whether the command waits for the run or not
( [`--batch`](./detached) ), the path is the same. Only `errand shell` is different: it is Slurm's own
`srun --pty`. → [ADR 0009](https://github.com/errand-run/errand/blob/main/docs/adr/0009-arrivals.md)

**Every field is optional, `partition` included.** What is not stated is not passed, and Slurm then
applies its own default — often the right answer: the cluster already knows which partition is the
default.

::: danger errand's store must be on a shared filesystem
A job runs on a compute node, and `/tmp` there is not the `/tmp` you pushed to. The runs' places are in
errand's store ( `~/.cache/errand`, or the machine's `store` ), with errand's own program: on a disk
the node does not see, its agent does not find the project, and the run fails with nothing that points
at the cause. errand does not check it before submitting.
:::

## What the work asks for

errand does not queue on top of a batch system: what the work asks for is **handed over**.

| from the work | flag |
|---|---|
| `--cpus`, `errand.require( cpus = 4 )` | `--cpus-per-task` |
| `--gpus` | `--gpus` |
| `--ram` | `--mem` |
| `-x` | `--exclusive` |

**What the partition states explicitly wins**: whoever wrote `Slurm( …, cpus = 16 )` knew something
about that partition a run cannot.

## The other fields

`nodelist` pins the allocation to named nodes: a string as Slurm reads it ( `"node15"`,
`"node[1-4]"` ) or a list of names.

`time` is the partition's; `--time` on the command line wins over it, for one command that needs
longer. `qos` is a name, or, for a cluster whose qos depends on how long the job is, a table: up to
which time, which name, the last line for anything longer.

```python
Slurm( "hpc", time = "00:20:00", qos = [ ( "2:00:00", "qos_dev" ), ( None, "qos_long" ) ] )
```

A function of the time asked is not data: errand cannot read it, and passes no `--qos` at all, without
a word. Write the table.

`extra` is appended verbatim, for whatever your site needs that nothing above covers — except the
number of tasks ( `--ntasks`, `-n`, `--ntasks-per-node` ), which is refused: errand itself would be
started that many times.

## Modules of the partition

Some clusters show part of their modules only once another is loaded: on Jean Zay, `cuda/13.x` after
`arch/h100`. A partition says those, loaded before any other module on its nodes:

```python
add_partition( "jz-h100", access = Slurm( "jz", partition = "gpu_p6", account = "vst@h100" ), modules = [ "arch/h100" ] )
```

## Several processes

How many processes is the work's to say ( `--ranks 8` ), never the machine's: `--ntasks` is not a
field. What the partition says is where they go: `nodes` ( `--nodes`, also on the command line ),
`ntasks_per_node`, and `mpi` ( `srun --mpi=`: by default the one the MPI of the environment speaks,
`pmix` for Open MPI, `pmi2` for MPICH ). With ranks, what the work asks for is per rank. errand runs
once in the allocation, as one task on its first node, and starts the ranks with an `srun --overlap`
of its own over the whole allocation. → [Several processes (MPI)](./mpi)

## A connection that drops

A run in an allocation does not depend on the connection that started it. The agent of the login node
hands it over through a file of the allocation's directory, on the disk the nodes share, and follows
it there, asking Slurm how the job is. So a chain of ssh hops cut after two hours loses the view,
never the job: `errand attach` follows it again, and brings back what it wrote. Ctrl-C stops the run; a
job killed by Slurm ( its time ran out, it was cancelled ) fails, with Slurm's word for why.

## Held warm: `keep_alive`

```python
add_partition( "hpc-gpu", access = Slurm( "hpc", partition = "gpu", time = "4:00:00", keep_alive = "30m" ) )
```

The first command submits a job that holds the allocation, and the commands that follow within
`keep_alive` run in it at once: no queue, no new job.

Without `keep_alive`, the allocation is held for **one minute**: long enough for the run to find the
allocation its preparation had, and for the next command typed right after. `keep_alive = 0` asks for
an allocation per command, given back seconds after it ends.

A command runs in a warm allocation only if it fits: its ranks within the allocation's tasks, its
cores, cards and memory within those declared, `exclusive` only if the allocation is, its `--time`
within what the job has left. Otherwise it gets an allocation of its own, sized for it and shared in
turn, and the warm one is given back first if nothing runs in it.

**What runs in an allocation takes all of it, unless it says what it needs.** errand's queue, on the
node, carves the allocation: a run that declares nothing claims the whole of it, so two such commands
run one after the other; one that declares `--cpus 4` or `--gpus 1` claims that much, and another runs
beside it. A command that waits for room says so in `errand status`.

**On a node declared with what it has** ( `add_machine( …, hardware = [ Cpu( 56 ), Gpu( 2 ) ] )`, which errand writes by itself ), a
command that would have to wait in the allocation that is there gets another beside it, as long as the node has room for both: two
commands of 4 cores and a card run at once on a node of two cards, each on its own. Past that, or on a partition whose nodes Slurm
chooses, it waits its turn in the one that is there.

**A job is shown where it runs.** `errand status`, `errand tui` and `errand web` list a job under its
node when that node is itself a machine work was sent to; otherwise under the login node that handed
it, `running on node14`.

**An allocation can be sized apart from its commands**, to land in a priority queue and run several
computations in it:

```python
Slurm( "hpc", gpus = 1, qos = [ ( "2:00:00", "qos_gpu-dev" ), ( None, "qos_gpu-t3" ) ],
       allocation = { "time": "2:00:00" } )
```

Its keys are the partition's own ( `time`, `gpus`, `cpus`, `nodes`… ); the qos is computed from its
time.

**Nobody waiting, it goes.** A run stopped while its allocation is still queued gives the allocation
back at once. Once nothing has used it for `keep_alive`, the agent goes, the job ends, and the
allocation is released; at the latest, its `time` releases it. On a cluster other people share, a short
`keep_alive` is the polite one.

## Inside someone else's allocation, errand does not queue

Inside a Slurm, PBS, OAR, LSF, SGE or Flux allocation that errand did not ask for ( a job you submitted
yourself ), `errand` does not take a claim in [the queue](./machine): the scheduler has already decided
what this process may have. Slurm is the only batch system errand drives; the others are recognized,
not driven.
