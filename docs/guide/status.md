# What is running

```bash
errand status          # every project in full
errand status --mine   # this project in full, one line per other project
```

```text
running   ( on mac, lmo, cinaps )
  guitar_2000
    lmo  9d41c0e2  scripts/train_v0.py  --env lmo  41 min   running · iteration 41 · ▕███▎    ▏ 41 %
    lmo  b6e07a15  scripts/eval.py  --env lmo      3 min    waiting: room on lmo: gpus (0 free of 2, needs 1), 3 min
  sdot-ffi
    cinaps  3f2a9c1e  tests/test_w2.py  --env cin  2 min    waiting: slurm job 81234: pending, 2 min
  mac: agent ( machine, pid 75519 ) idle 12 s
  lmo: agent ( machine, pid 3207652 ) 2 running
  cinaps: agent ( machine, pid 1961742 ) 1 running
  cinaps: slurm job 81234 pending
  dormant, not asked: jz ( 3 d )
launched, or left to be looked at   ( errand attach ID )
  c7de7f9b  ended: PASS           local  2 h  bench.py
```

One command answers the question you otherwise answer with an ssh per machine, a `ps`, a
`squeue` and a guess: **what did I start, where, and is it still there?**

## What it shows

- **Runs**, wherever they are: here, over ssh, in an allocation, in a container.
- **Where a run is**, when it says so with [`errand.step`](./steps): `running · iteration 41 · ▕███▎    ▏ 41 %`.
- **What waits** for something that is not there yet, in place of `running`:
  `waiting: slurm job 81234: pending, 2 h 10`, `waiting: room on lmo: gpus (0 free of 2, needs 1), 3 min`.
- **What is kept between commands**: the agents, an allocation held warm, a virtual machine, a
  service, processes with torch already imported ( `Preload` ). With `--mine`, the agents of a machine
  are counted on one line.
- **Unowned** processes ( Linux ): something errand started that no agent holds any more, a run's
  child left in a session of its own for instance. It is shown with the `kill` that stops it.
- **What was launched, or left to be looked at**: a `--batch` run, or a command whose connection was
  lost, that ended and was not followed to its end yet, or whose machine does not answer.
  [`errand attach`](./detached#close-the-laptop) brings it back. → [Let it run](./detached)

A machine that cannot be reached is listed as `cannot say`, with the reason, not silently skipped.

## Stopping a run

```bash
errand stop 6575aafc            # that one, wherever it runs ( a prefix of its id is enough )
errand stop 6575aafc ea9ec989   # several
errand stop --mine              # everything this project runs, on every machine
errand stop                     # at a terminal: what runs or waits, numbered; answer 1 3, 2-4 or all
```

```text
  6575aafc  stopped
```

The id is the one `errand status` shows on each run's line ( with `--mine`: at the end of the line of
another project ), or the one `--batch` printed: a `--batch` run is stopped like any other. The run
is found where `errand status` finds it, then the agent that holds it stops it: INT, TERM after 2 s,
KILL after 5 s, to its whole process group. `errand stop` comes back once it is gone. Its record stays, with what it wrote; `errand forget ID` drops it from
the list once it is over.

A run **waiting** for room in a machine's queue ( `waiting: room on node14: the machine to itself` )
is stopped the same way: its place in the queue goes with it, and what waited behind it moves up. A
run waiting for its Slurm job is stopped too, and the job cancelled, unless another run uses it.

## How it knows

Every machine errand runs work on has an [agent](./agents). The agent writes down each job it
starts, in its own directory on that machine ( `~/.cache/errand/main/place/<host>/<version>/jobs/` ):
its process group, its start time, the project.

`errand status` asks each agent what it holds. It asks this machine's directly, and every machine
work was sent to from here over the connection kept to it, or one ssh. The list of those machines is
the **ledger**, `~/.cache/errand/main/machines/`, which keeps a machine for two weeks after its last
use. Over there, nothing is started to answer: no agent, no allocation, no virtual machine.

A run handed to a Slurm allocation is followed by the agent of the login node that handed it, through
the files it writes on the disk the nodes share, and the state of its job is asked of Slurm: it shows
on the login node's line, like any other.

