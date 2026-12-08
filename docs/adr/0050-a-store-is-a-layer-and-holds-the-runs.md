---
status: accepted
date: 2026-12-08
amends: 0035, 0039, 0044, 0046
---

# A store is a layer, and holds the runs

ADR 0046 gave each machine one store, named by `Ssh( store = … )`. Hugo, two days later: "Pour Ssh, on a la possibilité de
donner des chemins pour les données d'errand [...]. Mais en fait, il faudrait pouvoir le faire pour chaque place, y compris
pour l'ordinateur depuis lequel on lance les runs." The machine one launches from has no `Ssh` layer, so its store could
only be moved by a variable of the environment ( `ERRAND_CACHE_DIR` ), which no `errand-*.py` shows.

Two more points came with it. The runs were in the sources: `~/Projects/errand-outputs/` held 28 GB ( 18 GB of runs in
3,584 directories, 8.4 GB of memos and copies of data, 1.7 GB of snapshots ), in every backup and every search of the code,
while "en pratique, les dossiers sont très difficiles à suivre à la main. Personnellement j'utilise uniquement l'interface
web pour parcourir les résultats." And a store was one directory, while machines offer several disks of different kinds:
lmo's `/` is a 238 GB SSD and its `/data`, where the store is, a 7.3 TB hard disk, so every `import` of an environment
reads thousands of small files from the hard disk.

A design grill settled the points below ( `rapports/stores-runs-zones.view`, `-2.view`, `-3.view`, then
`stores-retenu.view`, 2026-12-08 ).

## Decision

### The store is a layer

**`errand.Store( first, *more, **qualities )` is a layer.** Each argument is an `errand.StoreDir( path, fast =, purged =,
max = )`; a string alone is a `StoreDir` with no quality, and qualities given to `Store` are those of its first directory.
Like every layer, it is a noun read "what follows is run with this", not a verb ( Hugo first wrote `SetStore` ).

- **It applies to the machine the layers before it reach.** With no layer before it, that is the machine one launches
  from. After an `Ssh`, the machine of that ssh; the nodes of a `Slurm` placed after it must see the same paths.
- A machine reached with no `Store` layer keeps its store in `~/.cache/errand`. There is no default for the other machines:
  "Les autres machines auront forcément un store à eux compliqué. On ne peut pas proposer un défaut pour toutes les machines."
- **`errand.local_store`** is the store here: it holds what belongs to no environment ( the runs that come back, the
  snapshots, what `errand web` serves ) and what local environments build. Unsaid, `~/.cache/errand`.
- **Paths are read on the machine**: `$USER`, `$WORK`, `~` are what they are for that account there. A project shared by
  several people writes `/workdir2/$USER/errand`; what differs further goes into an `errand-$login.py`.
- Two environments, or two projects, that give one machine two stores: errand warns at the launch. Nothing is kept
  outside the `errand-*.py`: Hugo is "contre une config cachée, non visible depuis les `errand-*.py`".
- `Ssh( store = … )` goes. A declaration that still has it is refused by a message that names the layer to write.

A machine declared apart from the layers ( `errand.Machine( name, … )` ) was considered and dropped: two clusters may each
have a `node42`, and the machine one launches from had still no declaration. In a stack, a machine is named by the way to
reach it.

### What stays in the home

**The program, the agent and its queue, and the records of runs in progress stay in `~/.cache/errand`, whatever the
stores declared.** The agent owns the jobs of its machine ( ADR 0035 ): were it in the store, two projects declaring two
stores for lmo would have two agents and two queues, whose runs would not see each other. Everything heavy goes into the
store: environments and images, places and their builds, copies of data, the tools' caches, and the runs. This amends
ADR 0046, which put the program and the agents in the store.

### The runs leave the sources

**Everything `errand-outputs/` held goes into the local store, by project**: the runs, the snapshots, the libraries'
caches and the builds here. Nothing of errand's stays in the tree of the sources. ( The memos are a cache zone,
`errand-cache/`, shared between machines: they follow in step 4. )

- **Nothing is moved**: "je préfère qu'on n'encombre pas les sources avec des problèmes liés à l'historique d'errand. Il y a
  très peu d'utilisateurs et repartir de 0 n'est pas un problème." The old `errand-outputs/` stays where it is.
- The runs are browsed with `errand web`. A script or an agent finds them by `errand runs path [WHAT]`. A project's
  directory in a store is named by its root from the home, its directories joined by `--` ( `Projects--errand` ), and
  holds a file `root` that leads back to it. Files wanted in the tree come by `--pull DIR` or a `back` zone, on purpose.
- A run elsewhere comes back whole, into the local store. Keeping its large files there and fetching them on demand would
  lose them with a machine gone or purged.
- `configure( outputs_directory = … )` goes.

### The directories of a store and their qualities

Three flags, which combine ( Jean Zay's `$SCRATCH` is `fast` and `purged` ):

| flag | says | errand puts there |
|---|---|---|
| `fast` | read quickly | environments, images, places and their builds, `often` caches; the rest preferably elsewhere |
| `purged` | the system may remove from it | only what errand can make again: never a run, a memo, a copy whose source may go |
| `max` | what errand allows itself there | once reached, the next directory that fits, and errand says so |

With no directory of the quality wanted, errand takes one that exists: a store of one directory always works. A `big`
flag was dropped: it only said "not `fast`".

**A request for a cache says only whether it is read often**: `errand.cache_dir( …, often = True )`,
`errand.local_path( …, often = True )`, the word `cache often` in a `.errand` file. It never names a directory, which keeps
a project the same from one machine to the next. Later, errand counts the reads it serves, and `errand caches` proposes to
move what is read often.

## Consequences

The store of every machine, the launching one included, is written in the `errand-*.py`, where Hugo reads it. The tree
of the sources holds only sources. A script that read `errand-outputs/runs/…/summary.json` asks errand for the path.

What is in the old `errand-outputs/`, in the old `~/.cache/errand` of the machines and in the stores of ADR 0046 stays
until Hugo removes it.

## Steps

1. This ADR.
2. The `Store` layer with one directory, folded into the `Ssh` before it; `errand.local_store`; what `errand-outputs/`
   held ( runs, snapshots, the libraries' caches and builds here, the records of what was set up ) in the local store,
   `projects/<key>/`; `errand runs path`; `Ssh( store = … )` and `outputs_directory` refused; `errand-envs.py` rewritten
   ( done 2026-12-08 ). Over there, the `Store` still holds errand's program and agent as ADR 0046 had it, and here
   `local_store` holds the projects' outputs only: the split below comes with step 4.
3. The trial of the places on lmo, cinaps and Jean Zay ( ADR 0046 ), which covers step 2.
4. The program, the agent and its queue in the home whatever the store; local environments in `local_store`; several
   `StoreDir`, their qualities, `often`. The memo zone ( `errand-cache/`, ADR 0013 ), a cache zone shared between
   machines, stays in the tree until then.
5. The reads counted, and moves proposed.
