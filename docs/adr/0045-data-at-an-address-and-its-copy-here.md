---
status: proposed
date: 2026-12-01
amends: 0013, 0020, 0022, 0028, 0039, 0043
---

# Data at an address, and its copy here: `errand.local_path`

ADR 0013 gave a run `errand.download( url )`: a file by its hash, in the project's `errand-cache/downloads`, a cache zone
that every push carries to every copy of the project. The day before this ADR, a run on node14 needed 1.9 GB that another
run had written in `lmo:/data/petsc-systems`. There was no way to say so. The data went lmo → Mac → node14 by hand, the Mac
went to sleep, and nothing took the copy up again.

That case is `download` with another source than an http URL. The project's zone does not hold it: pushed to every machine
of the project, 1.9 GB ( or 1 TB ) is too much. Hugo, on the name: "J'ai une préférence pour fetch, mais ça ne dit pas ce
qu'il se passe si la donnée est disponible en local." And, on machines that share a disk: "il se peut que les données soient
accessibles depuis différents environnements s'ils se partagent le même système de fichier. Il faudrait le repérer et éviter
les copies dans ce cas ( a priori, on a les infos )." On a copy that is not used any more: "Je n'aime pas les trucs qui se
font « dans le dos » des utilisateurs. Je préfère que ça se règle à la main, par exemple dans l'interface web ou en cli."

A design grill settled the points below ( `grill/data-transfer/`, three rounds, 2026-12-01 ).

## Decision

**One notion: a piece of data at an address.** `download` is generalised, not doubled. The copy is cache: it can always be
made again from its source, and losing it costs only time. Data that cannot be made again ( measurements, the only copy of
a result ) are another subject.

**The name says "here".** `errand.local_path( address ) -> Path` gives the path of that data on the machine the code runs on,
whether it was there already or not. `download` stays as an alias, so that what calls it goes on working; the docs show
`local_path`. On the command line, `errand local-path ADDRESS` prints the path, and `errand run --data ADDRESS` ( repeatable )
declares it at launch.

**Addresses.** `errand://MACHINE/abs/path` ( a machine as `errand machines` names it; `here` is this one ), `http(s)://…`,
`file:///abs/path` ( a path of the machine that asks ). errand resolves an `errand://` address to ( the file system that
holds it, its path there ) and keeps that form with the copy. Later, `s3://`, `ssh://user@host/…` and `git+https://…@commit`
fit behind a small interface ( `Protocol`: look, then read each file from an offset ); their credentials will be each tool's
own ( `~/.aws`, `~/.ssh/config` ), never errand's.

**Identity.** The sha256 of the contents, computed once at the source by its machine's agent and kept with size and mtime;
a directory's is the hash of its manifest ( each file's path, size and hash ). The copy is kept under that hash. A source
that changes has a new hash, and the copy of the old one stays valid for whoever asks by its hash. `sha256 = …` is a check,
never required: a copy that has it serves with no way to the source.

**Files and directories.** A directory crosses file by file: what arrived is not sent again, a file a new version shares
with the last copy is taken from it, and the copy appears under its name only once complete. It is read-only: a run that
changes it makes a copy of its own.

**A shared file system: no copy.** When the machine that asks sees the source itself, `local_path` gives the source's path
as it is, without copy or cache; its hash is checked only when one was given.

