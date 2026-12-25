# Your machines

Where work runs is written once, for whoever uses the machines: in your own file,
`~/.errand/errand-conf.py`, or one above your projects. A project never names them.

```python
# ~/.errand/errand-conf.py
from errand import add_machine, add_partition, Ssh, Slurm, Partition

add_machine( "lmo", access = Ssh(), store = "/data/errand" )
add_machine( "gpu-box", access = Ssh( hostname = "box.lab.example", user = "me" ) )

add_machine( "lab", access = Ssh( hostname = "login.lab" ), store = "/work/$USER/errand", computes = False )
add_partition( "lab-h100", access = Slurm( "lab", partition = "h100", account = "proj@h100", time = "2:00:00" ) )
```

Then the environment of the project, which does not say where it runs, goes there:

```bash
errand run --env train --on lmo python train.py      # the environment `lmo-train`
errand run --on lmo,gpu-box --grid=, python t.py     # the default environment, on each
errand envs                                          # lists the machines too; `errand envs --on lmo` what is on it
```

`<machine>-<env>` names the pair; an environment the project declared under that name is used as
written. [ADR 0052](https://github.com/errand-run/errand/blob/main/docs/adr/0052-a-machine-is-declared-once-an-environment-runs-on-it.md).

## A machine

| | |
|---|---|
| `access` | how it is reached: `Ssh( )` ( [Over ssh](./ssh) ), or `Partition( "name" )` for a node of a partition. None: this computer |
| `store` | the directory errand keeps its files in, over there ( `~/.cache/errand` by default ) |
| `hardware` | what it has: `Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" )`, `Cpu( 64, "avx2" )` |
| `tools` | what is installed on it: `Apptainer`, `Singularity`, `Module`, `Qemu`, `Compiler`, `Sudo`, `Apt`, `Dnf`, `Brew` |
| `computes` | `False`: a front, where nothing runs |
| `vars` | variables of everything that runs there; the project's win |
| `via` | `"image"` or `"direct"`: [how errand gets there](./means#choosing-the-means) |
| `builds` | `False`: images are not made here |

`Ssh( )` goes to the machine's name; `hostname`, `user` and `jump` say otherwise, and `jump` may name
one of your machines. A machine reached through another, by a jump or a partition, takes what that one
says of `store`, `tools`, `via` and `vars`, unless it says otherwise.

## Clusters

A cluster is a front, its partitions, and its nodes:

```python
add_machine( "lab", access = Ssh( hostname = "login.lab" ), store = "/work/$USER/errand", computes = False )
add_partition( "lab-nodes", access = Slurm( "lab", time = "2:00:00" ) )
add_machine( "node*", access = Partition( "lab-nodes" ) )                 # node21, node22…: --on node22
add_machine( "node22", hardware = [ Gpu( ram = "46G" ) ] )               # what you say of it wins
add_partition( "lab-h100", access = Slurm( "lab", partition = "h100", account = "proj@h100" ) )
add_machine( "desk", access = Ssh( jump = "lab" ) )                      # by ssh, through the front
```

A partition is nodes alike that the scheduler chooses among: `--on lab-h100` takes one, `--nodes 2`
two. A name with a `*` stands for each node it matches; one declared by its own name completes it.
`computes = False` is a front: `--on lab` takes the first machine reached through it that has what the
run takes and what its environment needs, in the order of the file; for a name with a `*`, its
partition, where the scheduler chooses. See [Slurm clusters](./slurm).

## Which machine takes it

An environment named on the command that does not say where it runs, and that this machine cannot
take ( an image where none runs, Windows, a card ), goes to the first machine of your file that can,
and errand says which and why:

```text
wheels goes to lmo: here, the image manylinux goes where images run
```

`errand setup --env wheels` prepares it there.

## What errand sees

A machine is asked what it has. errand writes what it sees in the file that declares it, between two
marks, and writes it again when it sees otherwise; a node behind a scheduler is seen when a run
arrives there, and one a `*` stands for gets a line of its own:

```python
add_machine( "node22", hardware = [
    Gpu( ram = "46G", cuda = "?" ),                                    # yours: the first of each kind wins
    # ---- written by errand ----
    Gpu( 2, arch = "sm86", ram = "48G", cuda = "13.2" ),
    Cpu( 64, "avx2" ),
    # ---- end ----
] )
```

What is outside the marks is yours, and wins: move a line out of them to correct it. A `"?"` asks
errand to write what it sees in its place; removing the marks and what is between them, to look again.

In `tools`, errand writes what it found of each program it makes use of: where it is, its version, and
how apptainer builds an image there, in a namespace of your own ( `fakeroot` ), as root through
`sudo`, or not at all ( `none` ). `Sudo()` says sudo runs there without a password, `Apt()`, `Dnf()`
or `Brew()` what installs the system's packages; errand installs nothing by itself, it says what to
type where something is missing: `lmo has no qemu: sudo apt install qemu-system-x86 qemu-utils`.

```python
add_machine( "lmo", access = Ssh(), store = "/data/errand", tools = [
    # ---- written by errand ----
    Apptainer( path = "/usr/bin/apptainer", version = "1.4.1", build = "fakeroot" ),
    Qemu( path = "/usr/bin/qemu-system-x86_64", version = "8.2.2" ),
    Sudo(),
    Apt(),
    # ---- end ----
] )
```

The cluster's modules and each machine's compilers are seen too: see
[How errand gets there](./means).

## Lists of layers

A machine used to be written as a list, `errand.machines[ "lmo" ] = [ Ssh( host = "lmo" ), … ]`. errand
still reads it, and will stop: write `add_machine`.
