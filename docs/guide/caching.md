# Data and results, computed once

A measured dataset, a reference solution, a reconstruction that takes an hour, kernels compiled by a
library: none of it should be fetched or computed twice, on any machine. errand gives a project
three tools for that, and looks after what libraries keep.

| what | how | where it lives |
|---|---|---|
| data at an address ( another machine, a URL ) | `errand.local_path( address )` | its source where it is seen, else a copy per file system, on demand |
| a result too long to compute twice | `@errand.memo` | `errand-cache/memo/`, every machine |
| your own cache directory | `zones = { "/data-cache": "cache" }` + `errand.cache_dir` | that directory, every machine |
| a library's cache ( compiled kernels ) | `errand.library_cache( name )` | per machine, tidied by errand |

The next two live in a [cache zone](./sync#a-cache-zone): both sides add to it, nothing in it is
replaced, and the [sync](./sync) carries what the other side lacks. Computed on a GPU server, a
result comes back here after the command, and reaches the cluster with the next push.

## Data at an address

```python
import errand

systems = errand.local_path( "errand://lmo/data/petsc-systems" )         # a directory on another machine
sino = errand.local_path( "https://example.org/data/scan-042.h5", sha256 = "9f2c…" )
```

The path of that data on the machine the code runs on: a `Path`, to a file or a directory. An address is
`errand://MACHINE/abs/path` ( a machine `errand machines` lists; `here` is this one ), `http(s)://…`, or
`file:///abs/path`. The copy is cache: it can always be made again from its source.

- **Where the machine that asks sees the source**, nothing is copied: the path of the source, as it is ( a
  cluster's home, seen from its login node and its compute nodes ). Its hash is checked only when `sha256` is given.
- **Elsewhere**, a copy, in errand's cache of that file system ( `<errand's directory>/held/data/<sha256>/<name>`,
  outside any project ), made when it is first asked for. Nothing is pushed to other machines: each copy is made
  where it is read. Read-only: a run that changes it makes a copy of its own.
- **Named by its contents.** The source machine's agent hashes it once ( a directory by its manifest ), and keeps the
  hash while size and dates stay. A source that changes gives a new copy; the old one stays for whoever asked by its
  hash. `sha256` is a check, never required: a copy that has it serves with no way to the source.
- **Agent to agent.** The bytes go straight from the source's machine when the machine that asks reaches it, else
  through the machine that follows the run ( your laptop ), never in clear. A directory goes file by file; a cut is
  taken up where it stopped, by blocks; the copy appears under its name only once complete. A file that changes while
  it is copied is read again, three times, then the copy fails and names it.
- **Source out of reach** ( the machine is off, the path is gone ): the last copy known is given, and said so. The
  run's `result.json` says, under `data`, what each address gave: its path, and the hash of what was served.

**Declared at launch**, the copy is made while the run waits its turn, so that the run starts with its data there and
holds nothing meanwhile:

```bash
errand run --env node14 --data errand://lmo/data/petsc-systems solve.py
```

The code still calls `errand.local_path( "errand://lmo/data/petsc-systems" )`, which then finds it at once.

**A node with no internet** asks up the chain for a URL: the agent over there, else this side, which fetches it and
sends it into the copies over there. A run nobody follows waits until somebody does. By hand,
`errand local-path ADDRESS` prints the path; a shell script gets it as a function:
`eval "$ERRAND_STEPS_SH"; f=$( local_path URL )`.

**Nothing goes by itself.** `errand caches` lists the copies of each machine ( size, last use ) and what is under way;
`errand caches --unused DAYS` removes those not used for that long, and the storage tab of `errand web` removes them
one by one. `errand.download( url )` is the same function, by its name of before; the project's
`errand-cache/downloads/` it filled is still read, and no longer filled.

## A result computed once

```python
@errand.memo( version = 2 )
def reconstruct( sino, n_iter = 500 ):
    ...
```

The result is kept by the function's arguments, in `errand-cache/memo/`, and read back the next time,
on this machine and on every machine the cache reaches. The key hashes the function ( its file and
name ), `version`, and the arguments bound to its signature, defaults included, by what they hold:
numbers, strings, containers, dataclasses, enums, numpy, jax and torch arrays ( dtype, shape, bytes ),
a `Path` by its file's contents. Anything else is an error that says what to do.

- **The code is not part of the key**: raise `version` when what the function computes changes
  ( `source = True` adds its own source ).
- **Arrays are kept as `.npz`**, the rest pickled; `save` and `load` replace that.
- **Two runs that want one result compute it once.**
- **Two machines that computed it each, before either had the other's, keep the first.** On a GPU or
  with threads the bytes differ; the memo computed first ( the date of its `meta.json` ) replaces the
  other on both sides, at the next push or the next return, and the other is set aside in
  `errand-cache/memo/.errand-work/replaced/`. Every machine then compares against the same reference.
- **A run's `result.json` says the memos it used** ( `memos`: function, key, `computed` or `cache`,
  where and when it was computed ).
- `ERRAND_MEMO=off` computes and keeps nothing; `refresh` computes and replaces.

→ [`memo` in the Python API](/reference/python-api#memo)

## A cache directory of your own

A library that already downloads or memoizes into a directory of its own only needs that directory
to be a cache zone, and to be told where it is:

```python
# errand-project.py
errand.configure( zones = { "/data-cache": "cache" } )

# in the run
loader = Dataset( cache = errand.cache_dir( "/data-cache" ) )
```

`errand.cache_dir` gives the same path in a run over there and in a script run by hand here.

## Build directories

What a project builds goes where errand keeps its caches, not in its sources: one directory per place, environment and name.

```bash
cmake -S . -B "$( errand build-dir )"              # by hand; --env ENV for another environment's, a NAME for another directory
```

```python
build = errand.build_dir( "cmake" )                # in a run, or by hand: the same one
```

Every run is handed the one named `main`, `$ERRAND_BUILD_DIR`: it is the `{build_dir}` of a runner. It is found again at the next run
( CMake, ninja and cargo go on from there ), is never part of a push nor of what comes back, and is
shown in the `storage` tab and by `errand caches` as an entry of the cache `build`, where it can be removed.

What is costly stays longer than what is not. A build directory no run used for **14 days** loses its compiled objects, precompiled
headers and cargo's `incremental/`; its libraries and programs stay, and go when you say so ( `errand caches --unused DAYS`, or the tab ). The
same holds for a library's cache: what it declares as `intermediate` goes first.

`errand.configure( build = "build" )` puts them in the project instead, `build/<env>/`: nothing is tidied then.

## A library's caches, kept tidy

Every run gets `$ERRAND_CACHES`, a directory on the machine it runs on. A library that keeps a cache
( compiled kernels, say ) asks `errand.library_cache( name )`: `$ERRAND_CACHES/<name>` in a run, the
user's own cache directory by hand. These caches are each machine's own: nothing there crosses.

Such a cache only grows. A library that keeps the format `errand-cache/1` at its root says what each
entry is and what it depends on, and errand removes what no longer serves: entries whose dependencies
changed or went, then shared ones nothing needs any more, at most once a day. A cache without the
format is never touched. → [A library's caches](./storage#a-library-s-caches-errand-caches)

```bash
errand caches                    # this machine: what each cache holds, what is dead, removed
errand caches lmo --dry-run      # another machine, only said
errand caches --unused 30        # also what has not served for 30 days
```

Every machine at once: the storage tab of [`errand web`](./web#storage) ( or `errand tui` ),
one row per cache and per place, removing the dead or unused entries of one place or of all.
`errand caches hold MACHINE DIR` lets a machine's agent purge, daily, a cache directory it reaches
( a cluster's login node, for its compute nodes ).

## Next

[Smart sync](./sync) · [Every run, live in the browser](./web) · [Where errand writes](./storage)
