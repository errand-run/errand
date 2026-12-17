---
status: accepted
date: 2026-12-03
amends: 0038, 0046
---

# What a run leaves in the copy goes into its record

A push refuses to replace or remove a file errand did not write ( ADR 0038 ). A run that writes beside its sources, over
there, leaves such a file, and from then on every push of the project to that machine stops, for every session, until Hugo
says `--force` or `--keep-remote`. It happened twice:

- 2026-11-30: binaries and pickles left in the copies on node14 and lmo.
- 2026-12-03: an sdot experiment launched without `-o` found no `$ERRAND_OUT_DIR`, fell back to `"."`, and left
  `child_*.txt`, `w_*.npy` and `rows.json` at the root of `lmo:/home/leclerc/Projects-rsync`. The guide itself shows that
  fallback: `os.environ.get( "ERRAND_OUT_DIR", "out" )`.

Hugo's idea: make parts of the copy read-only.

## Decision

Three parts, one for each way the incident can be stopped. Accepted by Hugo on 2026-12-03, every point as proposed, on the page
`rapports/copie-en-lecture-seule.view`.

**1. Every run is told where it writes.** `$ERRAND_OUT_DIR` is set for every run, to the run's directory, which exists anyway
( its record: `steps.jsonl`, its output ). `-o` keeps its meaning for the terminal and the page ( the files are the run's
results, shown as such ); what a run writes there comes back with its record in any case. A script then never needs a
fallback, and the guide's example loses its `"out"`. ( Amends the guide's "Without `-o`, the variable is not set". )

**2. At the end of a run, errand looks at the copy, and takes what the run left into its record.** The agent that holds the
run, when it ends ( PASS, FAIL or stopped ):

- stats the copy's directories, not its files ( the outputs, the zones, the excluded directories and `__pycache__` left out );
- for a directory whose date is after the run's start, lists it, and compares its names with the copy's manifest;
- a name the manifest does not hold, and that is not in a zone, was made by somebody during the run: it is **moved** into
  `left/` of the run's record, at its path in the project ( `left/child_0.txt`, `left/sub/w_3.npy` ), and comes back here with
  the record.

The run's result names them, the terminal says it under the run ( `left 7 files in the copy: moved to its record` ), and the
run ends **WARN** ( its own code kept; nothing is lost ). The next push finds nothing that is not errand's.

When other runs of the same copy were running meanwhile, what appeared cannot be told apart: the move waits for the last of
them to end, goes into that one's record, and each of the others names the files and where they went.

