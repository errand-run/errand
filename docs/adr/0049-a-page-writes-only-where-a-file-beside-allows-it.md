---
status: accepted
date: 2026-12-04
amends: 0017, 0018, 0026
---

# A page writes only where a file beside the target allows it

Hugo answers his Claude sessions on pages: each answer is a directory ( `*.view` ) with an `index.html`, questions at the
end, and a Send button whose round lands in a file the waiting session reads. The `page` skill served these with its own
small server ( port 8793, every `*.view` of `$HOME`, one `POST /api/answers` ). errand already serves directories as they
are ( `errand open DIR`, `errand.Static`, ADR 0017 §5 ), always runs on the Mac, and serves run pages: one server is enough.
What errand's views could not do is take anything back: their files are read only.

Hugo, 04/12: a page may write into a file only if that file exists and an authorization file next to it says on what
terms ( once or not, a size limit, … ); images sent now and then go into directories, on the same terms.
( `rapports/pages-de-reponse.view`, 2026-12-04 )

A second fault came with it: an otrec page linked runs by `http://127.0.0.1:20501/r/<run directory's name>`, and each link
stayed on "the run starts …". `/r/` took the run's ident, a hash of its path ( `runinfo.RunIdent` ), or its id; the name of
its directory matched neither.

## Decision

### Writing is allowed by a file beside the target

**A view's page may write to a target, a file or a directory in the view, only when the target exists and a file
`<target>.errand-post` stands beside it.** Both are written by whoever made the page; errand never creates either. Removing
the `.errand-post` file withdraws the right; `ls` shows what may be written.

The file is data, in the grammar of `.errand` ( ADR 0047 ): one word per line with its values, comments after `#`. A word
errand does not know refuses every post to that target, and the refusal names the file and the line.

| word | meaning |
|---|---|
| `append` | a file target: the body is added at its end, under a lock |
| `replace` | a file target: the body replaces its content, written whole ( temporary file, then rename ) |
| `new` | a directory target: each post makes a new file there, named by errand ( date, then the sent name cleaned ), never overwritten |
| `max SIZE` | the most one post may carry ( `64k`, `20M` ); defaults: 64k to a file, 10M per file to a directory; errand's ceiling: 100M |
| `count N` | a directory: how many files it may receive in all |
| `types EXT …` | a directory: the extensions it takes ( `png jpg pdf` ) |
| `once` | after the first post accepted, the file is renamed `<target>.errand-post.used`: the right is spent |
| `for DURATION` | the right ends that long after the `.errand-post` file's date ( `14d`, `2h` ) |

A file target takes `append` or `replace`, a directory target `new` ( the default for each is `append` and `new` ).

### The post

`POST <view>/.errand/post/<path in the view>`, on the view's own address ( its token path ): the body is the content, raw.
To a directory, `?name=<sent name>` gives the name to clean. The answer is `{ "path": <path in the view>, "bytes": n }`, or
an error saying which rule refused.

Refused: a request whose `Origin` is not the views' address; a target or a `.errand-post` that resolves outside the view, or
through a symbolic link; a name that is hidden ( `.` first ) or ends in `.errand-post`; a body over its `max` ( cut before it
is read ); a view served from a copy of a directory of another machine ( `views/<id>` in errand's cache ): the post would
not reach where the page was made. Forwarding it to that machine's agent is for later.

### What was posted is written down, and waited for

Every post accepted adds one JSON line to `<view>/.posted`: `{ "t", "target", "path", "at", "bytes" }` ( `at`: where an
append began ). `errand posted DIR [TARGET …]` blocks until the next post to one of the targets named ( any target when
none is ), then prints it: the text added to a file, or the path of a file received, and returns. Which targets wake whom
is the caller's choice: a page sending images then text waits on the text alone.

### Opening, and links to runs

`errand open DIR [--app NAME]` registers the view, opens it ( in that application on macOS ), and prints its address. The
address it opens carries a one-use code: the views' server spends it, gives the browser the cookie of errand's page ( a
cookie is per host, not per port ), and goes to the same address without it. A link from a view to errand's page then
asks for no token.

`/r/<x>` takes, beside the ident and the id, **the name of the run's directory** and its path relative to the outputs; when
several runs match, the latest started. A view links a run by a relative address, `.errand/run/<name>`, which the views'
server sends to `/r/<name>` on the page's port: the link does not depend on the port, nor on the machine it is read on.

## Considered options

- **Lines in the view's `.errand`** ( `post reponses.md append max 64k` ): one file, but not beside the target, and `.errand`
  is about pushes.
- **The authorization alone, the target made by errand**: an orphan `.errand-post` would create files.
- **A post of text wakes, images do not**: a rule to remember; the waiter names what it waits for instead ( Hugo ).
- **Multipart forms**: one raw body per file is simpler on both sides; a page sends its files one by one.
- **Keeping `page.py`'s server**: two servers, two tokens, and run links that need errand's cookie anyway.

## Consequences

The `page` skill keeps building pages ( `Page`, `fold`, `ask`, `figure` ); its server goes. It writes `reponses.md` and
`reponses.md.errand-post` ( `append`, `max 64k` ), `pieces/` and `pieces.errand-post` ( `new`, `max 20M`, `count 40`,
`for 14d` ); each question takes the files dropped on it, pasted, or chosen by its (+), and the page's script sends them
before the text, which lists them under their question; `open` and `wait` become `errand open` and
`errand posted DIR reponses.md`.
Older `*.view` directories open with `errand open`, read only.

Any errand view may use the same rule: a run can lay a `.errand-post` and wait for a person's decision on its page.

## Steps

1. `internal/page/post.go`: the `.errand-post` grammar, the checks, `append` / `replace` / `new`, `.posted`; the route in
   `static.go`; tests.
2. `errand posted`; `errand open --app` and its one-use code; `.errand/run/<name>`; `/r/` by directory name ( `runKey` ).
3. The guide ( `serve.md` ), this ADR's line in the index; the `page` skill on errand; Hugo's `CLAUDE.md` once it holds.
