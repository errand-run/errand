---
layout: home

hero:
  name: "errand"
  text: "Run it there as if it were here"
  tagline: "Your command, in a container, over ssh, in a Slurm allocation or a Windows VM: the place set up, the files synced both ways, nothing left behind."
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

## What you would type by hand

<div class="by-hand-vs-errand">
<div class="side">
<div class="side-label">By hand</div>

```bash
scp -r ./ gpu-box:~/proj/
ssh gpu-box
  cd ~/proj
  salloc -p gpu --gres=gpu:1 -t 2:00:00
  srun apptainer exec --nv containers/cuda.sif \
    python train.py --lr 1e-3
  # ...the laptop sleeps, the ssh drops: is it still running?
exit
scp -r gpu-box:~/proj/out/ ./out/
# a week later: what did I leave running on gpu-box?
ssh gpu-box 'ps -u $USER; squeue -u $USER'
```

</div>
<div class="arrow" aria-hidden="true"></div>
<div class="side">
<div class="side-label">With errand</div>

```bash
errand run --env cluster --pull out \
  python train.py --lr 1e-3
```

</div>
</div>

The place is declared once, in a file you version:

```python
# errand-envs.py
import errand

errand.envs[ "cluster" ] = errand.Env( [ errand.Ssh( host = "gpu-box", root = "~/proj" ),
                                         errand.Slurm( partition = "gpu", gpus = 1, time = "2:00:00" ),
                                         errand.Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def" ) ] )
```

<Term scene="stack" caption="errand run --env cluster train.py. The ssh, the allocation and the container are the three layers declared above." />

## Run it there

The output is in your terminal as it comes, and Ctrl-C stops the work through every layer. What the
place declares, an env from its requirements, an image from its recipe, is installed there on first
use; what already exists is adopted, never rebuilt. Only what changed crosses, and what you ask for
comes back. Close the laptop: the work goes on, and `errand attach` picks it up. `errand status`
lists what runs on every machine you sent work to.

→ [Environments](/guide/environments) · [Smart sync](/guide/sync) · [Let it run](/guide/detached) ·
[What is running](/guide/status)

## Watch it live

![A run's page in errand web: its progress, two curves, and a view redrawn as the run writes it](/web-run.png)

```python
errand.step( f"iteration {it}", done = it / N, residual = errand.Log( res ) )   # the bar, the curves
errand.view( "temperature.svg", content = svg )                                  # redrawn as the run writes it
```

`errand run -O` opens the run's page, live, from a cluster node as from here. `errand web` shows every
run of every machine as a tree, with a table of their parameters and results.

→ [Every run, live in the browser](/guide/web) · [Steps and views](/guide/steps)

## A cache on every machine

```python
@errand.memo( version = 2 )
def reconstruct( sino, n_iter = 500 ):   # computed once for these arguments
    ...
```

The result is kept in a cache the sync carries both ways: computed on the GPU server, it is here
after the command, and on the cluster after the next push. A library's own cache directory can be
one too. Build directories and compiled kernels are kept per machine, out of your sources, and
`errand caches` shows what they hold and removes what is no longer used.

→ [Caches](/guide/caching)

## Talk with the run

A run tells errand where it is and what it needs, and errand answers:

```python
errand.require( gpus = 1, gpu_ram = "75%" )              # waits for its share; a card is assigned
llm = errand.serve( [ "ollama", "serve" ], on = "gpu-box", gpus = 1, idle = "2m",
                    vars = { "OLLAMA_HOST": "127.0.0.1:{port}" } )
requests.post( llm.url( "/api/chat" ), json = query )    # started at the first request, stopped when idle
```

Python is only one way to say it: a file to append to, a variable, `"$ERRAND" say`, from Fortran
as from a shell script. A run's page can ask for a service too, a renderer that draws its view on the
machine that has the card.

→ [Sharing a machine](/guide/machine) · [Servers kept while used](/guide/serve) ·
[In any language](/guide/protocol)

## You stay in control

What runs is the command you would have typed; `-v` prints every command errand starts, the ssh,
the `sbatch`, the `apptainer exec`; `errand shell --env cluster` lets you in. Everything is plain
files, and nothing is installed on the other machines. → [What errand is](/guide/what-is-errand)

**Also:** [pytest, Catch2 and cargo suites](/guide/runners/) · [grids of runs](/guide/matrices) ·
[MPI](/guide/mpi) · [a Windows VM from a Mac or Linux](/guide/layers/windows) ·
[warm between commands](/guide/agents)
