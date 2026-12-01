---
layout: home

hero:
  name: "errand"
  text: "Run it there as if it were here"
  tagline: "errand runs your work through layers of places, ssh, containers, Slurm, virtual machines, and takes care of the rest: files synced both ways, runs you watch and talk with, caches on every machine."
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

## One command, wherever it runs

<Term scene="stack" caption="errand run --env cluster-jax train.py: an ssh, a Slurm allocation and a container, declared once under that name." />

`cluster-jax` is a place declared once, in a file you version: here an ssh to `gpu-box`, a Slurm allocation, and a container
with Jax and CUDA. What it needs is installed there on first use, from what you declared, and adopted afterwards. Only what
changed crosses. The run waits its turn, on the machine as in the allocation, and says for what.

Each run writes into a directory of its own, named by when, where and with what it ran: two runs never write over each other,
and the directory comes back with the run, beside its output, its results and its page. The output is in your terminal as
it comes, Ctrl-C stops the work through every layer, and if the laptop sleeps the work goes on: `errand attach` picks it up,
`errand status` lists what runs on every machine.

→ [Environments](/guide/environments) · [Smart sync](/guide/sync) · [Let it run](/guide/detached) ·
[What is running](/guide/status)

## Watch it live

![A run's page in errand web: its progress, two curves, and a view redrawn as the run writes it](/web-run.png)

```python
errand.step( f"iteration {it}", done = it / N, residual = errand.Log( res ) )   # the bar, the curves
errand.view( "temperature.svg", content = svg )                                  # redrawn as the run writes it
```

`errand run -O` opens the run's page, live, from a cluster node as from here. `errand web` shows every run of every
machine as a tree, what waits and why, with a table of their parameters and results.

→ [Every run, live in the browser](/guide/web) · [Steps and views](/guide/steps)

## A cache on every machine

```python
sino = errand.local_path( "errand://lmo/data/scan-042" )   # a path here: the source if this machine sees it, else a copy

@errand.memo( version = 2 )
def reconstruct( sino, n_iter = 500 ):                    # computed once for these arguments
    ...
```

Data at an address, on another machine or behind a URL, is copied once per file system, agent to agent, and the copy
taken up again after a cut; a machine that shares the disk reads the source as it is. A memoized result is kept in a cache
the sync carries both ways: computed on the GPU server, it is here after the command, and on the cluster after the next
push. Build directories and compiled kernels are kept per machine, out of your sources. `errand caches` shows what each
holds, and removes what you say is no longer used.

→ [Caches](/guide/caching)

## Talk with the run

A run tells errand where it is and what it needs, and errand answers:

```python
errand.require( gpus = 1, gpu_ram = "75%" )              # waits for its share; a card is assigned
llm = errand.serve( [ "ollama", "serve" ], on = "gpu-box", gpus = 1, idle = "2m",
                    vars = { "OLLAMA_HOST": "127.0.0.1:{port}" } )
requests.post( llm.url( "/api/chat" ), json = query )    # started at the first request, stopped when idle
```

Python is only one way to say it: a file to append to, a variable, `"$ERRAND" say`, from Fortran as from a shell script. A
run's page can ask for a service too, a renderer that draws its view on the machine that has the card.

→ [Sharing a machine](/guide/machine) · [Servers kept while used](/guide/serve) · [In any language](/guide/protocol)

## You stay in control

What runs is the command you would have typed; `-v` prints every command errand starts, the ssh, the `sbatch`, the
`apptainer exec`; `errand shell --env cluster-jax` lets you in. Everything is plain files, and there is nothing to install on
the other machines: errand brings itself, into its own cache. → [What errand is](/guide/what-is-errand)

**Also:** [pytest, Catch2 and cargo suites](/guide/runners/) · [grids of runs](/guide/matrices) · [MPI](/guide/mpi) ·
[virtual machines](/guide/layers/windows) · [warm between commands](/guide/agents)
