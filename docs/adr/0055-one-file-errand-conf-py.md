---
status: accepted
date: 2026-12-16
amends: 0031, 0052, 0054
---

# One file, `errand-conf.py`, and an instruction that says "this is a project"

What is declared was in as many files as there were things to say: `errand-vars.py` first, then `errand-project.py`,
`errand-envs.py` and any other `errand-*.py` by order of name, and `errand-machines.py`, read from above by a rule of its own ( ADR
0052 ). The packages one works on were about to bring one more. Hugo, 16/12/2026: "on accumule les noms spécifiques avec des règles
spécifiques", then: "Je suis gêné […] par le fait qu'il soit nécessaire de retenir plusieurs noms de fichiers. Si on unifiait tout
avec un seul fichier […], il faudrait « juste » dire avec une instruction que c'est un projet quand c'est un projet."
( `rapports/un-seul-fichier-errand.view`, `rapports/errandfile.view`. )

## Decision

**A directory has one file, `errand-conf.py`, and it speaks for all that is under it.** For a project, they are read in this
order, and the nearest, which speaks last, wins:

1. the user's: `~/.errand/errand-conf.py` ( `$ERRAND_CONFIG_DIR` in place of `~/.errand` );
2. one in each directory above the project, the farthest first;
3. the project's own.

Each may say anything: machines, environments, values, runners. What it wants in several pieces, it imports
( `from .helpers import X` ), under the names it likes; these files are part of what a kept document was made from.

Not `errand.py`: next to a script, it would be what `import errand` finds. Not a hidden name: one does not find it. Not
`~/errand-conf.py`: "irait polluer le home".

**`errand.project( … )` says that the directory is a project.** It carries what is true of that directory alone: `default_env`,
`default_run`, and the settings of the former `errand.configure`. Read from a project below, it says nothing. **A `uv.lock`, an
`environment.yml` or a `pyproject.toml` with a `[project]` says it too.** The root is the nearest such directory. So below
`~/Projects`, a directory with a `pyproject.toml` is now its own project, with its own runs and its own copy on another machine;
ADR 0054 kept the root above it.

The call is at the start of a line of `errand-conf.py` itself: the root is found by reading the text, without a Python. A call
made from an imported file is refused, with the reason.

**What is declared above is there by its name**, and is never a project's default: the default is its `default_env`, else the first
environment of its own file, else what its own files say ( ADR 0054 ). An environment declared above that names files of its
directory ( a recipe, an image, a `requirements.txt`, `{root}` ) is only run from there, since a run does not bring them. Tags
choose among the project's own environments when it has some.

**A run reads no declaration.** The values ( `errand.value`, `errand.need` ) were read again by each run, from the files in its
copy: those of above and of the user are not in it. The command gives them, as data: `$ERRAND_VALUES`.

**The former names are not read, and errand stops on them**, listing the files and what to do. Reading both would have made two
sets of rules, and ignoring them silently, runs in the wrong environment. `errand.configure`, `errand.default_env = …` and
`errand.default_run = …` say what replaces them.

## Consequences

- ADR 0052: `errand-machines.py` becomes the user's `errand-conf.py`; the rest of it stands. ADR 0054: the exception for a default
  environment that installs the project ( `develop` ) is gone, as there is no default from above any more.
- `errand init` writes one file, to commit. It says nothing to git: what is the user's is not in the tree.
- A project that had `~/Projects` as its root and now has its own keeps its former runs under the key of `~/Projects`.
- The packages' providers run after the files above the project and before its own, so that they read the user's values.
- `errand-envs.lock` keeps its name: errand writes it, nobody has to remember it.
