# Automatic installations

An environment is installed where it runs, from what it declares, and kept current: nothing to do by
hand on the other machine, not even installing errand ( it brings itself ). The first command that needs a conda env, a venv or an image builds it there; the next one
after a change to its declaration updates it.

```bash
errand envs             # what is declared, and what state it is in
errand setup            # build or update now, and nothing else
errand setup gpu bench     # those two
errand setup --force    # from scratch
errand setup --dry-run  # say what it would run, and run nothing
errand run --no-setup …  # skip the check for this command
```

Before a command, errand compares what the environment declares ( its modules, the files of the
project they read ) with what it last built there, and builds anew when they differ. You do not have to
act on `stale` or `not built` in `errand envs`: the next command that needs the environment builds it
first, and `errand shell` does too.

## What errand builds is never updated in place

An environment is resolved once on each machine, kept there ( in the project's `errand-envs.lock` with
`errand.project( lock = True )`, or named by the project's `uv.lock` ), built in errand's store, and
**never changed once built**. A changed declaration makes another environment; nothing is half updated,
and a change by hand stops the run, saying what to declare
( [ADR 0044](https://github.com/errand-run/errand/blob/main/docs/adr/0044-what-a-layer-builds-is-named-by-what-defines-it.md) ).
To take newer versions of what did not change, `errand setup --update`. An interpreter of yours is never
built nor changed.

## When a build fails

A failed build stops the command, and is tried again by the next one, changed or not. An environment is
built in a directory of its own: one that fails is removed, and the one in use stays.

## What stays on the other machine

The push to another machine removes there what errand wrote and the project no longer has. A file
errand did not write is never removed: a push that would lose one stops before doing anything, and names
it ( [The copy follows the project, carefully](./sync#the-copy-follows-the-project-carefully) ). Keep
what you put there by hand outside the project's copy, or declare it as a [zone](./sync#zones).

## When something breaks

`-v` prints, before the output, the command line a run starts where it runs: the target, with what
is put around it ( the environment's activation, the image, the MPI launcher ). A push to another
machine also lists what it removed there.

```bash
errand -v run --env train --on lmo ./solve
```

A build says each command it runs ( `$ …` ) as it goes. One that fails names the file that holds its
whole output, with its last lines. `errand setup --dry-run` says what a build would run, without running
it. To look around by hand, `errand shell --env train --on lmo` opens a shell in the same place.
→ [Running a command](./running#a-shell-in-an-environment-errand-shell)

## Next

[Choosing among environments (tags)](./tags), for projects with many environments.
