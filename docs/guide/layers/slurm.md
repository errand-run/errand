# Slurm

```python
Slurm( partition = None, nodes = None, cpus = None, gpus = None,
       time = None, account = None, nodelist = None, qos = None,
       ntasks_per_node = None, mpi = None, extra = [ ], keep_alive = None, allocation = None )
```

Every run goes to an **allocation**, asked with `sbatch`, whose step is errand's agent on its first
node; it is shared by the commands that fit in it (below). Whether the command waits for the run or
not ( [`--batch`](../detached) ), the path is the same: `--batch` only gives the shell back once the
run is handed over. What runs in the allocation is owned by its agent, stopped by it, and listed by
`errand status`. Only `errand shell` is different: it is Slurm's own `srun --pty`, which lasts as long
as the shell.
→ [ADR 0009](https://github.com/errand-run/errand/blob/main/docs/adr/0009-arrivals.md)

Not an interpreter-selecting layer: it puts the command inside an allocation and leaves it otherwise
alone, so it stacks in front of a container or an environment exactly as `Ssh` does in front of it.

**Everything is optional, `partition` included.** What is not stated is not passed, and Slurm then
applies its own default — which is the right answer far more often than a partition name copied out
of somebody else's script: the cluster already knows which one is the default, and it is the one
that stays correct when the cluster is rearranged.

```python
# errand-envs.py
import errand

errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "login.hpc", store = "$WORK/errand" ),   # NOT /tmp
                                         errand.Slurm( time = "2:00:00" ) ] )                        # the default partition
```

::: danger errand's store must be on a shared filesystem
A batch job runs on a compute node, and `/tmp` there is not the `/tmp` you pushed to. The runs' places
are in errand's store ( `~/.cache/errand`, or the `store` of the `Ssh` ), with errand's own program: on
a disk the node does not see, its agent does not find the project, nor the run's directory, and what it
says of that stays on the node: the run fails with nothing that points at the cause. errand does not
check it before submitting.
:::

## What the work asks for

errand does not queue on top of a batch system: what the work asks for is **handed over** instead.

| declared | from the work | flag |
|---|---|---|
| `cpus` | `cpus = 4` | `--cpus-per-task` |
| `gpus` | `gpus = 1` | `--gpus` |
| — | `ram = "8G"` | `--mem` |
| — | `exclusive = True` | `--exclusive` |

**What the environment states explicitly wins**: whoever wrote `Slurm( cpus = 16 )` knew something
about that partition an entry cannot. `--cpus`, `--gpus`, `--ram`, `-x` and `--ranks` on the
command line count as what the work asks for. A run that does not fit the allocation already there
gets one of its own ( [below](#held-warm-keep-alive) ).

## The other fields

`nodelist` pins the allocation to named nodes ( `--nodelist` ): a string as Slurm reads it
( `"node15"`, `"node[1-4]"` ) or a list of names.

`time` is the environment's; `--time` on the command line wins over it, for one command that
needs longer. `qos` is a name, or, for a cluster whose qos depends on how long the job is, a table: up to
which time, which name, the last line for anything longer.

```python
Slurm( time = "00:20:00", qos = [ ( "2:00:00", "qos_dev" ), ( None, "qos_long" ) ] )
```

A function of the time asked ( `qos = lambda s: …` ) is not data: errand cannot read it, and passes
no `--qos` at all, without a word. `errand envs --json` lists it under `not_data`. Write the table.

`extra` is appended verbatim, for whatever your site needs that nothing above covers — except
the number of tasks ( `--ntasks`, `-n`, `--ntasks-per-node` ), which is refused: errand itself
would be started that many times.

## Several ranks

How many processes is the work's to say ( `--ranks 8`, or `ranks = 8` on an entry ), never the
environment's: `--ntasks` is not a field, it is the number of ranks. What the environment says is
where they go:

| declared | flag | |
|---|---|---|
| `nodes` | `--nodes` | how many nodes |
| `ntasks_per_node` | `--ntasks-per-node` | how the ranks spread over them |
| `mpi` | `srun --mpi=` | the PMI the ranks are started with; by default the one the MPI of the environment speaks: `pmix` for Open MPI, `pmi2` for MPICH |

With ranks, what the work asks for is per rank: `cpus` → `--cpus-per-task`, `gpus` →
`--gpus-per-task`, `ram` → `--mem-per-cpu`, with `--ntasks` the number of ranks — and the
environment's own `cpus` and `gpus` are per rank too.

errand runs once in that allocation, as one task on its first node ( through the allocation's
agent ), and starts the ranks with an `srun --overlap` of its own, over the whole allocation, without
the variables of the step it runs in. The preparation stays one task.

```python
errand.envs[ "two-nodes" ] = errand.Env( [ errand.Ssh( host = "login.hpc" ),
                                           errand.Slurm( nodes = 2, ntasks_per_node = 4, time = "1:00:00" ),
                                           errand.Micromamba( "dist", packages = [ "mpi4py", "mpich" ] ) ] )
```

## A connection that drops

A run in an allocation does not depend on the connection that started it. The agent of the login
node hands it over through a file of the allocation's directory, on the disk the nodes share, and
follows it there, asking Slurm how the job is. So a chain of ssh hops cut after two hours loses the
view, never the job: `errand attach` follows it again, and brings back what it wrote. Ctrl-C stops
the run; a job killed by Slurm ( its time ran out, it was cancelled ) fails, with Slurm's word for why.

`watch = …`, which used to stand for this, is still accepted and no longer read.

## Held warm: `keep_alive`

```python
errand.Slurm( nodelist = [ "node15", "node17" ], nodes = 2, ntasks_per_node = 4,
              time = "4:00:00", keep_alive = "30m" )
```

The first command submits a job that holds the allocation, and the commands that follow within
`keep_alive` run in it at once: no queue, no new job. A run that took the queue's minutes takes a
second.

Without `keep_alive`, the allocation is held for **one minute**: long enough for the run to find the
allocation its preparation had, and for the next command typed right after. One `errand run` is then
one job, not one for the preparation and one for the run. `keep_alive = 0` asks for an allocation per
command, given back seconds after it ends.

The allocation is named after the machine and the declaration ( the layers up to `Slurm` ), not
after the environment. Two environments that go through the same `Ssh` and the same `Slurm` and then
differ ( a venv, a container ) share it.

The job's batch step is an agent, on the first node. The layers after `Slurm` are entered there, and
built there too; a container gets an agent of its own inside it. A venv or an environment in a node's local
`/tmp` is built on that node. An entry's ranks are started from that first node with the allocation's
own `srun`. With a container after `Slurm`, that `srun` runs outside the container, and each rank
enters it on its node ( see [Several processes, in a container](../mpi#in-a-container) ). The
allocation is sized from what is declared, since it outlives the command that started
it: ranks fit when `nodes × ntasks_per_node` is enough for them.

A command runs in it only if it fits: its ranks within the allocation's tasks, its cores, cards and
memory within those declared, `exclusive` only if the allocation is, its `--time` within what the
job has left. Otherwise it gets an allocation of its own, sized for it and shared in turn, and the
warm allocation is given back first if nothing runs in it, since it may hold the very nodes.

**What runs in an allocation takes all of it, unless it says what it needs.** errand's queue, on
the node, carves the allocation: an entry that declares nothing claims the whole of it, so two such
commands run one after the other; an entry that declares `cpus = 4` or `gpus = 1` claims that
much, and another runs beside it. A command that waits for room says so in `errand status`.

**A job is shown where it runs.** `errand status`, `errand tui` and `errand web` list a job and its
allocation under its node when that node is itself a machine work was sent to ( `node14` reached
by `ssh -J cinaps` ), and the login node is not counted busy by it; otherwise under the login node
that handed it, `running on node14`. Other machines that see the same home list nothing of it.

**An allocation can be sized apart from its commands**, to land in a priority queue up to its
threshold and run several computations in it:

```python
errand.Slurm( gpus = 1, qos = [ ( "2:00:00", "qos_gpu-dev" ), ( None, "qos_gpu-t3" ) ],
              allocation = { "time": "2:00:00" } )
```

Its keys are this layer's own (`time`, `gpus`, `cpus`, `nodes`, ...); the qos is computed from its
time. Given back after `keep_alive` without use, it costs only the time it was used.

**Nobody waiting, it goes.** A run stopped while its allocation is still queued ( a Ctrl-C during a
long queue ) gives the allocation back at once, unless another run was handed to it too.

Once nothing has used it for `keep_alive`, the agent goes, the job ends, and the allocation is
released; at the latest, its `time` releases it. On a cluster other people share, a short
`keep_alive` is the polite one. Nothing has to be remembered, and nothing stays
held by mistake. Its directory is in `~/.cache/errand/main/allocations/` on the cluster ( or under the
`store` of the `Ssh` ): what it was sized for, what it was handed, what its agent said of each run.
→ [Agents and keeping warm](../agents)

## Preparing and running: two allocations

The preparation — resolving targets, building, collecting — runs in the allocation held warm, as the
run does: one job for both. When they want different allocations, the preparation gets its own
layers ( `prepare = [ … ]` ), each `Slurm` held warm on its own. A `prepare` without a `Slurm` prepares
on the machine `Ssh` leads to, with no allocation at all. See
[Preparing, then running](../environments#preparing-then-running).

## Inside someone else's allocation, errand does not queue

Inside a Slurm, PBS, OAR, LSF, SGE or Flux allocation that errand did not ask for ( a job you
submitted yourself ), `errand` does not take a claim in [the queue](../machine): the scheduler has
already decided what this process may have, and a second queue on top of it would only wait for
itself. In an allocation of errand's own, its queue carves it, as above. Slurm is the only batch system with a layer of its own
so far; the others are recognized, not driven.

