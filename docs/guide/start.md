# Quickstart

errand asks nothing of your project first. Start from a command you already run, then say where
else it should run.

## 1. A command, here

```bash
cd my-project
errand run make check              # what you would have typed, after `errand run`
errand run train.py --lr 1e-3      # a .py: run by the python of the place
```

The first word after errand's options is a `.py`, a file to execute, or a command; everything after
it belongs to that command. Each run is recorded in errand's store, never among your sources: what ran, how it ended, what it
printed. `errand web` shows them; `errand runs path` says where they are.

```bash
errand run -O train.py --lr 1e-3   # -O, --open: its page in the browser, live
```

The run's page shows its console, progress and curves as they come, and the images and pages it
writes ( [`errand.view`](./steps#view-a-file-that-evolves) ), here or on a cluster. `errand web`
lists every run. → [Every run, live in the browser](./web)

## 2. Say what the project needs

```python
# errand-conf.py, at the root of the project
import errand

errand.add_env( "main", errand.Python( "3.13", pip = [ "numpy" ] ) )
```

Nothing about how to install it, nor where: see [What a project needs](./environments). With a
`pyproject.toml` or a `requirements.txt` and no file at all, errand reads those
( [With nothing declared](./environments#with-nothing-declared) ).

## 3. Say what your machines are, then run there

```python
# ~/.errand/errand-conf.py
from errand import add_machine, Ssh

add_machine( "gpu-box", access = Ssh() )       # `ssh gpu-box` works: nothing else to say
```

```bash
errand envs                                        # what is declared, the machines, and their state
errand setup --dry-run                             # what getting an environment ready would run
errand run --env main python train.py              # here
errand run --env main --on gpu-box python train.py # there: pushed, installed, run
errand shell --env main --on gpu-box               # get in and look around
```

Environments are built the first time they are needed, checked before every run, and built anew when
the declaration changes. [Your machines](./machines) says what else a machine can say: a cluster's
partitions, a disk for errand's files.

## 4. Get the results back

```bash
errand run --on gpu-box -o ./simulate                        # a directory per run, brought back
errand run --on gpu-box --pull figures python train.py       # figures/ comes back too
```

The command gets `$ERRAND_OUT_DIR`, a fresh directory for this run, made over there and fetched into
the run's record here; `-o` shows what it writes there as its results. → [Results and records](./output)

## 5. Let it run, and find it again

```bash
errand run --batch --on gpu-box python train.py    # the shell comes back at once
errand status                                      # what runs, on every machine
errand attach                                      # follow a run again, results included
```

Close the laptop whenever you like: the work goes on over there. `errand status` lists what runs
on every machine you sent work to, and Ctrl-C on a followed run stops it wherever it is.
→ [What is running](./status), [Let it run](./detached)

## Next

- [What a project needs](./environments), [your machines](./machines), [how errand gets there](./means)
- [Running](./running): targets, options, `errand shell`
- [Four environments](/tutorials/environments), a guided tour
- A pytest, Catch2 or cargo suite: [Running a suite](./runners/)