**3. Where errand can mount, the copy is read-only for the run** ( ADR 0046's versions ): a write beside the sources fails at
once, with `EROFS`, where it was made. Part 2 still runs there, and finds nothing. Read-only bits on the files and directories
of the copy are **not** used ( below ).

What part 2 does not see: a pushed file changed in place ( its directory's date does not move ). The next push still stops on
it, naming it, as today; part 3 prevents it where it applies.

## Considered options

| | stops the incident | where | cost, limits |
|---|---|---|---|
| **read-only bits** ( `chmod a-w` on the pushed files and directories ) | yes, the write fails | Linux, Mac; **not Windows** ( a directory's read-only attribute does not stop creating a file in it: it needs ACLs ) | the push must make each directory writable to rename into it, then not again: an interrupted push leaves it open; the bits are on the disk, so `errand shell`, services, a person on `ssh lmo`, a tool writing `uv.lock` or `errand-envs.lock` at the root are refused as well; `chmod` undoes them, so they stop a mistake, never a program; a run that writes its results at the end, after hours, **loses them** |
| **cwd = the run's directory** | only for relative paths ( `"."`, `"rows.json"` ) | everywhere | breaks what reads beside its sources by a relative path ( `data/x.npy`, `python exp.py`, `cmake ..` ), and an absolute or `__file__`-based path still writes into the copy |
| **read-only bind in a container** | yes | Apptainer / Singularity runs only | the copy is bound with the home today; ADR 0046 already does this inside the image, by its own mount |
| **ADR 0046's mount** ( a version, read-only, outputs and zones writable ) | yes | Linux ≥ 5.12 with user namespaces ( cinaps, Jean Zay ), lmo through `bwrap` | not Windows, not local runs, not before 0046 is built; loses the results of a run that writes them at the end |
| **detection at the end, and a move into the record** ( part 2 ) | yes: nothing is left to stop a push | everywhere, every OS, local runs ( which say, and do not move ), Slurm nodes on a shared disk | a stat per directory ( at most ~2,800 for `~/Projects`, 36 ms on the Mac, Lustre not measured ); changes in place are not seen; a file another process uses during the run moves |
| **detection that only warns, or FAILs** | no: the next push still stops | everywhere | it names the culprit, but someone still has to clean |

Read-only bits were Hugo's first idea. They protect less than 0046's mount ( not Windows, not against `chmod`, and the push has
to open each directory it writes into ), they hit the people and tools that write over there on purpose, and they arrive at the
same place as the mount where both apply. Where neither applies ( Windows, local runs ) part 2 covers it.

`__pycache__`: under read-only bits or a mount, Python skips writing `.pyc` silently ( imports are slower each time );
ADR 0046 sends them to errand's cache with `PYTHONPYCACHEPREFIX`. pytest's `.pytest_cache` only warns.

## Consequences

- A stray file no longer stops anybody's push: it is in the record of the run that made it, here, where the person who launched
  it sees it. The incident of 2026-12-03 ends as a WARN run with `left/child_*.txt`, `left/w_*.npy`, `left/rows.json`.
- A script that writes its results beside itself still gets them back, in `left/`.
- A run that relies on leaving a file for the next run in the copy ( a hand-made cache ) loses it after each run: it belongs in a
  `cache` zone ( or a `.errand` holding `cache` ), and the WARN says so.
- The 2026-11-30 binaries ( a build in place ) would go to `left/` too: a build belongs in the build directory.

## Steps

1. `$ERRAND_OUT_DIR` for every run; the guide and the skill without a fallback.
2. The walk at the end of a run, in the agent ( `internal/agent/job.go`, in `end()` beside `filesync.RanIn`, which dates `.errand-copy.ran` so the next push walks the copy again; before `exit` is written ),
   the move into `left/`, the WARN; runs that overlap; local runs: said, not moved.
3. `errand check` names the files a run left and could not move ( a run killed with its agent ).
4. With ADR 0046 step 3: the version read-only.

## Done, 2026-12-03: steps 1 and 2

- `$ERRAND_OUT_DIR` is set for every run ( `internal/agent/job.go` ); the guide ( `output.md`, `protocol.md`, `running.md`,
  `start.md`, `runners/scripts.md` ) and the example `06-mpi` no longer tie it to `-o`, nor show a fallback.
- `internal/filesync/left.go`: a push keeps its selection in the copy ( `.errand-copy.sel` ), so that any agent can tell
  zones and excludes, a batch node's or a container's included; a run says itself in the copy while it lasts
  ( `.errand-copy.runs/<id>`, and `since`, when the first of a stretch of overlapping runs began ); at its end, under the
  copy's lock, the directories errand wrote whose date moved are listed against the manifest, and what is not errand's and
  was changed ( ctime, so a `cp -p` counts ) since the stretch began is moved into the record's `left/` by the last run, or
  only said by the others ( `left_held` ). A run's file whose agent ended it ( `exit` in its record ) or that is 30 days old
  is nobody's.
- `internal/agent/left.go`: what is said on the run's errors, `left` in `result.json`, PASS made WARN with its reason.
  WARN is drawn yellow on the terminal, `warn` on the page, listed apart in the summary, and counts as passed where the page
  keeps the last run that passed.
- Tests: `TestWhatARunLeavesGoesIntoItsRecord` ( e2e, fails without the move ), `TestLeaveCopyWaitsForTheLastRun`,
  `TestLeaveCopyLeavesAProjectAlone`; `TestWhatARunLeavesStopsTheNextPush` now changes a pushed file in place, the case
  that still stops a push.

Not done: local runs ( the project's own tree has no manifest: nothing is said ); step 3 ( `errand check` and what could not
be moved ); step 4 ( with ADR 0046 ). Not tried on a real machine, nor its cost on Lustre.

## Amended by ADR 0046, 2026-12-05

ADR 0046 gives every run a **place** of its own: a real copy of the sources of its launch, pushed to directly, writable,
as here. The copy is no longer a run's directory, so:

- part 3 ( the version read-only, step 4 ) is dropped: a run may write beside its sources;
- part 2 becomes the comparison of a run's place with its launch ( ADR 0046 step 4 ): what the run created, changed or
  removed is known exactly, even with runs in parallel. It comes back here at the same path when the file here did not
  change since the launch; otherwise it stays in `left/` and errand offers a merge. No WARN.
- `$ERRAND_OUT_DIR` for every run ( part 1 ) stays.

ADR 0046 step 4 is built ( 2026-12-17 ): part 2 as done on 2026-12-03 only serves a Windows, whose copy is no place.
