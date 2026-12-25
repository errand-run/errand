# 3 · A cluster and a virtual machine

You have a laptop, an account on a Slurm cluster reached over ssh, and a Linux server in the lab.
You train on the cluster, and your C++ code must also build in a virtual machine that errand boots
on the server. This tutorial does both from the laptop, then answers the question that follows:
what is still running, and where?

::: info Written from the code
This walkthrough was written from errand's source, not recorded from a session: the commands and what
happens are told, without sample output. To reproduce it you need a Slurm cluster, and a Linux x86-64
host with QEMU and KVM for the virtual machine.
:::

## The needs and the machines

```python
# errand-conf.py
import errand

errand.add_env( "train", errand.Python( "3.13", pip = [ "torch" ] ), errand.Cuda( ">=12" ) )
errand.add_env( "win", errand.Cpp( 23 ), system = "windows" )
```

```python
# ~/.errand/errand-conf.py
from errand import add_machine, add_partition, Ssh, Slurm

add_machine( "hpc", access = Ssh( hostname = "login.hpc" ), store = "/scratch/me/errand", computes = False )
add_partition( "hpc-gpu", access = Slurm( "hpc", partition = "gpu", cpus = 8,
                                          keep_alive = "30m",                   # kept 30 minutes once unused
                                          allocation = { "time": "4:00:00" } ) )  # what is asked of Slurm
add_machine( "lab-server", access = Ssh(), store = "/data/errand" )             # Linux, x86-64, KVM
```

- `keep_alive = "30m"` keeps the allocation, with an agent on its first node, for 30 minutes after
  the last command used it. Without it, one minute.
- `allocation = { "time": "4:00:00" }` sizes the job apart from the commands it serves: Slurm is
  asked for 4 hours, and commands run in it as long as they fit in what is left.
- `system = "windows"`: the environment needs Windows. errand installs and boots one on a machine that
  has QEMU.

→ [Slurm clusters](/guide/slurm) · [How errand gets there](/guide/means)

```bash
errand setup --env train --on hpc-gpu     # the environment, over there
errand setup --env win --on lab-server    # the Windows install, once: 20 to 60 minutes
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
errand run --env train --on hpc-gpu --gpus 1 -o train.py --epochs 50
```

The project is pushed to the cluster, in errand's store. Slurm gets a job; while it is pending, errand
says so. Once it runs, an agent starts on its first node and runs `train.py` there. The output streams to your terminal as it comes.

`-o` hands the script its run's own directory, as `$ERRAND_OUT_DIR`: one per run, so two trainings
never write over each other. When the script ends, that directory comes back to the laptop, under
`errand-outputs/runs/train.py/`, with the run's output and record. The terminal shows its path when
the run starts, and `errand web` lists it with the others.

A program that cannot be told where to write is the exception: `--pull checkpoints` brings that
directory of the project back after the command. It is one directory for every run, so keep it for
that case. → [Results and records](/guide/output)

## The next command starts faster

```bash
errand run --env train --on hpc-gpu -o eval.py --checkpoint $( errand runs path train.py/latest/last.pt )
```

`latest` is the newest run of `train.py`.

The allocation is still there, kept warm. No new job is submitted: the command goes straight to the agent on the node. It runs in the allocation if it fits: its cores
and GPUs within those declared, its `--time` within what the job has left. Otherwise it gets an
allocation of its own, and a warm one that nothing uses is given back first.

A command that runs in the allocation takes all of it unless it says what it needs (`--cpus`,
`--gpus`). A second one waits for room, and says so.

## A virtual machine, from a Mac

```bash
errand run --env win --on lab-server --pull build cmake -B build -G Ninja
errand run --env win --on lab-server --pull build cmake --build build
errand run --env win --on lab-server --pull build ctest --test-dir build
```

The Mac cannot boot this Windows; the lab server does. The first command boots the virtual machine
there, copies the project in, and runs `cmake` with the Visual Studio tools set up. `--pull build`
brings `build/` back to your Mac after the command. The machine stays up a while after the last one, so
the next command starts at once. `errand shell --env win --on lab-server` opens a shell in it.

## What is running

Three commands, in three terminals:

```bash
errand run --env train --on hpc-gpu -o train.py --epochs 500
errand run --env train --on hpc-gpu --gpus 2 sweep.py
errand run --env win --on lab-server ctest --test-dir build
```

Then, in a fourth, `errand status` lists what runs, by project and by machine:

- the training, in the allocation kept warm, with Slurm's job below the projects and the time it has
  left;
- the sweep, which did not fit ( two GPUs ), so it asked for a job of its own, pending: its line says
  since when;
- the tests in the Windows guest, listed with the machine that runs it;
- another project of yours in full too ( `errand status --mine` gives it one line ).

Each line's id is enough for `errand stop ID` or `errand attach ID`. Nothing is started to answer: errand
asks each machine's agent, or reads what it wrote down there. → [What is running](/guide/status)

What is kept between commands, the allocation included, is listed by `errand agents`: one agent per
machine, and what it keeps there.

## Close the laptop

The training does not need the laptop. Its agent writes its output to disk on the cluster. When the
connection drops, errand says so, and the run goes on.

Later, from the same project:

```bash
errand status            # lists it, still running or ended
errand attach ID         # the output from the start, then the end, then its directory brought back
```

`errand attach` brings back the run's directory, and what `--pull` asked for, as if you had never
left. With one run left to look at, the id can be omitted. → [Let it run](/guide/detached)

## Ctrl-C stops it

Ctrl-C in front of `errand run` or `errand attach` reaches the training on the compute node,
through ssh and the allocation. The agent there sends an interrupt, then a terminate
after 2 seconds, then a kill after 5 seconds, to the whole process group. errand exits with code 130.

Ctrl-C while a job is still pending gives it back: when nothing else waits for that allocation,
errand cancels the job in Slurm's queue.

The allocation itself stays warm for its `keep_alive`, ready for the next command.

## Stopping everything

```bash
errand agents stop            # every agent, here and on each machine work was sent to
errand agents stop --force    # the same, and what they still run
errand vm stop                # the virtual machines, here and on each machine reached by ssh
```

An agent that still runs something, or keeps a virtual machine up, stays, and says so:
`kept: 3 running ( --force stops them )`. `--force` stops what it holds, then the agent. You do not
have to do any of this: the allocation goes after 30 minutes unused, the virtual machine a few minutes after its last command,
the agents after 15 minutes with nothing to do.

## What you did not do

- No `sbatch` script, no `squeue` to watch, no `scp` of the results.
- No Windows machine to keep, no remote desktop, no copying the build back by hand.
- No list of what you left running: `errand status` has it.

Add `-v` to a command to see the commands errand starts for it.

## Next

[Agents and keeping warm](/guide/agents) · [Sharing the machine](/guide/machine) ·
[Slurm clusters](/guide/slurm) · [On Windows](/guide/means#on-windows) · [CLI reference](/reference/cli)
