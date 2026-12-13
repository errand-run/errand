---
status: accepted
date: 2026-12-11
amends: 0032
---

# errand reads chan, it does not invent it

n3, the compiler of the language TL ( `~/Projects/tl24` ), wanted errors that are rich and that read raw: a message, a position with
the source under it, notes, help, a call stack. It writes them as lines `name | value` with nesting by indentation. Hugo, 11/12/2026:
that format is universal and lives in its own project, **chan** ( `~/Projects/chan`: `SPEC.md`, a Python reference, conformance
vectors, a schema per kind ); errand only **shows** it ( `errand web` ) and **helps** with it ( `errand.lib`, in Python, JavaScript,
C++ ... ).

## What goes through chan, and what does not

errand multiplexes several things on what a run says ( ADR 0010, 0016, 0032 ). The rule: **what a program says to a person goes
through chan; what a program says to errand stays what it is.**

| what | how, before and after | |
|---|---|---|
| a run's own output ( `output.txt`, stdout, stderr ) | as written; chan lines are text like any other, and errand never rewrites one | **chan**: a program prints `error[n3] \| …`, errand draws it |
| a program's errors, warnings | plain text | **chan**, kind `error` ( `schemas/error.md` ) |
| a program's progress `step \| …` / `done \| 2/200` | plain text | **chan**, kind `step`: a bar and its facts in the console |
| any other thing a program wants to show ( a table, a stack, a result ) | plain text | **chan**, any kind: errand draws an unknown kind as a folding tree |
| `errand.step` ( the journal `steps.jsonl`, `$ERRAND_STEPS` ) | JSON lines, dated, merged at 10 Hz, read by the agents | **stays**: it is what the TUI, the page's bar, the curves and the estimated end read |
| `errand.view`, `errand.result`, `errand.require`, `$ERRAND_PROC_DIR` | files, variables, one command ( ADR 0032 ) | **stays**: errand's protocol, not a message to a person |
| the marks between a session and its driver ( `\x1eerrand-op …`, `errand.row`'s OSC ) | errand's own channel on the same bytes | **stays**: it is read by errand, never shown |
| errand's own words and failures ( `NOT RUN`, a refusal, a conflict ) | text drawn by the side that drives ( ADR 0016 ) | **stays for now**; `error[errand]` on the error output would give them the same display: to decide |

So the journal is not replaced: a journal line carries `t`, curves and scales that chan's text values have no use for; a chan
`step` carries what a person reads. The two do not meet: a chan `step` printed by a program draws a bar in the console, and does
**not** feed the run's head, the TUI or the curves ( reading chan lines in `output.txt` to feed the journal would put a parser on
every agent; not done, nothing asked it ).

## What errand does

- **It does not define the format, nor its drawing.** Both are chan's ( `~/Projects/chan`: `SPEC.md` with its `Display` section, the
  schemas, the vectors, and a renderer in each language ). errand takes copies, byte for byte, and a test of each says when the one
  beside it differs ( chan has no package to depend on yet ): `lib/errand/chan.py` is `chan.py`, `lib/node/chan.cjs` is `js/chan.js`,
  `lib/tests/chan/cases.json` is `vectors/cases.json`.
- **`errand.lib`, Python**: `errand.chan` ( `parse`, `encode`, the incremental `Parser`, `item` ). `lib/tests/test_chan.py`, run by
  errand, passes the vectors. chan's `chan_render.py` is not copied: nothing in errand draws in Python.
- **`errand.lib`, JavaScript**: `lib/node/chan.cjs`, one classic script with chan's whole API ( parse, encode, `Parser`, `item`,
  `renderRecords`, `renderText`, `renderStream`, `CSS` ). The Node library imports it ( `import { chan } from "errand-lib"` ), and
  the program puts the same file in the page of `errand web`, which serves no script but itself ( its Content-Security-Policy ).
  `lib/node/test-chan.js` passes the vectors, draws an error, and checks the copy.
- **`errand.lib`, C++**: chan has its own header ( `cpp/` ). errand does not carry a copy: a run's build line could name it
  the day a program wants it.
