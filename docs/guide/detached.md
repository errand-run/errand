# Let it run: `--batch` and `attach`

```bash
errand run --batch --env cluster train.py   # launched; the shell is yours again
errand status                               # later: how it is going
errand attach 9d41                          # follow it again, and bring it back
```

Two ways to stop watching a run without stopping it. `--batch` launches the work and gives the shell
back at once. A command you wait for keeps running when your laptop closes, and `errand attach`
picks it up again.

## Close the laptop

```bash
errand run --env cluster train.py   # the laptop closes halfway
errand attach                       # later: the rest of the output, the end, the results here
```

Every run belongs to the [agent](./agents) of the machine it runs on, this one included: it writes the
run's output into the run's directory as it comes, so a closed laptop, a dropped network or a closed
terminal loses nothing. The work goes on, and the command here follows it again by itself as soon as
the machine answers, from where it was: no line twice, none missing.

```text
errand: the connection to login.hpc was lost: it is followed again as soon as it can be ( for 10m0s at most )
```

After ten minutes without an answer, it gives up, and says how to take it up later:

```text
errand: the connection to login.hpc was lost. The run goes on if it was running: `errand attach 9d41c0e2` follows it again
```

`errand attach` follows it again: it shows the output from the start, waits for the end, and brings
the results back as the command would have. Alone, it takes the one run there is to follow; with
several, it asks which ( `errand status` lists them ). `errand attach ID` picks one, by the start of its
id ( `9d41` for `9d41c0e2a8b61f37` ). A run that ended meanwhile is shown whole, and brought back
all the same.

At a terminal, Ctrl-] lets go of the run you are watching: the command ends, the run goes on, and
`errand attach` follows it again. Ctrl-C, unlike a lost connection, stops the work, wherever it runs.

## Launch and come back: `--batch`

```bash
errand run --grid=, --batch --env gpu,cluster bench.py
```

```text
3f2a9c1e5b7d0a42  bench.py  · gpu
  launched on gpu-box: errand attach 3f2a9c1e5b7d0a42 to follow it, errand status to see how it goes
9d41c0e2a8b61f37  bench.py  · cluster
  launched on login.hpc: errand attach 9d41c0e2a8b61f37 to follow it, errand status to see how it goes
```

`--batch` is a **mode, not a layer**: the run is the same, with the same paths, the same queue and the
same records. It goes **the same way** as a run you wait for -- a job of the environment's
[agent](./agents) -- with one difference: the shell comes back as soon as the run is started. So it
is where every run is: in `errand status`, `errand tui`, `errand web`; `errand attach 3f2a` follows it
again, with its output from the start; `errand stop 3f2a` stops it.

Under [`Slurm`](./layers/slurm), a run you wait for and a `--batch` run go the same way too: into an
allocation asked with `sbatch`. With `--batch`, the shell comes back once the run is handed to it,
before the job has started. A run in a container is a job of the container's agent, either way.

A container image the run needs is made before the shell comes back. Anything else that goes wrong
goes into the run's record, as for a run you wait for: `errand status` says `ended: FAIL`, and
`errand attach` shows why.

`--batch` is refused for a virtual machine errand boots: it goes when nobody uses it, so a run cannot
be left in it.

## Following what was launched

```bash
errand status          # what runs everywhere, then what was launched or left to be looked at
errand watch           # a line each time a run starts, waits, ends or is forgotten, until Ctrl-C
errand stop 3f2a       # stop it, wherever it runs ( its record stays )
errand forget 3f2a     # drop a run that is over from the list; its results stay
errand forget finished # drop every one that is over
```

```text
running   ( on mac, gpu-box, login.hpc )
  bench
    login.hpc  9d41c0e2  bench.py  · cluster  --env cluster  2 h 03   waiting: slurm job 918273: pending, 2 h 03
  mac: agent ( machine, pid 75519 ) idle 12 s
  gpu-box: agent ( machine, pid 3207652 ) idle 4 min
  login.hpc: agent ( machine, pid 1961742 ) 1 running
  login.hpc: slurm job 918273 pending
launched, or left to be looked at   ( errand attach ID )
  3f2a9c1e  ended: PASS           gpu@gpu-box  2 h  bench.py  · gpu
```

A run that runs or waits is listed with its machine. One that ended and was not looked at yet, or
whose machine does not answer, is listed under **launched, or left to be looked at**, until it was
followed to its end ( `errand attach` ) or forgotten ( `errand forget` ). `errand
watch` keeps no state of its own: it listens to the agents of the machines runs were sent to, so it can
be stopped, restarted, or run twice. → [What is running](./status)

## The run's directory is the state

Each run's directory is made before the run starts, so the record of every run has a known path. **A
`result.json` arriving where it should is the completion signal.** Nothing has to stay connected for
that: the [records](./output) every run leaves in errand's store are all there is to follow.

What is kept here, besides, is a note per run started from this machine, in errand's per-user
directory ( `~/.cache/errand/main/runs/<id>.json` ): where the run is, and on which machine. It goes
once the run was followed to its end.

## Results come back when you ask

A finished remote run stays over there until something collects it: `errand status` and
`errand attach` do. → [Results are pulled, not pushed](./sync#results-are-pulled-not-pushed)

## Next

[Several runs: grids](./matrices).
