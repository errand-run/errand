---
status: accepted
date: 2026-12-16
amends: 0023
---

# A scratch run leaves no directory when nothing came of it

A directory per run is the right record for a computation that counts. For a check of a second it is noise: on
`~/Projects` alone, 1,951 runs and 6.1 GB. Hugo, 16/12/2026: "est-ce qu'on pourrait trouver un flag pour dire qu'on peut
effacer le dossier du run si rien d'autre que les sorties standard (et `launch.json`) n'y a été mis ?" (`rapports/tout-par-errand-retenu.view`.)

## Decision

**`errand run --scratch`** removes each run's directory once the command is over, **if nothing is in it but what the run
printed**: `stdout.txt`, `stderr.txt`, `output.txt`, `launch.json`, and what errand writes of every run, `result.json` with no
result, no entry, no file left in the copy and nothing asked again; an empty journal of steps. Anything else keeps it: a file in
`$ERRAND_OUT_DIR`, a result, a curve, a view. The flag is the person's, per command: nothing is removed that was not asked for,
and runs made before are never touched.

- **The code is the run's.** The directory goes after the command's code is read from it: a failing scratch run still ends the
  command with 1 and shows its output, in the terminal where it was printed. What is lost is reading it again in `errand web`.
- **A run on another machine goes there too**: its directory over there is removed by that machine's agent, as `errand web`'s
  "remove" does. The directory before it is the person's: nothing that is not a run's.
- **What stood beside is made again**: the siblings' `summary.json`, `latest`, and the directories it leaves empty.
- **`--batch` refuses it**: nobody follows a detached run to see that nothing came of it. `list` and the verbs that are not `run`
  do not take it.
- **Not done**: a setting that makes it the default of a project, and a rolling window of the last runs of a target. The flag
  asks for the first case once; the second would remove what nobody asked to.

## Consequences

`errand run --scratch -n check python quick.py` leaves a record only when it computed something. Sessions that check a result
for a second ( the `errand` skill: "a check of a few seconds" ) use it, and a run that matters is launched without it.
The removal of a run's directory is one function, `runinfo.RemoveLeaf`, for the agent's `runs_remove` and this.