**Where copies go.** One cache per file system, errand's own and outside any project: `<errand's directory>/held/data/
<sha256>/<name>`, in ADR 0020's format whose writer is errand ( an entry per copy, its size, its last use, what it is a copy
of ), written in ADR 0022's registry so that `errand caches` and the storage tab show it. Nothing is pushed: a copy is made
where it is read, when it is asked for. That holds for http too. The project's `errand-cache/downloads` is no longer
filled; what it holds is still read.

**Agent to agent.** The bytes go straight from the machine that holds the source when the machine that asks can reach it,
else through the machine that follows the run ( most often the laptop ), and only as a last resort. They cross by the
agents' own frames ( ADR 0006 ) and requests that wait ( ADR 0035 ), never by HTTP in clear ( ADR 0043 ). The transfer
belongs to the agent of the machine that asks, as a run does: it is written down ( `.errand-work/transfers/` ), seen in
`errand caches` and in what the run waits for, and goes on when whoever asked goes. A cut is taken up by blocks: a file on
its way is kept with where its hash stood ( every 8 MB, and at the cut ), and the next try goes on from there. A transfer an
agent left under way is taken up again by the next agent of that machine; one through the laptop, when the laptop comes back.

**Through the machine that follows.** The run's agent leaves a request for its run ( ADR 0013's want ). Whoever follows the
run offers a way: first the way it knows to the source's machine, tried from the run's machine; else itself, passing on what
the run's agent asks of the source and what comes back, nothing more ( `data_via` ). The transfer, its parts and its
retries stay the run's agent's.

**From the node of a cluster.** No link is kept between a node and its login node ( ADR 0035 ): the agent of an allocation
writes the requests of its runs in the allocation's directory ( `wants.jsonl` ), and the login node's agent takes them as
those of its own runs: answered if it has a way, else told to whoever follows the run, whose file comes back into the copies
of the store they share ( 2026-12-22: before, nobody heard the node, and a venv's wheel on Jean Zay was waited for until the
allocation's time was up ). Data at an `errand://` address that the node has no way to is copied by the login node's agent
itself, as one of its own runs' would be ( `data.TakeOn` ): straight if it has a way, else whoever follows offers it one, since
the agent they follow is that one; it answers the node where it waits, and the node takes the copy from the store they share
( 2026-12-22: before, the way offered went to the login node's agent, which nothing waited in, and the run waited a day ). A run
inside a container on the node is a job of the node's agent all the same: the job enters the image itself.

**Source out of reach, or gone.** The last copy known is given, and said so ( "lmo cannot be reached from node14 -- the copy
of 2026-11-25 is given, sha256 …" ). The run's `result.json` keeps, under `data`, what each address gave: its path, its kind
( copy, source, last ), and the hash served, so that two runs can be compared.

**A source that changes during the copy.** The source's agent checks size and mtime again at the end of each file, and says
whether the file was the same throughout. A file that was not is read again, with what the address holds then; three times
running, and the copy fails, naming the files. Nothing is locked at the source: it is not errand's.

**Triggered from the code, or at launch, by one mechanism.** `local_path` in the run, lazily; or `errand run --data ADDRESS`,
whose copy is made by the run's agent before the run takes its turn in the machine's queue, so that nothing of the machine is
held while it is copied, and the code's `local_path` then finds it at once. A command of its own ( `errand fetch ADDRESS --to
MACHINE` ) may come later as a façade.

**Removal is by hand.** A copy is never removed by itself. `errand caches` lists the copies ( size, last use, what each is a
copy of ); `errand caches --unused DAYS` removes those unused that long, and the storage tab removes them one by one. Only
what is **dead** goes by itself, since it can serve nobody: parts nobody took up for two weeks, the record of what an address
gave once its copy was removed.

**The existing purges follow the same rule** ( Hugo: "Oui pour a" ): errand proposes, the person decides, with size and last
use shown. Dead entries still go by themselves: ADR 0020's entries whose dependencies changed. What was purged for being
unused only is now done when it is asked for: ADR 0039's intermediates of a build not used for two weeks ( `errand caches
--unused DAYS` ), ADR 0028's service versions unused for 14 days ( `errand serve prune` ), and ADR 0044's store ( what no
project declares, `errand caches --unused DAYS` ). `errand caches` says what is unused and the line that removes it.

## Considered options

- **A new category, "the project's data"**, declared and kept by errand as originals: the keeping of an original belongs to
  `storage` ( ADR 0028 ), not to a transfer. Left for when it comes.
- **Identity by size and mtime only**: fast, but two machines would not know they hold the same bytes. **No identity**: the
  first copy would be right forever.
- **Copies in the project's zone, as `download` had them**: the push would bring them before they are asked for, but to
  every machine of the project, whatever its size.
- **A copy unused for 14 days goes**, as service versions did: Hugo would rather nothing went behind the user's back.
- **`errand.data( address )`, `errand.fetch`, `errand.data_url`**: `fetch` does not say what happens when the data is here
  already; `data_url` reads as if it returned a URL.
- **Copying from the laptop by default**: the laptop goes to sleep; it is the last resort.
- **The transfer driven by the machine that follows** ( it reads from the source and writes into the run's machine ): two
  owners for one copy, and nothing taken up again when the laptop sleeps. The run's agent owns it; the laptop only passes
  bytes on.
- **A lock on the source while it is copied**: the source is not errand's.

## Consequences

`errand.local_path( "errand://lmo/data/petsc-systems" )` on node14 gives a path; the copy is made once per file system, and a
second run finds it. A cut costs what was under way since the last 8 MB. A machine that sees the source copies nothing.

Departures from the grill, and conflicts found while building it:

- **The file system of a source.** ADR 0028 decides sharing by an id file errand writes in its own directories, and trusts
  nothing else. A source is not errand's to write in ( "errand gère la copie, jamais la source" ). So a source's file system is
  named by ADR 0028's grouping, the mount ( `nfs:server:/export`, `machine:/dev/…` ), and confirmed by the files themselves:
  the machine that asks sees the source when its mount of the path has the same name, or when it is a network file system on
  which every file is there with the size and mtime the source's agent said. A disk a server exports under another name
  ( cinaps' `/workdir2`, xfs there and nfs on its nodes ) is found by the second test.
- **Copied "while the run waits its turn".** The copy is made before the run takes its place in the queue, at the same time as
  its environment is built, not while it waits in the queue: a request in the queue keeps its place for what it asked
  ( ADR 0042 ), and a request that is not ready would have to hold that place, which the grill excluded ( "sans rien
  réserver" ). A busy machine therefore does not overlap the copy with the wait.
- **"The source agent resends"**: the source's agent says that the file changed, and the run's agent asks for it again, with
  a new look; three tries in all. The transfer stays with one owner.
- **The hash in `result.json`** is the hash served for a copy. A source seen as it is, with no hash asked, is recorded by its
  path only: hashing a terabyte on every call to say what it was is what the grill's "sha256 checked only if given" avoids.
- **ADR 0043**'s files for tools ( indexes, packages, wheels ) were to go in `<cache>/downloads/` and go after 14 days unused:
  under this ADR they are removed by hand like any other copy. That part of ADR 0043 is not built yet; when it is, its files
  belong in `held/`, beside `data`.
- **ADR 0013**'s zone is no longer filled, and still synced ( its old contents are read ). A run nobody follows, with no way to
  its data, waits for somebody, as a download did.
- The relay through the laptop needs the laptop to follow the run ( `errand attach` for a `--batch` one ), as ADR 0013's did.
- Without errand's program, errand's Python fetches an `http(s)` address itself into the same cache and gives a `file://`
  path as it is; an `errand://` address needs the program.
- Not changed by this ADR, and automatic still: what a push set aside ( ADR 0006's `.errand-copy-kept/`, 30 days ), and
  errand's own leftovers ( programs nothing ran for a week, directories of agents that are gone ). The first is the user's
  files: to be put under the same rule.
- The guide's pages on caches, storage and services, and `errand caches` in the command line's reference, still describe the
  purges of before; they are to be updated.
- Found while looking at the storage tab with copies in it: a cache's entries could not be unfolded in `errand web` ( the page
  kept that fold among the folded ones, the server read it among the opened ones ), and an entry chosen could not be removed
  ( a row looked for by its key was built folded ). Both are fixed: the tab needs them for the copies.
- Within a run, `local_path` of an address given with `--data` is what the launch made ready, without a second look at the
  source: one version of the data for the whole run.

## Steps

1. The transfer from agent to agent, owned and taken up again by blocks ( `internal/data`: `copy.go`, `cache.go`, `sources.go`;
   agent ops `data_look`, `data_read` ). Done 2026-12-01.
2. `local_path( "errand://…" )`, the shared file system, the cache per file system, its place in `errand caches` and the storage
   tab ( `ensure.go`, agent op `data`, `errand local-path`, `errand.local_path` ). Done.
3. `--data` ( `runinfo.DataAsk`, the job's `fetchData` ). Done.
4. http in the new cache, the project's zone read ( `ensureURL`, `relay.go` ). Done.
5. Removal by hand: the copies; the existing purges of what is only unused ( rounds, `PurgeCache`, the store ). Done.

Tests: `internal/data/data_test.go` ( a directory copied once; a cut taken up from where it stood; a source that changes, read
again, then refused; a shared file system; through a link; listed, not removed by itself, removed by hand ),
`cmd/errand/data_test.go` ( straight, from Python, a shared file system, through this machine, `--data`, the last copy when the
source is away, `errand caches` ), `TestAFileByItsURL` and `lib/tests/test_alone.py` for http.
