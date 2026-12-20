---
status: accepted
date: 2026-12-05
amends: 0006, 0039, 0048
amended-by: 0056
---

# A run sees the files of its launch

A run waits its turn in the machine's queue. Meanwhile another launch of the same project pushes, and the copy the waiting
run will read has changed under it: it starts with sources it was not launched with, or, worse, with half of each. Its
`result.json` names a commit and a set of parameters that are not what it ran. A build it shares with the other launch is
rebuilt under it. Hugo, on raising it: "ça fait longtemps que je voulais qu'on parle de ce sujet. C'est un sujet sérieux, à ne
pas prendre à la légère."

Two runs that write beside their sources in parallel cannot be told apart either: "regarder ce qui a changé à la fin peut
confondre les 2 runs". And "Run it there as if it were here" was not true: here, a run may write into its sources.

A design grill settled the points below (`rapports/arbre-d-un-run.view`, `versions-d-un-run.view`, `versions-tour3.view`,
`versions-prototype.view`, `versions-etape1.view`, then `comme-si-c-etait-ici.view`, `chemins-qui-changent.view`,
`emplacements-copies.view` and `emplacements-retenu-2.view`, 2026-12-03 to 2026-12-05).

## Decision

**The aim.** A run sees the files pushed at its launch, even when it waits and other launches push meanwhile, and may write
beside them as it would here. What is shared on purpose stays shared and live: `errand-outputs`, the cache zones.

**The path of the sources may change from one run to another.** Hugo, after a round on mounting a version at the copy's path:
"J'ai l'impression qu'on part trop loin, avec trop de contraintes ajoutées. [...] il ne serait pas plus aisé de demander aux
utilisateurs d'accepter que le chemin des sources change en fonction des runs parallèles, et errand fait la logistique ?"
Accepting it removes every mount: no namespace, no `bwrap`, no overlay, and Lustre, Windows and macOS are no exceptions.

**A snapshot at the command.** Hugo: "Si on veut aller jusqu'au bout, il faudrait que ça soit au moment de la commande errand,
en local." When a command has runs that go elsewhere, errand takes the files a push brings as they are when the command is
given. Every push of the command sends that snapshot, never the live tree, whatever the time each run's turn to push comes.
"Dans le fond, on veut juste faire une espèce de rsync local (avec une gestion des tags), ce qu'errand sait très bien faire."

- The snapshots of a project are **tags** in `errand-outputs/state/snapshots/`. A tag holds a copy of the files that changed
  since the tag before, and the list of all its files, saying for each of the others which tag holds it. A command whose
  files are those of the latest tag takes that tag.
- Nothing in a tag is written again once it is made, and nothing is linked to the project's own files.
- A tag goes once no command uses it, it is not the latest, and no tag that stays holds files through it.
- A cache zone is not in it: it is shared and live.

**A place per run.** A run runs in its own **place**: a real copy of the sources of its launch, cloned where the disk can
clone ( xfs, APFS, ReFS ), copied elsewhere ( ext4, Lustre ). The run changes what it likes there, in place included, as here.
Hugo, on hard links read-only where nothing clones: "il faut être cohérent. Si cloner permet de modifier [...], il faut aussi le
permettre pour la copie."

- **No reference copy.** A push goes straight into a free place, and sends only what differs from what that place holds.
  A new place is first filled over there from the most recent one ( a clone, or a copy on the same disk ), then pushed to.
