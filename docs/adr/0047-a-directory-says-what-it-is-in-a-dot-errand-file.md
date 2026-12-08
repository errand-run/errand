---
status: proposed
date: 2026-12-03
amends: 0012, 0038
---

# A directory says what it is, in a `.errand` file

Everything that qualifies a directory of a project was said at the project's root, in `errand.configure`: `exclude`, and
the zones ( `cache`, `back`, `build` ). Cleaning `~/Projects` on 2026-12-03 showed what that costs: CAD files, renders and
the old errand ( 2 GB of `.blend` in `studio-rendu` alone ) went to every machine at every push, because nothing near them
said they should not, and a directory moved elsewhere lost what the root said of it. A subdirectory could only speak for
itself by holding an `errand-*.py`, which makes it a project of its own.

Hugo, asked for the form: "Je préfère `.errand`. `errand-dir.py` serait vu un cas particulier dans la hiérarchie des
dossiers. De surcroît, c'est mieux de ne pas trop dépendre de python." ( `rapports/menage-projects.view`, 2026-12-03 )

## Decision

**A file `.errand` in a directory qualifies that directory, and all below it, within the project above it.** It is data,
read by errand itself, not Python: it makes no root ( `errand-*.py` alone does ), and needs no interpreter.

**One word, alone on its line**, comments after `#`, blank lines ignored:

| word | the directory is | as if the root said |
|---|---|---|
| `local` | kept on this machine: never pushed, not walked for entries | `exclude = [ "/DIR" ]` |
| `cache` | a cache zone ( ADR 0012 ) | `zones = { "/DIR": "cache" }` |
| `back` | brought back after a run | `zones = { "/DIR": "back" }` |
| `build` | built there, not pushed | `zones = { "/DIR": "build" }` |

A word errand does not know, or two words, stop the command and name the file and the line: a typo must not send 2 GB
everywhere.

**Read at every command**, after the declarations, in a project ( a root that holds an `errand-*.py`: a directory nobody
declared anything about may be `$HOME`, which is not walked ): errand walks the project's directories ( not their files ) for `.errand`,
and does not go into what is excluded already, a `local` directory, `.git`, `__pycache__`, `node_modules`, `.venv` or the
outputs. On `~/Projects` the walk takes about 30 ms. The declarations' cached document does not hold them, so a `.errand`
added or removed counts at once.

**What the root says wins nothing over a `.errand`, nor the reverse**: the root naming the same directory as another kind of
zone stops the command, naming both.

**At the root of the project being read, a `.errand` is ignored**: it qualifies its directory for the project above it ( a
`.errand` in `~/Projects/loom` keeps loom here when `~/Projects` pushes, and says nothing when loom, which has its own
`errand-envs.py`, is the project ). The root's own settings stay in `errand.configure`.

## Considered options

- **`errand-dir.py`**, Python as the rest of the declarations ( ADR 0031 ): a special case among `errand-*.py` files, which
  make roots, and Python asked for a few words.
- **Patterns in the file** ( `local *.blend` ): not needed yet; the grammar leaves room for them after the word.
- **Everything at the root**, as before: a directory does not carry what it is.

## Consequences

`studio-rendu/.errand` holding `local` keeps 2 GB here, wherever that directory goes. `errand envs` and every push read it.
A `.errand` file of a pushed directory is pushed with it, so the copy there says the same.

## Steps

1. `internal/project/marks.go`: the walk, the grammar, the merge into the document's `exclude` and zones, at every load.
2. The guide's configuration page, the skill.
