# Using errand from a coding agent

A coding agent ( Claude Code, or any other that runs commands ) that launches computations spends much
of its time on things errand already does: finding the machine, activating the environment, watching a
job, remembering where the result went. Through errand it does not:

- **Fewer tokens.** The machines and the needs are declared once, in files the agent reads: no
  rediscovering them in each session, and no long transcript of ssh, sbatch and polling.
- **Nothing to repeat.** What you told one session about your machines is in your file for the next.
- **Fewer mistakes.** A run waits its turn instead of starting on top of another, a push never
  overwrites a file that changed over there, a lost connection leaves the run going.
- **Less doubt.** Every run leaves a record: the command, the machine, the commit, the duration, the
  output, the results. "Did it pass?" is answered by `result.json`, not by memory.

## What to tell it

In the instructions the agent reads ( `CLAUDE.md`, `AGENTS.md`, a skill ), a few lines do:

```markdown
Run anything that may last more than about a minute through errand, this machine's included.

- `errand envs` shows the environments of the project, `errand status` what runs, everywhere.
- Launch with `errand run --env NAME --cpus N --ram 8G script.py`, in the background, without `--batch`:
  the command ends with the run, with its exit code. Declare what it needs.
- Write results under `$ERRAND_OUT_DIR`, or with `errand.result`; read the run's `result.json` before
  saying it passed.
- After an interruption, look in `errand status` before launching again.
```

## What the agent finds there

**The environments and machines** are the ones you declared: `errand envs`, `errand envs --json`.

**A record per run.** `errand runs path <path>/latest` is its directory: `result.json` ( status,
duration, memory, results, commit ), `output.txt`, `stderr.txt`, `steps.jsonl`; `summary.json`, beside,
has one row per run of the same command. → [Results and records](./output)

**Progress and figures** the script says with [`errand.step` and `errand.view`](./steps) are on the
run's page, `errand web`, which you can watch while the agent works.

**A quick check** need not leave a record: `errand run --scratch …` removes the run's directory once
over, when nothing but what it printed is in it.

**Its own results, kept.** `@errand.memo` keeps what a computation returned, by its arguments, so that
a second session does not compute it again. → [Caches](./caching)

## What it must not do by itself

A push that would remove or replace a file over there that errand did not write stops and names them.
`--force` and `--keep-remote` answer it: leave that to you. errand removes nothing you might want:
`errand caches` proposes, you decide.