- **Runs of one launch share its place while they wait**: nobody writes in it. When one starts, it gets its own, filled over
  there from the launch's; the last of the launch to start takes the launch's itself. The places of a machine are its running
  runs, and the launches that still have runs waiting. errand says, before going, when a command would pass a known quota of
  inodes ( Jean Zay's `$WORK` ).
- **A freed place is reused** by the next push, and keeps its path: a build in it stays incremental. A free place is kept;
  `errand caches` shows it, `--unused` removes it.
- **What is shared stays live**: `errand-outputs` and the cache zones are symbolic links from the place to errand's zone.
  The build directory is one per place.
- **An image errand builds under a name of the project's** ( `Apptainer( image = "x.sif", recipe = … )` ) is one for all
  the places, in `shared/built/` under the same path ( 2026-12-15 ): it is in no tag, a build takes whatever place is free,
  and left in that place it was looked for in another one ( an image built in place 4, the previous one carried from 3 ).
- **Neighbours.** The project and what it pushes beside it ( `Ssh( also = … )`, `develop` ) are laid out in the place as
  here, from their common ancestor, under their own names: `../../x` always resolves. The editable installs point at them.
- `errand shell`, `errand python` and services each take a place at the latest version.

**One store of errand per machine.** `Ssh( store = … )` names where errand keeps everything on that machine: its program
and agents, environments and images, places and their builds, copies of data, and the tools' caches ( `XDG_CACHE_HOME`,
`APPTAINER_CACHEDIR`, `SINGULARITY_CACHEDIR` in `<store>/caches/tools`, unless already set ). Hugo: "Dans le fond, les sources
sont aussi collées dans un cache. Et je ne vois pas l'intérêt de séparer les sources puisqu'errand gère tout." The word was
ADR 0044's, for environments and images; it now names the whole, which they are part of ( `rapports/zone-errand.view`,
`zone-errand-nom.view`, `zone-errand-store.view`, 2026-12-06: `dir`, `errand_directory`, `errand_home`, `root` were not
clear enough ). `cache = …` and `root = …` go; a declaration that still has one is refused by a message saying what to write.
The pages' stores ( ADR 0026, 0041 ) are called a page's folder in the docs. The copies errand made before stay where they
are: errand points them out, and removing them is Hugo's call.

**What comes back.** For each file the run created, changed or removed in its place, three states are compared: *base* ( the
file at the launch, in the tag ), *here* ( the tree now ), *run* ( what the run left ).

- Here is base: the run's version is written here, at the same path.
- Run is base: nothing.
- Both changed, or several runs of the command wrote the same path: nothing is written here. The run's version stays in
  `left/` of the run's directory, and errand offers a three-way merge **into the tree here**, never into the tag:
  `errand merge RUN`, and in `errand web`, where the run is marked to merge, with the three states and buttons ( take the
  run's, keep mine, merge ). A binary file is not merged: one of them is chosen.
- What came back is named in the run's directory, without a WARN.

**Local runs** run in a place too, always ( Hugo, 2026-12-17: "Toujours une copie figée" ). The first decision was the tree itself
when the run starts at once and alone, a place otherwise: the same command would have behaved in two ways, by what else was running.

- The place is laid from the launch's tag straight from disk to disk, cloned where it can, with no agent between.
- **What a push leaves out is there, live**: a directory the project excludes, the cache and `back` zones, `.git`, `.venv`,
  `node_modules` are links to the project's own. So is what is around the project ( `../data` ). A neighbour that goes with the project
  ( `develop`, `errand.checkout` ) is laid out frozen, as elsewhere. What a run makes under an excluded name where the project had
  nothing goes into the project when it ends.
- **What it writes comes back when it ends**, by the same rules as from elsewhere, put there by the agent: a `--batch` needs nobody to
  collect it. What it writes in a neighbour comes back too.
- **The paths it prints are the project's**, replaced as they are read: an error opens the file one edits, not its copy. What is binary,
  and a terminal a program draws in, are left as they are. A file the run writes holds the place's paths.
- **A command typed by a run** is in that run's place, and sees what it wrote.
- **A directory nobody said is a project** ( no `errand.project( )`, no `pyproject.toml` or the like ) has no place: a run there is in
  it, as before. It may hold anything, a whole home included.

**Paths shown.** In the terminal and on the run's page, the place's prefix becomes the path here, clickable to the line; the
link goes to the tag's copy when the file here changed since the launch. `output.txt` keeps the raw text.

**Later.** Several zones by hardware ( an SSD for what is read often ), and another place to go when a disk is full.

## Considered options

- **A version mounted at the copy's path** ( pieces of hard links, one bind per piece, a mount program of errand's own, a
  write layer per run by overlay ): built to step 2, measured on lmo, cinaps and Jean Zay. Overlay is refused on Jean Zay's
  Lustre, mounting needs `bwrap` on lmo ( AppArmor ), nothing mounts on Windows or macOS; an overlay does not see the binds
  under its lower layer. Dropped for places: "on part trop loin, avec trop de contraintes ajoutées."
