# errand

**Run it there as if it were here.** errand runs your work through layers of places, ssh, containers, Slurm, virtual
machines, and takes care of the rest: files synced both ways, runs you watch and talk with, caches on every machine.

```python
# errand-conf.py: a place, declared once
import errand

errand.envs[ "cluster-jax" ] = errand.Env( [
    errand.Ssh( host = "gpu-box", root = "~/proj" ),
    errand.Slurm( partition = "gpu", gpus = 1, time = "2:00:00" ),
    errand.Apptainer( recipe = "containers/jax-cuda.def" )
] )
```

```bash
errand run --env cluster-jax -O train.py --lr 1e-3          # synced, allocated, in the container; its page opened
errand status                                               # what runs, on every machine
errand web                                                  # every run, its curves, views and results
```

The output is in your terminal as it comes, and each run gets a directory of its own, brought back. What it does, one use
at a time, is on the [documentation's home page](https://errand-run.github.io/errand/): run it there, watch it live, a
cache on every machine, talk with the run.

## Installing

```bash
pip install errand-run          # in an environment you have
uv tool install errand-run      # or as a tool ( pipx install errand-run )
```

One program, with no dependency, for Linux, macOS and Windows; the distribution is `errand-run` (`errand` on PyPI is another
project), the command is `errand`. A Python, 3.8 or later, reads the `errand-conf.py` files; nothing has to be installed in it. For
`import errand` in a file run by hand or in an editor: `pip install errand-lib`.

From a checkout: `make install` (compiled by Go; `make` says what else there is).

## Documentation

[errand-run.github.io/errand](https://errand-run.github.io/errand/), from [`docs/`](docs/). Worked examples in
[`examples/`](examples/).

## The sources

| | |
|---|---|
| `cmd/errand` | the program, and the tests that drive it as a user does |
| `internal/agent`, `internal/command` | the agent of a place, and what the verbs do |
| `internal/reach`, `internal/filesync` | the way to other machines, and the files that cross |
| `internal/layer`, `internal/project`, `internal/queue` | the layers, what a project declares, sharing a machine |
| `internal/runinfo`, `internal/svc`, `internal/caches`, `internal/download` | runs, services, caches, downloads, as data |
| `internal/page`, `internal/tui` | what runs, shown |
| `lib` | the Python: what reads declarations, what a run imports; carried by the program, and distributed as `errand-lib` |
| `packaging`, `Makefile` | the wheels, the releases |
| `docs`, `docs/adr` | the site, and the decisions |

## Status

A preview. The API may still move.
