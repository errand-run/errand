# Missing

```python
Missing( what, hint = None )
```

An environment this machine cannot reach, declared anyway so that it says why.

```python
errand.envs[ "mylib-macos" ] = errand.Env( [
    errand.Missing( "a Mac reachable by ssh", hint = "name one in ~/.errand/errand-conf.py ( `mac_host = \"...\"` )" ),
] )
```

It is what a [package that provides environments](../environments#environments-a-package-provides)
declares, instead of nothing, when there is no way to the place from here: a host nobody named, a
tool that is not installed. Declaring nothing would leave the user with
`no environment named mylib-macos`. This says what is lacking ( `what` ) and what to write where
( `hint` ).

```bash
errand envs
```

```text
  mylib-linux      ok           apptainer:mylib.sif  cuda
  mylib-macos      missing      missing: a Mac reachable by ssh
```

Asked for, by name ( `--env mylib-macos` ) or by a tag it has, it runs nothing there,
and says why. The other environments of the command run, and the command fails:

```text
errand: the environment mylib-macos: needs a Mac reachable by ssh
  name one in ~/.errand/errand-conf.py ( `mac_host = "..."` )
```

## What only the place can tell

`Missing` is for what can be told from here. Whether `apptainer` is installed on the machine an `Ssh`
leads to can only be told over there. Before it builds an image, errand checks there what the build
needs: `Apptainer` its executable; `Docker` and `Podman` their engine, and that it answers. A check
that fails ends the run, saying what is lacking and where:

```text
errand: on build-box: apptainer, not found ( apptainer:mylib.sif )
```

A layer that boots a [virtual machine](./windows) says what the machine that boots it lacks: QEMU, KVM.