- **A place of hard links, read-only files where nothing clones**: cheapest in inodes, but a run could not change a source in
  place on lmo or Jean Zay, while it could on cinaps.
- **A place per waiting run**: a sweep of 100 runs in the queue would want 100.
- **An overlay per run, the live copy as its lower layer**: changing a lower layer of a mounted overlay is undefined.
- **Runs in series**: they lose the machine's parallelism.
- **Pushing to every machine of the command at its start**, instead of a snapshot here: a machine that cannot be reached
  fails the command at once, and Hugo found the snapshot surer and clearer.
- **A tag of hard links to the tag before**, as `rsync --link-dest`: 3.6 s for a command after one change on `~/Projects`
  ( 11,100 files ), against 0.25 s when a tag holds only what changed.

## Consequences

A run that waited reads the sources it was launched with, and its `result.json` tells the truth about its commit and its
files. Two runs that write in parallel do so in two places: what each wrote is known exactly. The copy is never a run's
directory any more, so a run never blocks a push. ADR 0048's search of the copy for what a run left becomes the comparison
of its place with its launch.

- The path of the sources is the place's. A path written in the project to its remote location ( `Ssh( root = … )` before ) reads elsewhere; a remote
  debugger needs a path mapping ( the run's directory gives it ).
- A copy costs an inode per file where nothing clones: about 20,000 per place for `~/Projects`, a few hundred for a usual
  project. Jean Zay's group has 500,000 on `$WORK`.
- A build directory per place: CMake refuses a build configured from another source path ( checked ), cargo and ccache
  would rebuild all.
- What `Ssh( also = … )` pushes beside the project is not in the snapshot yet: it is pushed as it is.

The snapshot, on `~/Projects` from the Mac ( 11,100 files, 963 MB pushed ): 2.7 s for the first tag, 0.15 s for a command
whose files did not change, 0.25 s after one change.

## Steps

1. The snapshot at the command, as tags, and the push from it ( done 2026-12-03: `internal/filesync/snapshot.go` ).
2. Pieces and versions over there ( done 2026-12-04, then dropped for places on 2026-12-05; never committed ).
3. Places over there: the push into a free place, filled over there first, clones, sharing while waiting, the run in its place,
   zones, a build per place, neighbours, the single `store`, the tools' caches in it.
4. What comes back. *The files and `left/` done 2026-12-17* ( `internal/filesync/wrote.go`, over there; `home.go`, here;
   `internal/runinfo/homecoming.go` ): a run's place is compared with its launch when it ends; what it made, changed and removed goes
   with its record and is put here by whoever collects it ( the command, `errand attach`, `errand status` ). What it replaces here is
   kept first, in the run's `before/`: that is how, when a second run of the command wrote the same file differently, the first one's is
   taken back, whatever the order they end in. The run is not WARN any more. A run that FAILs or is stopped brings back what it wrote, as
   here. ADR 0048's search stays for a Windows, whose copy is no place. `errand merge`
   ( `internal/filesync/merge.go` ) settles what stayed in `left/`: git's merge of a file, over what it was at the launch, kept in the
   run's `base/` from the snapshot while there is one; `--theirs`, `--mine`. Not done: what a run writes in a neighbour ( `../loom` )
   stays in its place. `--pull DIR` brings back from a place here what it does from elsewhere, a `build` zone ( `dist` ) included
   ( 2026-12-20, `internal/filesync/pullhere.go` ): a wheel made here stayed in the place.
5. The merge in `errand web`.
6. Paths shown. *For local runs, done 2026-12-17* ( `internal/agent/shown.go` ), in `output.txt` too. Not done for what comes from elsewhere.
7. Local runs in a place. *Done 2026-12-17* ( `internal/filesync/lay.go`, `internal/command/inplace.go` ). An empty run, from the
   command to its end: 0.06 s in loom, 0.11 s in otrec, 0.18 s in guitar_2000 ( 14 GB, 0.17 s in the tree ), 0.48 s on the whole of
   `~/Projects` ( 21,000 entries, 0.17 s in the tree ); the first one clones everything, 0.4 to 6.5 s. The walks read their directories
   several at a time ( `walk.go` ), there being three of them per run. `errand merge` does not settle yet what a run left of a
   neighbour.