- **The run is told** that records are drawn: `CHAN=1` in its surroundings ( chan's convention, `SPEC.md`, "Who writes records,
  who draws them" ), unless a value is already there. A program such as n3 writes records only then ( 13/12: the first trial drew
  nothing, n3 had written its console form ).
- **The terminal** ( 13/12 ): what a run writes is drawn there as in the page, behind the gutter, by chan's Go port
  ( `internal/chanlib`, `chan/go` byte for byte, a test says when it differs; `internal/draw/chan.go` reads the stream ). A record
  is drawn when the next begins, or once the run has been quiet 200 ms; a line that may be a row is held until it is whole, for
  the same time at most. Off a drawn terminal ( a pipe, `--plain`, `ERRAND_OUTPUT=plain` ) the bytes go as written: chan is read
  raw. Positions are not links there yet.
- **`errand web`**: the console of a run is read as chan, line by line as it grows. A line that is not in the format stays text, in
  the same block as before, with the program's own colours. The records are drawn by chan's HTML renderer
  ( `chan.renderRecords( records, "html", {} )` ) and its stylesheet ( `chan.CSS` ): an `error` as `file:line:col: error[code]: message`
  with its source and the span underlined, notes, help and the call stack under it, a `step` as a bar, `stdout` as text, any other
  kind as a tree; every block folds. What errand adds is the page's own: each fold has a key, and one opened or closed by hand
  stays so while the console grows; a position is `a.at` with `data-at="file:line:col"`, opened in the editor ( below ).

## A position opens in the editor ( 13/12 )

Hugo, on a first try: "Il n'est pas possible de cliquer sur les fichiers avec ligne et colonne." Settled on pages the same day
( `rapports/clic-sur-les-fichiers.view`, `clic-ce-que-je-retiens.view` ):

- **A click opens the file of the project on this machine**, at that line, also for a run that ran elsewhere: a relative path
  is read from where the run's command started, which the record now says ( `cwd` ), from the project's root here.
- **The source may have changed.** The record's `source` lines are compared with the file: same ( nothing said ), moved
  ( the new line is said and opened ), changed ( `⚠`, the nearest line is opened ), not here ( dimmed, the click copies ).
- **What a run prints is not trusted**: only a file under the run's project, symbolic links followed, is read or opened; the
  editor's command is the person's, never the record's, started without a shell; the request is the page's own POST, with its
  token and its origin. ADR 0049 is about what a view may write, and is not touched: nothing is written.
- **The editor**: `$ERRAND_EDITOR`, else `$VISUAL` or `$EDITOR` when it opens a window of its own, else VS Code, else
  `cursor`, `zed`, `subl`, the system's. An editor of the terminal cannot be opened by a server: VS Code instead, and said.
- **On the terminal**, a position whose file is here is an OSC 8 link ( `vscode://file…`, `CHAN_LINK` for another address ),
  without comparing the source.
- **Later**: at a run's end, errand keeps in its record the files its output names, so that a position offers "as it was at
  the run" and the differences. Not done.

`internal/page/places.go` ( the file and the line ), `editor.go`, `cmd/errand/links.go`.

## For `errand.step`

Nothing changes: no call, no file, no variable. A program that prints chan `step` lines beside its `errand.step` calls shows two
bars; a program that wants one chooses. The ADR 0032 protocol is unchanged: chan is what a program says in its output, and the
output was always the program's.

## Done, 2026-12-11, and 2026-12-13

`lib/errand/chan.py`, `lib/node/chan.cjs`, `lib/tests/chan/cases.json`, their tests ( Python by errand: 4 pass; Node, by errand:
10 vectors and a drawn error ), the page of `errand web` ( `internal/page/page/page.html`, `chan.cjs` put in by `internal/page/web.go`
from `lib.ChanJS` ). The first drawing on 2026-12-11 was errand's own, in the page; on 2026-12-13 chan had its renderers, and the
page's was removed for chan's. Tried for real: a run of errand whose output holds n3's `09_stack.tl` ( an error with notes, help and three frames )
and `13_errors_swallow_what_depends_on_them.tl` ( two errors ), a `step`, a `stdout` of two lines and a kind errand does not know,
among plain lines, drawn in the browser. Not tried: a run on another machine ( the page reads the same console ), a console long
enough for the 400-line window to cut a record in two ( its tail is then drawn as a record of its own ).
