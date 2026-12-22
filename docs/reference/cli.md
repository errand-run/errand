# Command line

```
errand [options] <verb> [arguments]
```

One verb per action. `errand` alone prints the help and runs nothing; `errand <verb> --help` says
what that verb takes. The options that choose environments and paths may stand before the verb or
after it — but before the target, for `run` and `list`, since what follows the target is the
target's: `errand --env gpu run t.py` and `errand run --env gpu t.py` are the same.

**Running**

| verb | |
|---|---|
| `run [TARGET [ARGS…]]` | run a file or a command (or a suite's entries) in one or several environments, and record it — [Running](/guide/running) |
| `shell` | an interactive shell in an environment. Nothing is recorded |
| `attach [ID]` | follow again what a command left running when its connection was lost, and bring its results back — [Let it run](/guide/detached) |
| `watch` | the same as `status`, live: a line each time a run starts, waits, ends or is forgotten, until Ctrl-C |
| `say step\|view\|result …` | inside a run, from any language: a step of its journal, a file of it worth looking at, numbers kept in its result — [What a run says](/guide/protocol) |
| `require [--gpus N] …` | inside a run: more of the machine, asked while it runs; prints what to set — [Sharing a machine](/guide/machine#the-run-asks-from-its-code) |
| `forget ID`, `forget finished` | drop a `--batch` submission from the list, or every one that is over, keeping their results; nothing is stopped ( `errand stop ID` stops it ) |

**What is running**

| verb | |
|---|---|
| `status [--mine]` | what runs on this machine and every machine work was sent to, what waits, what is kept warm, then the `--batch` work — [What is running](/guide/status) |
| `stop [ID...]`, `stop --mine` | stop a run by the id `status` shows, running or waiting in a machine's queue, on any machine; a `--batch` submission by its id; `--mine`: everything this project runs; alone, at a terminal, chosen in a list — [What is running](/guide/status#stopping-a-run) |
| `machines` | the machines `errand status`, `errand web` and `errand tui` ask, each with when work was last sent there — [Status](/guide/status#the-machines-asked) |
| `machines forget NAME…` | not asked any more, until work is sent there again; what runs there goes on |
| `machines rename NAME LABEL` | the name it is shown and typed by ( `""`: its first name again ) |
| `machines watch NAME on\|off\|auto` | `on`: always asked; `off`: never; `auto` ( the default ): asked while work was sent there within a day |
| `machines gauges NAME on\|off` | whether the page and `errand tui` measure its cores, memory and cards while they show it |
| `agents [stop [NAME]] [restart] [--force]` | the agents, one per machine ( and per allocation, per container ), here and on every machine work was sent to; `stop`: they go, this machine's last, or only NAME's; `restart`: the same, then this machine's starts again. One with something running is kept, and says so; `--force` stops what it runs — [Agents](/guide/agents#listing-and-stopping-agents) |
| `vm stop` | stop the [Windows VMs](/guide/layers/windows) kept warm, here and over every `Ssh` |
| `queue` | what this machine has, and what holds it — [Sharing a machine](/guide/machine) |
| `wait` | return once nothing holds the machine and nothing is queued for it |
| `serve [NAME \| -- CMD]` | a server kept while used, under the queue: its port, which starts it when it is used; `serve` alone or `serve list` lists them ( `--versions` ), `serve log NAME` prints where its log is, `serve stop NAME`, `serve release NAME [--now]` ( its port given back ), `serve connect HASH [PORT]` ( stdin and stdout relayed to the server of that hash; `--hold-end 30s`: the end of stdin is passed on only once the server has answered, then been silent that long ), `serve authorize --to key:NAME [options] -- CMD` ( what an ssh key may ask for here, by its hash ), `serve authorize --to pages --spec -` ( a page's description on stdin: shown, then authorized; `--yes`, `--source URL`, `--path TOOL=PATH` ), `serve authorized`, `serve withdraw HASH [--to WHO]`, `serve fetch`, `serve probe`, `serve dev REPOSITORY PATH [--env E]` ( a checkout of yours stands for that repository, for the services of pages; `--off` ), `serve source URL [--off]` ( a source code may be fetched from ), `serve pin\|unpin NAME#V`, `serve prune [--dry-run] [--unused DAYS]`; `--host H`: `list`, `stop`, `release`, `connect`, `authorize`, `authorized`, `withdraw` on another machine; `--gpus` `--gpu-ram` `--ram` `--cpus` `-x` `-n` `--name` `--idle` `--on HOST` `--env E` ( where it runs ) `--busy-http PATH[:FIELD]` `--busy-if` `--ready-http` `--ready-if` `--port [NAME=]ANNOUNCED[:SERVER]` ( repeated for several ports, either side empty for errand to choose ) `--others` ( other accounts may connect ) `--listen ADDR` ( other machines may: the port is listened on at that address too ) `--always` ( the system listens on it in errand's stead, and starts errand at a connection ) `--hold-end T` ( of the port: each connection's end held until the server was silent that long ) `--grace` `--keep` ( how long its port stays ) `--var NAME=VALUE` `--cwd` `--version-of FILE` `--server-version` `--wait` ( until it answers ) `--ensure` `--json` `--spec -` ( the request as JSON, on stdin ) `--url [PORT]` ( only its URL, for a script ) `-f` — [errand serve](/guide/serve) |
| `hold [--gpus N] [--gpu-ram S] [--ram S] [--cpus N] [-x] [-n LABEL]` | a claim held while stdin is open: prints `granted <cards>`, reads `warm` / `busy`, prints `evict` — [errand hold](/guide/serve#errand-hold) |
| `web` | every machine's runs, machines and caches, as a page in the browser, served on this machine; it goes after 15 minutes unused — [Every run, live in the browser](/guide/web) |
| `web token`, `web url` | the token for another browser; the page's address |
| `web keep`, `web unkeep` | its address kept by the system, which starts the page at the first connection; given back — [Keeping its address](/guide/web#keeping-its-address) |
| `web stop` | the page stops now |
| `open DIR` | a directory with an `index.html`, served as it is beside the page, and opened in the browser; prints its address |
| `tui` | the same as `web`, in the terminal — [errand tui](/guide/web#the-same-in-the-terminal-errand-tui) |
| `instances`, `instances remove NAME [--yes]` | the errands of this account side by side ( `ERRAND_INSTANCE` ); one removed, here and on its machines: its directory, its configuration, its agents. `main` is never removed — [another errand](/guide/storage#another-errand-beside-the-one-in-use-errand-instance) |

**Environments**

| verb | |
|---|---|
| `envs [--json]` | the environments, their tags, their stacks and their state; `--json`: everything the project declares, as one document ( what is not data in it is listed, `not_data` ) |
| `setup [NAME,…]` | build or update environments now, and do nothing else; with no name, the default one |
| `init` | write a starting `errand-conf.py`, with suggestions in comments |

**Data**

| verb | |
|---|---|
| `local-path ADDRESS [--sha256 H] [--name NAME]` | the path of the data at an address on this machine, as [`errand.local_path`](/reference/python-api#local-path) gives it: its source where this machine sees it, else its copy, made by this machine's agent when missing. `errand://MACHINE/abs/path`, `http(s)://…`, `file:///abs/path` — [Data at an address](/guide/caching#data-at-an-address) |
| `download ADDRESS [--sha256 H] [--name NAME]` | `local-path`, by its name of before |
| `runs path [WHAT]` | where the project's runs are, in errand's store here ( ADR 0050 ): its tree, a path in it ( `bench.py/latest` ), or a run errand knows by its id — [Results and records](/guide/output) |
| `build-dir [--env ENV] [NAME]` | where what the project builds in an environment goes, made and printed — [Build directories](/guide/caching#build-directories) |
| `check [MACHINE...] [--fix] [--bring] [--all] [--json]` | what errand believes of the machines, against what is there: the copies, what the next push would do, the runs in one place only; `--fix` puts right what loses nothing, `--bring` brings back the runs that are there only — [Checking](/guide/sync#checking-errand-check) |
| `python [--env ENV]` | the interpreter an environment runs, on its machine: the overlay's when it has packages one works on, for an editor or `$( errand python ) x.py` |
| `caches [MACHINE...] [--dry-run] [--unused DAYS]` | the library caches a machine holds ( this one by default, else machines of `errand machines` by name ), in the `errand-cache/1` format: what each holds, what is dead, and what no longer serves removed; then errand's store there ( environments, images, installed Windows, [ADR 0044](https://github.com/errand-run/errand/blob/main/docs/adr/0044-what-a-layer-builds-is-named-by-what-defines-it.md) ), the places the runs run in ( [ADR 0046](https://github.com/errand-run/errand/blob/main/docs/adr/0046-a-run-sees-the-files-of-its-launch.md) ), and the copies of data `errand.local_path` made. What is dead goes; what is only unused is said, with the line that removes it: `--unused DAYS` removes what has not served for DAYS days, entries of the caches, copies of data, free places, what the store holds ( [ADR 0020](https://github.com/errand-run/errand/blob/main/docs/adr/0020-a-library-cache-says-what-it-holds.md), [ADR 0022](https://github.com/errand-run/errand/blob/main/docs/adr/0022-caches-are-looked-after-per-file-system.md) ). Removing on every machine at once: tab `3` of `errand tui`, or the Storage tab of `errand web`. `caches hold MACHINE [DIR...]`: MACHINE holds the directories it reaches ( its host agent purges them daily ), e.g. a cluster's login node |
| `require [--gpus N] [--gpu-ram S] [--ram S] [--cpus N] [--ranks N] [-x] [--extra]` | inside a run: grows its claim ( to that much in all; `--extra`: that much more than it was started with ), as [`errand.require`](/reference/python-api#require) does, waits, then prints what to set ( `CUDA_VISIBLE_DEVICES=1` ). `--ranks N`: at least N MPI processes; a run that has fewer is stopped and run again with N. What cannot be given where the run is stops it the same way: exit 75, and errand runs it again with what it asked up front. Nothing outside errand |

**Suites**

| verb | |
|---|---|
| `list [TARGET]` | what a target designates, and the parameters each entry takes: a dry run — [Running a suite](/guide/runners/) |

## Everybody's options

`run`, `list` and `shell` take them all. `setup` and `envs` take `--env` and `--root`, not `-t` nor a tag's flag.

| flag | |
|---|---|
| `--env NAME` | the environment by name; several under `--grid` ( `--grid=, --env a,b` ), which is why a name cannot hold a comma |
| `--on MACHINE` | the environment on a machine declared in an `errand-conf.py` ( [Machines](/guide/environments#machines) ): `--env torch --on lmo` is `lmo-torch`; `--on lmo` alone, the default environment there; a front, the first machine reached through it that suits; a partition, one of its nodes; `node17`, the machine a `node*` stands for. Several under `--grid`. `run`, `list`, `setup`, `envs` |
| `-t`, `--env-tags` | an [expression](./expressions) over environment tags |
| `--<tag> VALUE` | one flag per tag name used by the environments declared. Several values under `--grid` |
| `--root PATH` | the project root. Default: the nearest directory, from the cwd up, whose `errand-conf.py` says `errand.project( … )`, or with a `pyproject.toml` or the like |
| `-h`, `--help` | the help; after a verb, that verb's |
| `-V`, `--version` | which errand this is |
| `-v`, `--verbose` | every command errand starts, here and over there, on stderr — [When something breaks](/guide/upkeep#when-something-breaks) |

An option that belongs to another verb is an error rather than ignored: `errand shell --batch`
says `--batch` is `run`'s.

## `run` and `list`

The first word after errand's options is the target, read from the command line alone:

- a bare `x`: a `.py` is run by the place's Python, anything else is executed as it is — a file of
  the project, or a command on the place's `PATH` (`make`, `cmake`, `pytest`). A glob runs each
  matching file that can be run, one run each. A directory is an error.
- `path::name` (globs on both sides): the entries of a suite — pytest, Catch2, cargo, errand's own
  entries. → [Running a suite](/guide/runners/)

Several targets are separated by commas — see [Running it](/guide/running#the-target). With no
target, `run` runs `default_run`, the targets the project declares in `errand-conf.py`
(from the project root); with none declared it says `errand run: nothing to run.` and how to give one,
and exits 2.

| flag | |
|---|---|
| `TARGET` | `path::name` or a file or command, comma-separated outside braces; `*` `?` `[…]` `{a,b}` on both sides, `**` on the path |
| `-r`, `--runner NAME` | the runner that takes every target, by its name in `errand.runners`, claiming nothing |
| `-e`, `--entry-tags` | an [expression](./expressions) over the tags written on an entry |
| after the target | the target's own arguments: its `sys.argv`, or its command line, passed as written, `--env` and `--` included. A parameter an errand entry declares is read out of them ( `--n=5`, `--n 5` ), and there a comma is a [matrix](/guide/matrices) ( `\,` is a comma, `,,` an empty value ). Anything else is not gridded |

`run` only:

| flag | |
|---|---|
| `-j N`, `--jobs N` | N runs at a time, one process each. When N is more than the files a suite target names, each file's entries are spread over several runs ( N divided by the files, rounded up ), so that there are N to run. Nothing is passed to the tool: no pytest-xdist, no `--test-threads`. `auto` means as many as the machine has cores. Default 1 |
| `--grid SEP` | several values, split on SEP, make a [matrix](/guide/matrices) — of environments, tags and declared parameters: `--grid=+ --env a+b t.py::x --n=1+2` is four runs. Without it a value is one value, commas included. `run` and `list` |
| `--batch` | launch and give the shell back — [detached](/guide/detached) |
| `-o` | an output directory of its own for each run — the run's directory under `errand-outputs/runs/` — exported as `$ERRAND_OUT_DIR`, and what it holds brought back. Where a run's files belong |
| `-O`, `--open` | each run's page opened in the browser as it starts. `ERRAND_OPEN=1` does it for every run, `ERRAND_OPEN=0` not even under `errand.project( open = True )` |
| `--plain` | the output as the programs wrote it: no gutter before their lines, no colors. `ERRAND_OUTPUT=plain` says the same for every command; `NO_COLOR` keeps the gutter without colors |
| `--out PATTERN` | the same under another tree, or a pattern: `"results/{env}/{when}"`, with `{path}` `{name}` `{when}` `{place}` `{env}` `{params}`; `{params:a,b}` keeps only those parameters, in that order ( a hash of all of them on the end when some are left out ) |
| `--via image\|direct` | how the environments are put where they run: [in an image](/guide/environments#in-an-image) errand makes, or built there. `run` |
| `--system windows` | the runs are [on Windows](/guide/environments#on-windows), the one errand boots on a machine that has QEMU. `run` |
| `--no-checkout` | the published packages, not the [checkouts](/guide/environments#the-packages-you-work-on). `run`, `list`, `shell`, `setup`, `envs` |
| `--no-setup` | skip the freshness check for this run |
| `--update` | the latest versions that suit, resolved again, in place of those each machine kept ( or the lock has ). `setup` |
| `--scratch` | the run's directory is removed once the command is over, if nothing is in it but what the run printed ( no file in its outputs, no result, no curve ), here and on the machine it ran on; the code is the run's, `--batch` refuses it ( [ADR 0053](https://github.com/errand-run/errand/blob/main/docs/adr/0053-a-scratch-run-leaves-no-directory-when-nothing-came-of-it.md) ). `run` only |
| `--force` | on another machine: what is in the way of the push and is not errand's is moved aside, where the push stops otherwise ( [Smart sync](/guide/sync#the-copy-follows-the-project-carefully) ) |
| `--keep-remote[=PATH,…]` | on another machine: what is in the way of the push and is not errand's is left there as it is, not pushed nor removed, and the push goes on around it; each is named. With paths ( from the copy's root; a directory names what is under it ), only those: anything else in the way still stops the push. Over `--force` for what it names ( [Smart sync](/guide/sync#the-copy-follows-the-project-carefully) ) |
| `--no-queue` | this run does not wait, and does not hold |
| `--pull DIR` | on another machine: bring DIR ( relative to the project root ) back afterwards. Repeatable. A last resort, for a program that writes where it wants: what a run writes in its own directory ( `-o` ) comes back without it |
| `--data ADDRESS` | data the run reads ( `errand://MACHINE/abs/path`, `http(s)://…` ), made ready where it runs by the agent there before the run takes its turn in the queue: nothing of the machine is held while it is copied, and `errand.local_path( ADDRESS )` finds it at once. Repeatable — [Data at an address](/guide/caching#data-at-an-address) |
| `-x`, `--exclusive` | the machine to itself — what a measurement wants |
| `--cpus N` | cores it needs |
| `--ram 8G` | memory it needs |
| `--gpus N` | cards it needs |
| `--gpu-ram 40G`, `--gpu-ram 75%` | what it takes on each of its cards: a size or a share; without it, cards are taken whole — [The memory of a card](/guide/machine#the-memory-of-a-card) |
| `--ranks N` | N MPI processes, each running the target; `--cpus` / `--gpus` / `--ram` are then per rank — [Several processes](/guide/mpi) |
| `--nodes N` | N nodes of a partition ( `--on jz-h100 --nodes 2` ), the ranks spread over them — [Machines](/guide/environments#machines) |
| `--time T` | how long it may take, for a batch system ( slurm's way: `30`, `2:00:00`, `1-12` ) |
| `-m`, `--mem 24G` | memory *ceiling* of the command ( `systemd-run`, where there is one ) |
| `-n`, `--label NAME` | its name in `errand queue` |
| `-l`, `--log FILE` | its output goes there too |
| `-q` | no banners |

Every run is recorded in `errand-outputs/runs/…`, with or without `-o`; `status`, `attach` and
`--batch` read it there. `-o` and `--out` only give the run a directory to write its own
files in; see [Results and records](/guide/output).

```bash
errand run --env gpu python -c "import torch; print( torch.cuda.is_available() )"
errand run make -j16
errand run -x ./bench --n 1e7
errand run -l build.log -n nightly ./all
```

See [Any command, under the queue](/guide/machine#any-command-under-the-queue).

## `shell`

An interactive shell — yours when the place has it, `sh` otherwise — in the environment named, or
the default one: through its layers, over ssh, inside its container, in an allocation. It takes no
command: `errand run --env X cmd args` runs one.

| flag | |
|---|---|
| `--pull DIR` | on another machine: bring DIR ( relative to the project root ) back afterwards. Repeatable |
| `--force`, `--keep-remote[=PATH,…]` | on another machine: what is in the way of the push and is not errand's, moved aside or left as it is, as for `run` |
| `--no-setup` | do not bring the environment up to date first |

```bash
errand shell --env gpu
```

## `setup` and `init`

| flag | |
|---|---|
| `setup NAME,…` | the same as `--env NAME,…`; with neither, the default environment |
| `--force` | `setup`: rebuild from scratch. `init`: replace an existing `errand-conf.py` |
| `--dry-run` | `setup`: say what it would run, and run nothing |

`init` writes an `errand-conf.py` with, in comments, stacks of layers to adapt, the runner
lines that fit what the directory holds and a `default_run` suggestion. Nothing in comments is
active until you uncomment it; `run` itself never guesses. It never overwrites without `--force`. See
[Keeping environments current](/guide/upkeep).

## Recipes

```bash
errand run --env cluster nvidia-smi
errand run -o --env gpu train.py --epochs 3
errand run --batch -o --env cluster python train.py
errand status --mine
errand stop 6575aafc
errand agents stop cluster
errand machines forget old-box
errand run --grid=, --env gpu,cluster ./bench
errand setup --dry-run
errand queue
errand run -e '!slow' -t 'cuda' 'tests/**::*'
```

## Exit status

Non-zero when anything failed — including a candidate file that could not be imported, which
costs its own row and takes the return code with it ([Running a suite](/guide/runners/)), and a run
that was never started ( its environment `Missing`, refused where it was to run ): it is listed
`NOT RUN`, with why, and counts as failed.
A [skip](/guide/configuration#what-only-this-machine-can-supply) is its own status and is not a
failure, but it is never silent either. A file that leaves with `sys.exit( 0 )` while its entries are
read ( `if not has_tag( … )` ) holds no entry there: a run that asked for it is a skip.

When one run holds several of errand's own entries, each says a line as it ends
( `PASS solve  12 ms · residual 0.003518` ), its numbers short ( about four digits ); the run's record
keeps them whole.

## Environment variables

Read by errand, from the shell a command is typed in or from the machine's surroundings:

| | |
|---|---|
| `ERRAND_KEEP_ALIVE` | seconds an agent stays with nothing to do. Default 900 |
| `ERRAND_DECLARE_PYTHON` | the Python that reads the project's files — [Installing](/guide/installing) |
| `ERRAND_CACHE_DIR` | where errand's store is on this machine, instead of `~/.cache/errand` ( its instances are in it ). In a project, `errand.local_store` says it here and a `Store` layer after an `Ssh` over there; or your shell profile there — [where errand writes](/guide/storage#the-per-user-directory-cache-errand) |
| `ERRAND_INSTANCE` | another errand beside the one in use ( `main` ): everything of errand's has its name, here and on the machines it reaches; `errand instances` lists them — [another errand](/guide/storage#another-errand-beside-the-one-in-use-errand-instance) |
| `ERRAND_OUTPUTS_DIR` | the project's `errand-outputs/` elsewhere, on this machine — [where errand writes](/guide/storage#the-project-errand-outputs) |
| `ERRAND_WARM` | `0`: every session a Python started anew, even with a [`Preload`](/guide/layers/preload) |
| `ERRAND_OPEN` | `1`: each run's page opened in the browser as it starts, as `-O`; `0`: not even under `errand.project( open = True )` |
| `ERRAND_OUTPUT` | `plain`: every run's output as `--plain` gives it. No other value is read |
| `ERRAND_NO_QUEUE` | set: every run started from there does not wait, and does not hold, as `--no-queue` |
| `ERRAND_NO_BROWSER` | set: nothing is opened in a browser ( `errand web`, `open`, `-O` ); the address is printed. Nothing is opened over ssh either |
| `ERRAND_EDITOR` | the command the page opens a file in ( `code -r` ), the path added, with the line as that editor takes it, or where `{file}`, `{line}`, `{col}` say. Else `$VISUAL` or `$EDITOR` when it opens its own window, else the first of `code`, `cursor`, `zed`, `subl` found, else the system's |
| `ERRAND_NO_INTERNET` | set: this machine is said to have no way out. Nothing is downloaded there: what a run fetches is asked of the machine the work came from ( a `file:` URL still works ) |
| `ERRAND_SHARED` | `1`: this machine is shared with others: what errand keeps there goes sooner, and no port is kept by the system. `0`: it is not. Unset: a machine with Slurm is. `Ssh( shared = … )` sets it there |
| `ERRAND_SSH`, `ERRAND_SCP` | the programs errand reaches other machines with, instead of `ssh` and `scp` |
| `ERRAND_QEMU` | the QEMU that boots a [`Windows`](/guide/layers/windows), instead of `qemu-system-x86_64`; with it, no acceleration is looked for ( a stand-in, for tests ) |

Set by errand for a run, besides those of [What a run is handed](/guide/protocol#what-a-run-is-handed):

| | |
|---|---|
| `ERRAND_ROOT` | the project's root where the run runs: its place, on another machine |
| `ERRAND_RANKS` | how many MPI processes the run is ( `--ranks`, `ranks =` ); 1 otherwise |
| `ERRAND_ENTRY` | `file::name`, the entry of errand's own that is running, in its process |
| `ERRAND_ALLOCATION` | the job id, inside an allocation errand holds ( [Slurm](/guide/layers/slurm) ): the allocation is the machine, and errand's queue shares it out |
