# errand

**Launch it on any machine.** errand does the setup, the sync and the clean up, and you find every run again.
Declare your machines once, and what each code needs.

```python
# errand-conf.py, in the project: what it needs
import errand

errand.project( )
errand.add_env( "train",
    errand.Python( "3.12", pip = [ "torch", "numpy" ] ), errand.Cuda( optional = True ) )
```

```python
# ~/.errand/errand-conf.py, in your home: your machines
from errand import add_machine, add_partition, Ssh, Slurm

add_machine( "gpu-box", access = Ssh() )
add_machine( "jz", access = Ssh(), store = "$WORK/errand", computes = False )
add_partition( "jz-h100", access = Slurm( "jz", partition = "gpu_p6" ) )
```

```bash
errand run python train.py                             # your laptop
errand run --on gpu-box python train.py                # a server
errand run --on jz-h100 --gpus 1 python train.py       # a cluster
```

- **Setup.** Needs are checked on each machine, and what is missing is installed.
- **Sync.** Only what changed crosses; downloads, memoized results and build caches are kept on every machine.
- **Every run, found again.** A directory per run: command, machine, commit, output, results. `errand web` shows them all.
- **Clean up.** Temporary files go by themselves; what no longer serves is listed, and removed when you say so.

More on the [documentation's home page](https://errand-run.github.io/errand/).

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
