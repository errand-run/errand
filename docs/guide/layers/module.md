# Module

```python
Module( "gcc/13", "cuda/12" )
Module( "nvhpc-cuda", provides = [ Cuda( "12.8" ) ] )
```

Lmod or environment modules: how a cluster picks a toolchain. The command runs as
`module load gcc/13 && module load cuda/12 && exec …`.

`module` is a shell function, not a program, so the layer goes through a login shell of bash ( `bash -lc` ) for
it to exist at all: on Debian `sh` is dash, which cannot read the modules' profile.

In a machine's `tools`, a module says what the machine has: errand writes there those it sees, with what those it knows
provide, loaded once, and takes from them a language ( Julia, Rust, CUDA ). `provides = [ ]` is a module that provides
nothing; unsaid, in one you write, its name says it ( see [Machines](../environments#machines) ).
