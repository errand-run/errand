# Automatic installations

An environment is installed where it runs, from what it declares, and kept current: nothing to do by
hand on the other machine, not even installing errand ( it brings itself ). The first command that needs a conda env, a venv or an image builds it there; the next one
after a change to its declaration updates it.

```bash
errand envs             # what is declared, and what state it is in
errand setup            # build or update now, and nothing else
errand setup gpu cluster   # those two
errand setup --force    # from scratch
errand setup --dry-run  # say what it would run, and run nothing
errand run --no-setup …  # skip the check for this command
```

A layer says what it is made from: a Python version, channels, a `requirements.txt`, a `.def` or a
`Dockerfile`, a pip list. Before a command, errand compares a fingerprint of that with what it last
built, and brings the environment up to date when they differ: a new pip package, an edited recipe,
a changed requirements file.

You do not have to act on `stale` or `not built` in `errand envs`. The next command that needs the
environment builds it first, and `errand shell` does too.

## An environment of errand's is never updated

A [`Micromamba`](./layers/micromamba) layer that declares its contents, and every [`Uv`](./layers/venv) layer, is
resolved once on each machine, kept there ( in the project's `errand-envs.lock` with `errand.project( lock = True )`, or named by the
project's `uv.lock` ), built in
errand's store on the machine, and **never changed once built**. A changed declaration makes another environment;
nothing is half updated, and a change by hand stops the run, saying what to declare
( [ADR 0044](https://github.com/errand-run/errand/blob/main/docs/adr/0044-what-a-layer-builds-is-named-by-what-defines-it.md) ). A conda environment that is only named,
or a `Venv`, is yours: errand never builds it. What follows is about images.

## An image errand builds is never adopted

An image built from a recipe is errand's. One that is there and that errand has no record of having built is built
again, aside: the one there is kept as `<image>.prev`. Only an image errand built, then changed outside errand while its
recipe did not, is kept as it is, and said; `errand setup --force` rebuilds it. An environment somebody works in is
never damaged by a declaration read for the first time: one errand does not build is not touched.

## What errand remembers

A record lives on the machine that holds what was built, in the project's `builds/records/` ( in errand's store here, in the copy's `errand-outputs/` over there ):
one `.json` per artefact, with the output of the last attempt beside it ( `.log` ). Both are
rewritten each time; there is no history. The record holds the fingerprint of the declaration and a
stamp of the result: an image's date and size, a Docker image's id. A stamp that no longer matches
says the artefact was changed behind errand's back.

## When a build fails

A failed build stops the command, and is tried again by the next one, changed or not.

**An image is built aside**, as `<image>.new`: the existing one stays whole, and
`errand run --no-setup` can still use it. It is replaced once the new one is complete, and kept as
`<image>.prev` until the next build. An environment of errand's is built in a directory of its own:
one that fails is removed, and the one in use stays.

## What stays on the other machine

The push to another machine removes there what errand wrote and the project no longer has. What a
layer builds in the project ( an image with its `.new`, `.prev` and `.part` ) is excluded by its exact
path, for every environment of the project. A file errand did not write is never removed: a push that
would lose one stops before doing anything, and names it
( [The copy follows the project, carefully](./sync#the-copy-follows-the-project-carefully) ). Keep
what you put there by hand outside the project's copy, or declare it as a [zone](./sync#zones).

## Where an image gets built

An image is built **where it is used**. With an `Ssh` layer in front, the recipe — a file here — is
copied over, and `apptainer build` runs on that host, with `fakeroot` and `scratch` as declared:

```python
Apptainer( image = "containers/cuda.sif", recipe = "containers/cuda.def",
           fakeroot = True, scratch = "/scratch/me/apptainer" )
```

`fakeroot` builds without root on a host that allows it. `scratch` is a directory with room:
apptainer unpacks whole layers, and the default `/tmp` is where a build dies halfway, out of space,
on a shared machine. For a host without internet, see
[`build_on`](./layers/containers#a-cluster-without-internet).

This is also why [errand has no dependencies](./installing): it has to work before any environment
exists.

## When something breaks

`-v` prints, before the output, the command line a run starts where it runs: the target, with what
its layers put around it ( the environment's activation, the container, the MPI launcher ). A push to
another machine also lists what it removed there.

```bash
errand -v run --env lmo ./solve
```

A build says each command it runs ( `$ …` ) as it goes. One that fails names the file that holds
its whole output, in its record ( `builds/records/<artefact>.log`, on the machine that
built it ), with its last lines. `errand setup --dry-run` says what a build would run, without
running it.

To look around by hand, `errand shell --env lmo` opens a shell in the same place, through the same
layers. → [Running a command](./running#a-shell-in-an-environment-errand-shell)

## Next

[Choosing among environments (tags)](./tags), for projects with many environments.
