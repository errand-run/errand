---
status: accepted
date: 2026-12-16
amends: 0044, 0046
---

# Where one's working copies are is said once, and they go with the project

`pyproject.toml` says that `sdot` needs `loom-ffi`; it does not say that the `loom-ffi` one works with is `../loom`. ADR 0054 left it
there: the deduced environment took the published one. Declared environments had `develop = [ "../loom[cuda]" ]` and `Ssh( also = [
"../loom" ] )`, written again in each project and for each machine. Hugo, 16/12/2026, proposed a file where the packages under
development are declared, "pas trop spécifique à python", for the synchronisation and `pip -e` to be done properly.
( `rapports/paquets-en-developpement.view`, `rapports/errandfile.view`. )

## Decision

**`errand.checkout( "./loom" )` says where a working copy is**, in an `errand-conf.py` above the projects that use it ( ADR 0055 ).
**`errand.uses( "loom" )` says that a project needs one**, where none of its own files says it. The first is a fact about one's disk,
the second about the project.

**Every environment errand builds takes the checkouts of what it needs**: the Python packages its declaration, its
`requirements.txt` or its `pyproject.toml` ask for, then what these checkouts need, with the extras asked. They go in the layer's
`develop`, as if it had been written: installed `-e` in the overlay, their own dependencies in the environment ( ADR 0044 ). With a
`uv.lock`, the lock still says the environment, and the checkouts are over it. An environment errand does not build ( `Venv`, a
named `Micromamba` ) and an image are left as they are.

**For the rest, `uses` gives a directory and a variable**: `$ERRAND_CHECKOUT_LOOM`. It is enough for a C++ library, a cargo `path`, data,
and takes no knowledge of a language. A language whose files errand reads could do without `uses` later, as Python does.

**The decision is made where the command is typed**, and written in the stack that goes to the machine: what runs there
reads `develop`, `also` and a `Vars`, which it knew already.

**The copy over there holds the project and the checkouts it takes, all as they were at the launch, and nothing else.** Hugo: "Si on
dit que c'est un projet mais qu'on utilise des fichiers dans des répertoires voisins, il se peut que ça soit disponible dans la
copie, mais pas synchronisé".

- The directories that go with a project have their snapshot, taken with the project's; they were pushed as they were when the
  run's turn came.
- What is pushed of one is what would be as a project: its own `exclude`, its zones, what is built in it stays.
- A place keeps which neighbours it holds. One the next push does not ask for is erased from it, so that a run stops on a file
  that is not there rather than read an old one. The places from before, which did not keep it, are not taken again by a project with
  neighbours.

**A run says which it took**: on the screen, `checkout loom-ffi: ../loom ( 1a2b3c4, changed since )`, and in `result.json`,
`checkouts`, with the commit and whether it had changes. `--no-checkout` takes what is published.

## Consequences

- `develop` and `also` stay, for what is true of one environment. What `develop` names outside the project goes with it without `also`.
- A name in `develop` and in the `pip` list is not fetched any more: it was, and the overlay hid it.
- A checkout that holds the project ( `..` ) is taken here, and not on a machine, which is said: the copy would be in itself.
- A run elsewhere now records the project's commit as well: its copy has no git, and it recorded none.
- Here, a run still reads the working copies themselves: a change made while it runs is seen. That is the next step, the same
  places here as there ( ADR 0046, steps 4, 6 and 7 ).
- An extra asked only by a second package ( `kit` needs `loom-ffi[cuda]`, the project `loom-ffi` ) is followed between checkouts, not from a
  `develop` written by hand.
