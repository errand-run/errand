# Results and records

```bash
errand run --env cluster train.py                  # its record comes back, into errand's store here
errand run --env cluster -o train.py               # train.py writes into $ERRAND_OUT_DIR, its run's directory
ls $( errand runs path train.py )                  # one directory per run, and latest
errand run --out "results/{env}/{when}" train.py   # the same, in your own layout
```

Every run leaves a **record**: what ran, where, when, how it ended, and what it
printed, in a directory of its own named by when, where and with what. With `-o`, that directory is
also the run's, for the files it writes: brought back from wherever it ran, shown on the terminal and
in [`errand web`](./web), and never shared with another run. Everything is plain files in errand's
store here, by project ( `~/.cache/errand/main/projects/<project>/`, never in the tree of the sources ): no database,
nothing to query but the tree. `errand web` browses it; `errand runs path` says where it is.

## On the terminal

```text
▸ lmo → micromamba:torch                                             ↑ 3 files · 12 kB · 410 ms
  ▸ solve.py
    ↗ http://127.0.0.1:8765/r/c7de7f9b8923a006
    ↗ file:///home/me/.cache/errand/main/projects/proj/runs/solve.py/2026-11-18_14h04m33-torch@lmo/
    │ it 2 residual 1.0e-02
    │ warning: slow convergence
    │ PASS solve.py  903 ms · residual 0.001
```

```text
▸ laptop
  ▸ broken.py
    ↗ http://127.0.0.1:8765/r/ce5909f01a866c5a
    ↗ file:///home/me/.cache/errand/main/projects/proj/runs/broken.py/2026-11-18_14h06m02-local@laptop/
    │ Traceback (most recent call last):
    │   File "/home/me/proj/broken.py", line 4, in <module>
    │     raise ValueError( "the matrix is singular" )
    │ ValueError: the matrix is singular
    │ FAIL broken.py  32 ms
    │ ↳ /home/me/.cache/errand/main/projects/proj/runs/broken.py/2026-11-18_14h06m02-local@laptop/output.txt
```

A run starts with where it runs: the machine and what it goes through, with what was pushed there on the
right. Then the run has a header, then where to see it -- its page in [`errand web`](./web) and its
directory --, its output behind a gutter, and the line that says how it ended, behind the same
gutter: its status, how long it took, its results when they are short numbers or words, and, when it
failed, where its whole output is.

An entry's failure shows the traceback of its own frames and its libraries', not errand's nor the
import machinery's. A run colors its output as it would on this terminal: errand sets `FORCE_COLOR`
and `CLICOLOR_FORCE` for it when this terminal shows colors, unless `NO_COLOR` is set or they
already have a value. The gutter is drawn on this terminal, never written into the record: copy
from `output.txt` to get the lines as they were. The push is said on the place line while it lasts,
and what it sent stays on its right. How long a run has run, the step it is at and what it waits for
are said under its last line, `┆ 41 s · iteration 41`, until it writes again: never in the history.

With `-j`, several runs go at once ( `4 at a time` ), and each is shown as one block when it ends,
everything it wrote in it. Nothing is drawn of them while they run, and nothing typed reaches them.

### A run that asks

A run reads the keyboard here, wherever it runs, when the keyboard and the screen are a terminal's
and it runs alone: type as you would to it, the terminal echoes and edits the line, Enter sends it,
Ctrl-D ends its input. A run that wrote a line without its end, then nothing for two seconds, says
so after it: `⌨ waits for input?` -- a hint, errand cannot know.

When errand's own input is a pipe ( `echo 12 | errand run …` ), a run alone reads it, wherever it
runs. Under `-j`, with `--batch`, and off a terminal otherwise, its input ends at once: nothing waits
for an answer that cannot come.

`--plain`, or `ERRAND_OUTPUT=plain` for a machine, drops the gutter and the colors.

## Its own directory: `-o`

```bash
errand run --env cluster -o train.py
```

```python
# train.py
import os, pathlib
out = pathlib.Path( os.environ[ "ERRAND_OUT_DIR" ] )
torch.save( model, out / "model.pt" )
```

Every run is handed its directory as **`$ERRAND_OUT_DIR`**. What it writes there is brought back with
the record, from the other machine, the container, the allocation, and is seen with it in `errand web`;
`-o` shows those files as the run's results. Two runs never share it: a grid, or the same command typed
twice, writes into as many directories. A script needs no fallback such as `"."`: one would write into
the project itself ( below ).

## What a run writes in the project

