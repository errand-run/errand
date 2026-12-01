# 3 · A cluster, a virtual machine, and what is running

You have a laptop, an account on a Slurm cluster reached over ssh, and a Linux server in the lab.
You train on the cluster, and your C++ code must also build in a virtual machine that errand boots
on the server. This tutorial does both from the laptop, then answers the question that follows:
what is still running, and where?

::: info Written from the code
This walkthrough was written from errand's source, not recorded from a session. To reproduce it you
need a Slurm cluster, and a Linux x86-64 host with QEMU and KVM for the virtual machine. Sample
outputs are illustrative: their format is the one errand prints, the names and numbers are made up.
:::

## The places

```python
# errand-envs.py
import errand

errand.envs[ "cluster" ] = errand.Env( [
    errand.Ssh( host = "login.hpc", root = "/scratch/me/myproject" ),   # shared with the compute nodes
    errand.Slurm( partition = "gpu", gpus = 1, cpus = 8,
                  keep_alive = "30m",                          # kept 30 minutes once unused
                  allocation = { "time": "4:00:00" } ),        # what is asked of Slurm
    errand.Apptainer( image = "containers/train.sif", recipe = "containers/train.def", flags = [ "--nv" ] ),
] )

errand.envs[ "win" ] = errand.Env( [
    errand.Ssh( host = "lab-server", root = "/home/me/myproject" ),     # Linux, x86-64, KVM
    errand.Windows( cpus = 8, ram = "16G", fetch = [ "build" ], keep = "15m" ),
] )
```

Read each stack from the outside in. `cluster` is: the login node, then an allocation, then the
container, then your command. `win` is: the lab server, then a Windows virtual machine that errand
installs and boots there, then your command.

- `keep_alive = "30m"` keeps the allocation, with an agent on its first node, for 30 minutes after
  the last command used it. Without it, one minute.
- `allocation = { "time": "4:00:00" }` sizes the job apart from the commands it serves: Slurm is
  asked for 4 hours, and commands run in it as long as they fit in what is left.
- `fetch = [ "build" ]` brings the guest's `build/` back after each command.

→ [Slurm](/guide/layers/slurm) · [Windows](/guide/layers/windows) · [Containers](/guide/layers/containers)

```bash
errand setup --env cluster     # the image, built over there
errand setup --env win         # the Windows install, once: 20 to 60 minutes
```

## A training, results brought back

```python
# train.py
import os, pathlib
out = pathlib.Path( os.environ.get( "ERRAND_OUT_DIR", "out" ) )
…
torch.save( model.state_dict(), out / "last.pt" )
```

```bash
errand run --env cluster -o train.py --epochs 50
```

The project is pushed to `/scratch/me/myproject`. Slurm gets a job; while it is pending, errand
says so. Once it runs, an agent starts on its first node, enters the container once, and runs
`train.py` there. The output streams to your terminal as it comes.

`-o` hands the script its run's own directory, as `$ERRAND_OUT_DIR`: one per run, so two trainings
never write over each other. When the script ends, that directory comes back to the laptop, under
`errand-outputs/runs/train.py/`, with the run's output and record. The terminal shows its path when
the run starts, and `errand web` lists it with the others.

A program that cannot be told where to write is the exception: `--pull checkpoints` brings that
directory of the project back after the command. It is one directory for every run, so keep it for
that case. → [Results and records](/guide/output)

## The next command starts faster

```bash
errand run --env cluster -o eval.py --checkpoint errand-outputs/runs/train.py/latest/last.pt
```

`latest` is the newest run of `train.py`, over there as here.

The allocation is still there, kept warm. No new job is submitted, no container is entered again:
the command goes straight to the agent on the node. It runs in the allocation if it fits: its cores
and GPUs within those declared, its `--time` within what the job has left. Otherwise it gets an
allocation of its own, and a warm one that nothing uses is given back first.

A command that runs in the allocation takes all of it unless it says what it needs (`--cpus`,
`--gpus`). A second one waits for room, and says so.

## A virtual machine, from a Mac

```bash
errand run --env win cmake -B build -G Ninja
errand run --env win cmake --build build
errand run --env win ctest --test-dir build
```

The Mac cannot boot this Windows; the lab server does. The first command boots the virtual machine
there, copies the project in, and runs `cmake` in `cmd.exe` with the Visual Studio tools set up.
`build/` comes back to your Mac after each command. The machine stays up 15 minutes after the last
one, so the next command starts at once, and the build directory is still there for it.

