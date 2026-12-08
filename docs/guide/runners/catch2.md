# Catch2

```python
Catch2( dir = None, pattern = "test_*.cpp", build = None,
        binary = None, args = ( ), zones = None )
```

A source is **one run of its binary**. `build` runs during the preparation, in the place the binary
will run, and a build that fails stops the command before anything runs.

```python
# errand-project.py
errand.runners.replace( errand.Catch2( dir = "cpp", build = "make -C cpp" ) )
# or
errand.runners.replace( errand.Catch2( dir = "cpp", build = "cmake --build build", binary = "build/{stem}" ) )
```

| | |
|---|---|
| `dir` | the directory its sources must be under. Default: anywhere |
| `pattern` | which of them are suites. Default `test_*.cpp`; a source must also mention catch |
| `build` | the command **you** already build with, or a list of them, run in order. Runs once, during the preparation |
| `binary` | where a source's executable lands. `{stem}` is the source's name, `{dir}` the runner's `dir` ( the source's directory when there is none ). Default: beside it, without the extension |
| `{build_dir}` | in `build` and `binary`: this environment's own [build directory](/guide/caching#build-directories) ( `errand.configure( build = … )` moves it ). The build also gets it as `ERRAND_BUILD_DIR` |
| `args` | extra arguments passed to the binary |
| `zones` | where its tool writes outside the run's directory: `{ "/htmlcov": "back" }`. See [What a tool writes elsewhere](./#what-a-tool-writes-elsewhere) |

`::spec` is a Catch2 test spec, handed to the binary as it is written: `::adds`, `::mult*`,
`::[math]~[slow]`. The run's record holds the cases that passed and failed, the assertions, and the
numbers of Catch2's own benchmarks.

`build` runs **once before any run of that runner**, in the environment the entries run in: not
once per file, and not once per process under `-j`, which would have several of them writing the
same binary at the same time. Leave it out if something else already built them. errand compiles
nothing itself.


## Example: a CMake build, then the binaries

[`examples/04-catch2`](https://github.com/errand-run/errand/tree/main/examples/04-catch2) is two Catch2
suites built by an ordinary `CMakeLists.txt`, one binary per `tests/test_*.cpp`:

```python
# errand-project.py
errand.runners.replace( errand.Catch2(
    dir     = "tests",
    build   = [ "cmake -S . -B {build_dir} -DCMAKE_BUILD_TYPE=Release",
                "cmake --build {build_dir} --parallel" ],
    binary  = "{build_dir}/{stem}",
) )
```

`errand run` compiles first, then runs:

```text
  build: cmake -S . -B /home/me/.cache/errand/main/projects/04-catch2/caches/build/local/main -DCMAKE_BUILD_TYPE=Release
  build: cmake --build /home/me/.cache/errand/main/projects/04-catch2/caches/build/local/main --parallel
  2 runs
▸ laptop
  ▸ tests/test_edges.cpp::*
    ↗ file:///home/me/.cache/errand/main/projects/04-catch2/runs/tests/test_edges.cpp/2026-12-01_11h02m07-local@laptop/
    │ PASS tests/test_edges.cpp::*  9 ms · 3 passed · assertions 3
▸ laptop
  ▸ tests/test_stats.cpp::*
    ↗ file:///home/me/.cache/errand/main/projects/04-catch2/runs/tests/test_stats.cpp/2026-12-01_11h02m07-local@laptop/
    │ PASS tests/test_stats.cpp::*  1.9 s · 5 passed · mean_10k_ns 9079.9 · median_10k_ns 9371.57 · assertions 6
==============================================
  all good
```

The binaries write their report to the run's directory, and nothing on the terminal.

- The build is part of the **preparation**: it runs once for the command, before any test starts,
  in the place the tests run. Its output is kept, not shown. If it fails, nothing runs, and the end
  of what it wrote is shown.
- `{build_dir}` is the environment's own [build directory](/guide/caching#build-directories): two environments never share a binary.
- Deciding what to recompile is CMake's job: the second command's build is quick.
- To compile in one allocation and run in another, give the preparation its own layers:
  [Preparing, then running](/guide/environments#preparing-then-running).

The record of `tests/test_stats.cpp` holds what the binary reported, Catch2's benchmarks included:

```yaml
results: { mean_10k_ns: 9079.9, median_10k_ns: 9371.57, assertions: 6, passed: 5, failed: 0, skipped: 0 }
```
