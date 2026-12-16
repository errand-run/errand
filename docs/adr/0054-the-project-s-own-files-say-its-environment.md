---
status: accepted
date: 2026-12-16
amends: 0044, 0052
amended-by: 0055
---

# Where nobody declared an environment, the project's own files say it

ADR 0052 let `errand run --on lmo script.py` go to a machine with nothing declared in the project. It ran there with the
machine's own Python: a `pyproject.toml` that says what the project needs was not read. And below a directory that declares
environments, a project got that directory's default, whatever its own files said: in `~/Projects/pyxel-ref`, `jax`, without the
`gmsh` and `meshio` its `pyproject.toml` asks for. Hugo, 16/12/2026: "les attentes d'environnement lues ou bien dans des
fichiers errand-*.py et/ou bien en se basant sur le contenu des dossiers"; and, asked which wins: "Le pyproject.toml le plus
proche gagne". ( `rapports/machines-et-environnements.view`. )

## Decision

**The nearest file, from the directory the command is typed in up to the project's root**, the first of these in a directory:

| file | environment |
|---|---|
| `uv.lock`, with its `pyproject.toml` | `uv sync --frozen` into the store: the lock is its identity ( ADR 0044 ) |
| `environment.yml`, `environment.yaml` | a `Micromamba`: its channels, packages, `pip:` list, variables |
| `pyproject.toml` with a `[project]` name | a `Uv`: its dependencies, resolved by errand |
| `requirements.txt` | a `Uv` with these packages |

A `pyproject.toml` that only configures tools says nothing. The project itself is installed `-e` when it has a
`[build-system]`, in the overlay, as a `develop` package.

**It is an environment to work on the project**: the extras and dependency groups named `dev`, `test` and `tests` are in it.
Otherwise the first `errand run 'tests/**::*'` has no pytest.

**It is named after its directory** ( `pyxel-ref`, and `lmo-pyxel-ref` with `--on lmo` ) **and is the default**, except:

- in a root whose own `errand-*.py` declare environments: nothing is deduced there;
- when the default environment from above installs that project ( it is in its `develop` ): that one was written for it. The
  deduced one is there by its name.
- when the project chooses, in its `pyproject.toml`: `[tool.errand]`, `env = "local"` ( this machine as it is ) or the name of a
  declared environment.

A declared environment of the same name wins. `--env jax` and `--env local` are as before.

**The root does not move.** Below a root that declares, the project is still that root: the runs, the pushes and the other
environments stay where they were. Where no `errand-*.py` is found at all, the root is the file's directory rather than the one
typed in; the user's home is never looked at, nor what is above it.

**Its resolution is written beside the file**, `<directory>/errand-envs.lock`: it belongs to that project, and the lock of a
root only keeps what the root declares.

**errand reads these files itself**, the keys it needs and no more, without starting a Python. What it cannot read ( dynamic
dependencies without a `uv.lock`, an anchor in the YAML ) stops the command, which says to declare the environment, or
`--env local`. It does not go on with another environment than the one the project asks for.

## Not said by these files

What a machine's card needs ( `jax[cuda13]`, `loom[cuda]` ): a declared environment says it. The packages one works on beside
the project: `loom-ffi` comes from PyPI, not from `../loom`. That is the next decision.

## Consequences

- `errand.Uv( project = "sub" )` is the same environment, declared: that directory's `uv.lock` or `pyproject.toml`, with what its tests take.
- A command in a directory with such a file and nothing declared used to run with whatever Python was active; it now builds an
  environment first. `--env local` is the old behaviour.
- Found while trying it: a package locked for another platform ( `colorama ; sys_platform == 'win32'` ) was read as taken out by
  hand, and stopped the second run in any `Uv` environment that had one. It is not any more.
