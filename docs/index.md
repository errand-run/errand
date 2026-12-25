---
layout: home

hero:
  name: "errand"
  text: "Stop babysitting your jobs"
  tagline: "Declare your machines once, and what each code needs. errand takes care of the rest."
  actions:
    - theme: brand
      text: "Quickstart"
      link: /guide/start
    - theme: alt
      text: "What errand is"
      link: /guide/what-is-errand
    - theme: alt
      text: "GitHub"
      link: https://github.com/errand-run/errand
---

<Term scene="machines" caption="The same command on a laptop, on a server, on a cluster." />

## Say what it needs

**Your project says what it needs. Your machines say what they have.**

In the project, versioned with it:

::: code-group

```python [Python]
# errand-conf.py
import errand

errand.project( )
errand.add_env( "train",
    errand.Python( "3.12", pip = [ "torch", "numpy" ] ), errand.Cuda( optional = True ) )
```

```python [C++]
# errand-conf.py
import errand

errand.project( )
errand.add_env( "train",
    errand.Cpp( 23 ), errand.Packages( "gmp" ) )
```

```python [Julia]
# errand-conf.py
import errand

errand.project( )
errand.add_env( "train",
    errand.Julia( "1.11" ) )
```

```python [Rust]
# errand-conf.py
import errand

errand.project( )
errand.add_env( "train",
    errand.Rust( "1.90" ) )
```

```python [Tools]
# errand-conf.py
import errand

errand.project( )
errand.add_env( "train",
    errand.Packages( "ffmpeg", "imagemagick" ) )
```

:::

In your home, once for all your projects:

```python
# ~/.errand/errand-conf.py
from errand import add_machine, add_partition, Ssh, Slurm

add_machine( "gpu-box", access = Ssh() )
add_machine( "jz", access = Ssh(), store = "$WORK/errand", computes = False )
add_partition( "jz-h100", access = Slurm( "jz", partition = "gpu_p6" ) )
```

errand looks at each machine, writes down what it finds there, and gets your needs met with what is at hand: an
environment it builds, a container image, or the modules of the cluster.

→ [Environments](/guide/environments) · [Smart sync](/guide/sync)

## No babysitting

Your run waits its turn, on the machine as in the queue, and says what it waits for. Its output comes to your terminal as it
is written, and its page in the browser shows its progress and curves. Close the laptop: the work goes on, and errand
follows it again. Ctrl-C stops it, through every layer.

→ [Let it run](/guide/detached) · [What is running](/guide/status)

## No bookkeeping

Each run has a directory of its own, brought back to you: the command, the machine, the commit, the output, the results.
`errand web` shows every run on every machine, to compare them. You know what ran, where, and with what.

![A run's page in errand web: its progress, two curves, and a view redrawn as the run writes it](/web-run.png)

→ [Every run, live in the browser](/guide/web) · [Results and records](/guide/output)

## No cleaning up

Environments, images and caches live in one place per machine, shared by your projects, never in your sources. Temporary
files go by themselves. What no longer serves is listed, and removed when you say so.

→ [Caches](/guide/caching) · [Where errand writes](/guide/storage)

## Your coding agent gets it too

- **Nothing to repeat.** Machines and needs are written down: no host names, queue flags or install steps to tell it again.
- **Fewer tokens.** One command, where it would have driven ssh, rsync, sbatch and a polling loop.
- **Less doubt.** Every run has an id. It goes on if the agent's command is cut, and `errand status` says where it stands.
- **Fewer mistakes.** It reads what actually ran instead of assuming it.

## You stay in control

What runs is the command you would have typed. `-v` shows every command errand starts, `errand shell` lets you in,
everything is plain files, and there is nothing to install on the other machines.

**Also:** [test suites](/guide/runners/) · [grids of runs](/guide/matrices) · [MPI](/guide/mpi) ·
[virtual machines](/guide/means#on-windows) · [GPU sharing](/guide/machine) · [servers kept while used](/guide/serve)