Typed on a machine that runs work ( a lab server, say ), `errand status` shows everything its agents
run, whoever started it and from wherever.

### The machines asked

The machines are those work was sent to from here: errand keeps them, and forgets one after two
weeks without work sent there. Looking at a machine ( `errand status`, `errand tui` ) does not keep it.

```bash
errand machines                       # which, most recently used first
errand machines forget h              # not asked any more, until work is sent there again
errand machines rename cinaps lab     # shown as `lab`, whatever name reaches it
errand machines watch jz on           # always contacted ( auto: while work is sent there )
errand machines gauges jz off         # its CPU / memory / GPU gauges not measured; what runs there still followed
```

A machine reached under several names ( `cinaps` and `hugo.leclerc@cinaps` ) is one when it says
so: its agent answers an id made of the one its system was given at installation ( Linux's
`/etc/machine-id`, a Mac's IOPlatformUUID, Windows' MachineGuid ) and of its hostname. Two `node14`
of two clusters are two machines; an id errand would keep in its own directory would not tell
apart the nodes of a cluster, which share a home. Until a machine has answered it ( an older
errand, a container without one ), the same ssh name but for the user, the same label, or the same
hostname answered make one. It shows its oldest name, or the label it was given; two machines of
one name are told apart by how they are reached. A label is refused when another machine is
already known by that word, and this machine keeps its own name.

A machine no work was sent to for a day is **dormant**: neither `errand status` nor `errand tui`
contacts it, so that no agent of errand's starts for nothing on a machine others share ( a cluster's
login node ). `errand status` names it; `errand tui` shows it greyed. `a` on a dormant machine in
`errand tui` or `errand web` watches it from now on; on a machine watched, `a` switches its gauges off
( or on again ): no CPU, memory or GPU measured there, what runs there followed all the same. Both are
saved. `errand agents stop` contacts every machine, dormant or not.

In `errand tui`: `f` forgets the machine under the cursor, `r` names it, `k` kills what runs there,
each once confirmed. Forgetting a machine stops nothing over there: `k`, or `errand agents stop`, does.

## Stopping work

| what | how |
|---|---|
| the command in front of you | **Ctrl-C**. It reaches the work through every layer |
| a run, wherever it is | `errand stop ID` |
| what is kept between commands ( what runs goes on ) | `errand agents stop` |
| the agents of the machines whose name matches | `errand agents stop lmo` |
| the agents, and what they hold | `errand agents stop --force` |
| everything that holds nothing, then this machine's agent again ( errand changed ) | `errand agents restart` |
| the virtual machines, here and where the project's environments boot theirs | `errand vm stop` |

Ctrl-C is handled by the agent over there, not by the errand in front of you: an interrupt first,
a terminate after 2 s, a kill after 5 s, on the whole process group. It happens even if your
laptop's connection is already gone. → [Agents: Ctrl-C](./agents#ctrl-c-stops-the-work)

## What happens when something dies

| what dies | what happens |
|---|---|
| your laptop sleeps, the network drops, the terminal closes | the work goes on; `errand attach` picks it up |
| the errand command you typed, killed | the same: the run is its agent's, not the command's |
| an agent, by SIGTERM | it stops what it holds first, and each run's record says so |
| an agent, by SIGKILL or the OOM killer | the next agent on that machine ends what it held, and each run's record says why; a run handed to Slurm goes on, and is followed again |
| a service, a virtual machine, when the agent that held it was killed | the next agent on that machine stops it |

That is the rule behind the whole part: **nothing errand starts runs without someone on that
machine keeping track of it.** The design is in
[ADR 0008](https://github.com/errand-run/errand/blob/main/docs/adr/0008-nothing-runs-unowned.md) and
[ADR 0009](https://github.com/errand-run/errand/blob/main/docs/adr/0009-arrivals.md).

## Next

[Agents and keeping warm](./agents) · [Sharing a machine](./machine) ·
[Slurm allocations](./layers/slurm) · [Virtual machines](./layers/windows)