A run, here or on another machine, has a copy of the project of its own, as it was at the launch ( here, when the
directory [is a project](./sync) ). What it makes, changes or removes there, outside the [zones](./sync#zones) and what is excluded, **comes back here to the
same path**, as if it had run here:

```text
  ↓ 3 files of the project written by the run: data/table.csv, figures/a.png, old.txt ( removed )
```

A file you changed here since the launch is not touched. The run's version stays in its record, under
`left/`, and errand says so. So does a file that two runs of one command wrote differently: neither is
chosen. What a run replaced here is kept in its record, under `before/`.

```text
errand: 1 file changed here since the launch, left as here: data/table.csv
  to settle: errand merge 'train.py/2026-09-25_18h04m11-gpu@box'
```

```bash
errand merge                       # the runs with files that wait
errand merge RUN                   # merged into the project, as git merges a text
errand merge RUN data.bin --theirs # the run's version; --mine: the one here
```

A large result, or one per run, belongs in `$ERRAND_OUT_DIR`; what is built, in the build directory.

## Choosing the directory

`--out` does the same under another tree, or as a pattern from the project root:

```bash
errand run --out results train.py                  # results/train.py/…
errand run --out "results/{env}/{when}" train.py   # results/gpu/2026-09-25_18h04m11/
```

The pattern takes `{path}` `{name}` `{when}` `{place}` `{env}` `{params}`, described below.

`{params:a,b}` keeps only the parameters it names, in that order:

```bash
errand run --out "results/{params:case,method,n}/{when}" bench.py::solve --case=ring --method=lu --n=5000 --path=data/x
# results/case=ring,method=lu,n=5000~3f9c1e/2026-09-25_18h04m11/
```

A name stays short, and says what tells your runs apart. When the run has parameters left out of it
( `path` above ), a short hash of all of them goes on the end: two runs that differ only by those
are still two directories. With every parameter named, there is no hash.

An [entry](./declaring-work) always has its directory, as `p.out_dir`.

## Bringing back more: `--pull`

A command that writes elsewhere in the project, over there or in its place here, gets it back with `--pull`:

```bash
errand run --env cluster --pull plots --pull checkpoints train.py
```

Each `DIR` is relative to the project root, and comes back after the command, whether it passed or
failed. A run of this machine needs it too for what it builds where each place has its own ( `dist`,
`build`, and the other `build` [zones](./sync#zones) ): those stay in its place otherwise. It is a last resort, for a program whose output directory cannot be chosen: `plots/` is one
directory for every run, so two runs at once write over each other's files there, and what comes back
is whatever was there last. A run's own directory ( `-o` ) has none of that.

A `back` [zone](./sync#zones) does the same for every command, declared once in the project:
`errand.project( zones = { "/results": "back" } )`.

Only what was asked for comes back. The rest of the copy over there, and the records of other
runs, stay where they are ( [Results are pulled, not pushed](./sync#results-are-pulled-not-pushed) ).

## The runs tree

```text
<store>/main/projects/<project>/runs/
  train.py/
    2026-09-25_18h04m11-gpu@gpu-box/
    2026-09-25_18h11m02-local@laptop/
    latest -> 2026-09-25_18h11m02-local@laptop
    summary.json
  make/
    2026-09-25_18h20m40-local@laptop-args=-j16/
```

A run's directory is

```text
runs/{path}/{when}-{place}[-{params}]/
```

- **`{path}`** is the file, from the project root, extension included: what you typed to run it. A
  command is its first word ( `make` ). Two `solve.py` in two directories, or a `solve.py` beside a
  `solve.cpp`, never share one. An [entry](./declaring-work) adds its name below:
  `runs/bench/solvers.py/cost/…`.
- **`{when}`** is the moment the command started, to the second. One stamp for the whole command,
  however many processes, machines or batch jobs it turns into: that is what lets every part of it
  land in a directory known before it ran.
- **`{place}`** is the environment and the machine: `gpu@gpu-box`. The same environment on two
  machines gives two sets of numbers, and so does one machine with two environments.
- **`{params}`** is what was asked for, in words: the arguments ( `args=-j16` ) or an entry's
  parameters ( `method=newton,n=5000` ), sorted. Past a readable width it is cut, with a short hash on
  the end: what falls past the cut is not in the name. To choose what is, name it in a `--out`
  pattern: `{params:case,n}`.

Each run makes its directory when it starts, and nothing else writes in it; two runs that would
have the same name get `~2`, `~3` on the end. Everything above it accumulates. A
[grid](./matrices) adds names, never levels.

**`latest`** is a symlink to the newest run. Leave a viewer open on `latest/shape.png` and reload it.
On a filesystem without symlinks it is simply missing.

## What a run directory holds

```text
2026-09-25_18h04m11-gpu@gpu-box/
  launch.json      what ran, where, when -- written before it starts
  result.json      always: the same, and how it ended -- written last
  output.txt       everything it printed, both streams interleaved, a child's included
  stdout.txt       the process's standard output, as written to it
  stderr.txt       its standard error, apart
  steps.jsonl      where it said it was ( errand.step )
  model.pt         what it wrote there, with -o
```

**`stdout.txt` and `stderr.txt` are the raw streams**: what the process wrote to its descriptors,
the C library's writes, a child's, and a fault handler's included. `output.txt` is both, interleaved as
they came. The agent of the place copies them: a segfault
or an abort leaves in `stderr.txt` everything written up to the end -- with Python's word on where it
crashed -- and the run's `result.json` is written all the same ( `status: FAIL`, `error: signal
SIGSEGV` ). On a terminal, it takes the streams through two pseudo-terminals: what runs still sees a
terminal ( colors, progress bars ), and what it shows here goes behind the gutter. On Windows, they
are pipes.

**A process that fails says the last of its stderr.** When a run ends by a nonzero exit status or a
signal ( `exit 3`, `signal SIGSEGV` ), the last lines of `stderr.txt` follow the reason, in the
report and in `error:`.

**A run comes back once finished.** From another machine, a run's directory is brought back only
once its `result.json` is written: never half of one, however early you ask ( `errand status` on a
`--batch` ). And a pull never deletes here: what you have that is gone over there stays.

```json
{
  "v": 1,
  "name": "train.py",
  "file": "train.py",
  "argv": [ "train.py" ],
  "date": "2026-09-25T18:04:11+02:00",
  "started": 1790352251.03,
  "env": "gpu",
  "place": "gpu@gpu-box",
  "host": "gpu-box",
  "project": "/home/me/proj",
  "commit": "4f2a1b9",
  "dirty": true,
  "errand": "2026.11.26.2",
  "params": { },
  "tags": { "driver": "jax" },
  "label": "train.py",
  "status": "PASS",
  "error": null,
  "exit": 0,
  "duration_s": 12.406,
  "ram_mb": 1840.2,
  "results": { "loss": 0.12 },
  "output_file": "output.txt"
}
```

`status` is `PASS`, `FAIL` or `SKIP`; `error` the reason of the last two ( `exit 1` ); `place` the environment and the machine, as in the
directory's name; `results` the numbers it said.

- **`duration_s` leaves out the waiting.** Time spent waiting for the machine is not time the work
  took.
- **`checkouts`**, when it took some ( [The packages you work on](./environments#the-packages-you-work-on) ): each with its name, path, `commit` and `dirty`.
- **`commit` and `dirty` are provenance.** errand records that the tree was dirty, and runs anyway.
- **`output.txt` is written as the run talks**, not at the end, so `tail -f` works on it, here or on
  the other machine.

## Summaries

Each case has a `summary.json` beside its runs: one row per run, and the range of every number across
them. That is the file to read after a [grid](./matrices).

```json
{ "v": 1, "passed": 7, "failed": 1, "skipped": 0, "runs": 8,
  "duration_s": [ 11.9, 64.8 ], "seconds": [ 11.2, 64.8 ],
  "entries": {
    "2026-09-25_18h04m11-gpu@gpu-box-n=5000":  { "status": "PASS", "duration_s": 12.406, "seconds": 12.406 },
    "2026-09-25_18h04m11-local@laptop-n=5000": { "status": "PASS", "duration_s": 61.2, "seconds": 61.2 } } }
```

It is recomputed after every run by reading the `result.json` files beside it, so it is always right:
delete it, or half the runs, and the next run writes it again. Numbers are summarized per key
( min and max ); a single value prints as a value, a spread as a pair. Strings are kept in
`result.json` and left out.

## What else is on disk

Everything errand writes for a project is in one directory of errand's store here, never in the tree of its sources
( ADR 0050 ):

```text
<store>/main/projects/<project>/     <project>: its root from the home, directories joined by --
  root      the project's root
  runs/     the record of every run, as above
  caches/   the libraries' caches ( $ERRAND_CACHES ), and the build directories errand gives
            ( build/<env>/ )
  builds/   errand's records of what it set up ( records/, the build logs ), and the images of
            the virtual machines it boots ( windows/ )
  state/    errand's bookkeeping: what the project declares, what was pushed where, the runs
            errand makes for itself ( a listing, a shell )
```

`runs/` is for you to read; `state/` is not. Delete `runs/` and you have deleted the records, nothing
else.

The queue of the machine is elsewhere, outside any project: see [Sharing a machine](./machine).

## Where the tree goes

It follows errand's store here: `errand.local_store = errand.Store( "/Volumes/Data/errand" )` puts it on that disk.
`builds_directory` moves the virtual machines' images alone. A file you want in the tree comes there on purpose:
`--pull DIR`, or a `back` zone. Over ssh, [`Ssh( errand_outputs_directory = … )`](./ssh) puts the
other machine's tree on its scratch. See [Configuration](./configuration) and
[Where errand writes](./storage).

## Next

[Let it run: --batch and attach](./detached).
