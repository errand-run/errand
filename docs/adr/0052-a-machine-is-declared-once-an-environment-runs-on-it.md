---
status: accepted
date: 2026-12-16
amends: 0031
amended-by: 0055
---

# A machine is declared once, and an environment runs on it

Where work runs and what runs there were one thing: every project wrote `[ Ssh, Store, … ] + [ Micromamba, … ]` as the
environment `lmo-torch`, again for each project and each machine. `~/Projects/errand-envs.py` is 302 lines of that product, and
loom, otrec and sdot-ffi, which have a file of their own, cannot see the machines it declares: errand stops at the first
directory that holds an `errand-*.py`. Hugo, 16/12/2026: "il n'y a pas de façon de dire « lance dans tel env sur telle machine »
parce que les deux sont mélangés", and "on aimerait bien ne pas avoir à écrire des `errand-envs.py` pour chaque projet,
notamment pour décrire les machines disponibles". (`rapports/tout-par-errand.view`, `tout-par-errand-retenu.view`.)

## Decision

**A machine is the layers that reach it**, the first an `Ssh`; a `Store`, a `Slurm`, a `Module` may follow. What runs there
( `Micromamba`, `Uv`, `Venv`, an image ) is an environment's, and a machine refuses it.

```python
# ~/.config/errand/errand-machines.py
import errand
errand.machines[ "lmo" ] = [ errand.Ssh( host = "lmo" ), errand.Store( "/data/errand" ) ]
errand.machines[ "jz" ]  = [ errand.Ssh( host = "jean-zay", jump = "…" ), errand.Store( "$WORK/errand" ), errand.Slurm( … ) ]
```

**`errand-machines.py` is read from the user's directory and from every directory above the project's root**, the farthest
first: the nearest says last, and wins for a name. The user's directory is `$ERRAND_CONFIG_DIR`, else
`$XDG_CONFIG_HOME/errand`, else `~/.config/errand`. Only that file is read from above: an `errand-envs.py` up there is not
merged into the project below it, which would bring its environments, its `default_env` and its `exclude` into projects that never
asked. The root's own `errand-machines.py` is a project file, read right after `errand-vars.py` and before the others, which can
build on it: `[ *errand.machines[ "lmo" ], errand.Micromamba( … ) ]`.

**`errand-machines.py` alone does not make a project.** `~/Projects/errand-machines.py` must not turn `~/Projects` into the root of
every directory under it that has no file of its own: the root is still the nearest directory with another `errand-*.py`, and
what is below keeps the identity, the runs and the push it had.

**`--on MACHINE[,MACHINE]` puts an environment on a machine**, for `run`, `setup`, `envs` and the verbs that choose
environments the way `run` does ( `--grid=,` for several machines, as for `--env` ):

| said | the environment run |
|---|---|
| `--env torch --on lmo` | `lmo-torch`: the machine's layers, then the environment's |
| `--on lmo` | the project's default environment there ( `lmo-jax` ); `lmo` itself if it declares none |
| `--env local --on lmo` | `lmo`: that machine as it is |
| `--on lmo -t gpu` | every environment of the project that does not say where it runs and fits `gpu`, there |

The composed environment is named `<machine>-<env>`, as projects have always named them, so records, builds and stores stay
where an explicit `lmo-torch` would have put them. **One the project declared under that name wins**: it is the one it wrote for
that pair, and a project can move from the explicit product to `--on` one environment at a time. An environment that already
starts with an `Ssh` is not put somewhere else: `--on` says so. `prepare` gets the machine's layers too. An environment's
tags, `tools` and `needs` are kept; a Windows in it is folded with the machine as its `via`, as in an explicit stack.

**Where no project file is, `--on` still works**: the command reads the user's and the directories' machines and runs in the
directory typed in, as `local` does, the machine in front. Nothing is read otherwise: a command that does not ask for a machine
starts no Python in a directory that declares nothing.

## Consequences

- A project that is only code needs no `errand-*.py` to run on lmo: `errand run --on lmo script.py`.
- `errand envs` lists the machines, `errand envs --on lmo` what is on it.
- The kept document of a project ( `state/declared.json` ) holds the machines and the files they came from, by their whole
  path: a machines file that changes, or appears above, makes it again. It is version 7.
- The migration of `~/.config/errand` into `main/` ( instances ) leaves `errand-machines.py` where it is: it is the user's, for
  every instance.
- An environment deduced from the project's files ( `uv.lock`, `pyproject.toml` ): ADR 0054. Not done: `--on` for `serve`, `shell`,
  `python` and `build-dir`, which keep reading a name.
