# Cargo

```python
Cargo( manifest = None, args = ( ), release = False, target_dir = "{build_dir}/target", zones = None )
```

One run **per test target**; its file is the target's source root, and its crate the nearest
`Cargo.toml` above it, or `manifest` when given. The targets are told by cargo's own layout, from
the directory of that `Cargo.toml`: `src/lib.rs` ( `--lib` ), `src/main.rs` and `src/bin/*.rs`
( `--bin` ), `tests/*.rs` ( `--test` ). No cargo is asked, so collecting costs nothing.

```python
# errand-project.py
errand.runners.replace( errand.Cargo( manifest = "rust/Cargo.toml" ) )
```

Naming a single test still works: the `::name` part becomes the filter `cargo test` takes after
`--`.

There is no `build` to declare: the runner compiles every test target during the **preparation**,
with `cargo test --no-run`, once per crate, in the place the tests run. The run phase only runs
what was built. Cargo builds into this environment's own directory, `{build_dir}/target`
( `CARGO_TARGET_DIR` ), in both phases, so two environments never share a binary.
`target_dir = None` leaves it to cargo ( `target/` ).

| | |
|---|---|
| `manifest` | the `Cargo.toml`, relative to the project root. Default: the nearest one above each file |
| `args` | extra arguments to `cargo test`, before `--` |
| `zones` | where its tool writes outside the run's directory: `{ "/htmlcov": "back" }`. See [What a tool writes elsewhere](./#what-a-tool-writes-elsewhere) |
| `release` | build and test with `--release` |
| `target_dir` | where cargo builds. `{build_dir}` is the environment's own [build directory](/guide/caching#build-directories) |

What is written after the target goes after `--`: `errand run src/lib.rs::many --ignored` is
`cargo test --lib -- many --ignored`. The record holds what cargo reported, test by test, and its
counts: `results: { passed: 3, failed: 0, skipped: 1 }`, an ignored test being a skipped one.

## Example

[`examples/05-cargo`](https://github.com/errand-run/errand/tree/main/examples/05-cargo) is a crate with
unit tests in `src/lib.rs` and an integration test in `tests/coverage.rs`, two test targets:

```text
  build: env 'CARGO_TARGET_DIR=/home/me/.cache/errand/main/projects/05-cargo/caches/build/local/main/target' 'cargo' test --no-run --manifest-path 'Cargo.toml'
  2 runs
▸ laptop
  ▸ src/lib.rs::*
    ↗ file:///home/me/.cache/errand/main/projects/05-cargo/runs/src/lib.rs/2026-12-01_10h56m39-local@laptop/
    │      Running unittests src/lib.rs (/home/me/.cache/errand/main/projects/05-cargo/caches/build/local/main/target/debug/deps/intervals-61757a7b3ff09660)
    │ running 4 tests
    │ …
    │ test result: ok. 3 passed; 0 failed; 1 ignored; 0 measured; 0 filtered out; finished in 0.00s
    │ PASS src/lib.rs::*  170 ms · 3 passed · 1 skipped
▸ laptop
  ▸ tests/coverage.rs::*
    …
    │ PASS tests/coverage.rs::*  178 ms · 2 passed
==============================================
  all good
```
