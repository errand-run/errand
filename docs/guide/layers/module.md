# Module

```python
Module( "gcc/13", "cuda/12" )
Module( "nvhpc-cuda", gives = Cuda( "12.8" ) )
```

Lmod or environment modules: how a cluster picks a toolchain. The command runs as
`module load gcc/13 && module load cuda/12 && exec …`.

`module` is a shell function, not a program, so the layer goes through a login shell of bash ( `bash -lc` ) for
it to exist at all: on Debian `sh` is dash, which cannot read the modules' profile.

In a machine's `tools`, a module says what the machine has: errand writes there those it sees, and takes from them
a language one of them gives ( Julia, Rust, CUDA ), by its name or by what `gives` says ( see
[Machines](../environments#machines) ).