`errand shell --env win` opens `cmd.exe` in the guest, if you want to look around.

## What is running

Three commands, in three terminals:

```bash
errand run --env cluster -o train.py --epochs 500
errand run --env cluster --gpus 2 sweep.py
errand run --env win ctest --test-dir build
```

Then, in a fourth:

```bash
errand status
```

```text
running   ( on laptop, login.hpc, lab-server )
  myproject
    login.hpc              7c01d2aa  train.py --epochs 500  --env cluster  42 min   running
    login.hpc              a41c09d2  sweep.py  --env cluster               3 min    waiting: slurm job 81234: pending, 3 min
    windows on lab-server  5be1c0a7  ctest --test-dir build  --env win     1 min    running
  thesis-figures
    login.hpc  e3b90f44  fig4.py  --env cluster  8 min    running
  laptop: agent ( machine, pid 41210 ) idle 2 min
  login.hpc: slurm job 81230 running on node15, 3:18:04 left
  login.hpc: agent ( machine, pid 77310 ) 3 running
  lab-server: windows 80103674  8 cpus, 16G in use
  lab-server: agent ( machine, pid 20114 ) 1 running
```

- The training runs in the allocation kept warm: Slurm's job 81230, on its own line below the
  projects, with the time it has left.
- The sweep did not fit (two GPUs, one declared), so it asked for a job of its own. That job is
  pending: the line says so, and since when.
- The tests run in the Windows guest, and the virtual machine is listed with the machine that runs
  it.
- Another project of yours is shown in full too. `errand status --mine` gives it one line.
- Each id is enough for `errand stop 7c01d2aa` or `errand attach 7c01d2aa`.

Nothing is started to answer: errand asks each machine's agent, or reads what it wrote down there.
→ [What is running](/guide/status)

What is kept between commands, the allocation included:

```bash
errand agents
```

```text
  laptop           machine    pid 41210   up 2 h 05     idle 2 min of 15 min  ( release 1 )
  login.hpc        machine    pid 77310   up 48 min     3 running  ( release 1 )
  login.hpc        slurm job 81230 running on node15, 3:18:04 left
  lab-server       machine    pid 20114   up 48 min     1 running  ( release 1 )
```

One agent per machine, and what it keeps there: here, the allocation.

## Close the laptop

The training does not need the laptop. Its agent writes its output to disk on the cluster. When the
connection drops, errand says:

```text
errand: the connection to login.hpc was lost. The run goes on if it was running: `errand attach 7c01d2aa` follows it again
```

Later, from the same project:

```bash
errand status            # "launched, or left to be looked at" lists it, still running or ended
errand attach 7c01d2aa   # the output from the start, then the end, then its directory brought back
```

`errand attach` brings back the run's directory, and what `--pull` asked for, as if you had never
left. With one run left to look at, the id can be omitted. → [Let it run](/guide/detached)

## Ctrl-C stops it, through every layer

Ctrl-C in front of `errand run` or `errand attach` reaches the training on the compute node,
through ssh, the allocation and the container. The agent there sends an interrupt, then a terminate
after 2 seconds, then a kill after 5 seconds, to the whole process group. errand exits with code 130.

Ctrl-C while a job is still pending gives it back: when nothing else waits for that allocation,
errand cancels the job in Slurm's queue.

The allocation itself stays warm for its `keep_alive`, ready for the next command.

## Stopping everything

```bash
errand agents stop            # every agent, here and on each machine work was sent to
errand agents stop --force    # the same, and what they still run
errand vm stop                # the virtual machines, here and on each machine an Ssh leads to
```

An agent that still runs something, or keeps a virtual machine up, stays, and says so:
`kept: 3 running ( --force stops them )`. `--force` stops what it holds, then the agent. You do not
have to do any of this: the allocation goes after 30 minutes unused, the virtual machine after 15,
the agents after 15 minutes with nothing to do.

## What you did not do

- No `sbatch` script, no `squeue` to watch, no `scp` of the results.
- No Windows machine to keep, no remote desktop, no copying the build back by hand.
- No list of what you left running: `errand status` has it.

Add `-v` to a command to see the commands errand starts for it.

## Next

[Agents and keeping warm](/guide/agents) · [Sharing the machine](/guide/machine) ·
[Slurm](/guide/layers/slurm) · [Windows](/guide/layers/windows) · [CLI reference](/reference/cli)
