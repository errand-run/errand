"""What errand knows of this project: where it runs, and the little it needs to be told of how.

Ordinary Python. There is no entry point to call and nothing to return: `errand.envs` holds what
you put in it. What is yours rather than the project's -- your machines, your accounts -- goes in
`~/.errand/errand-conf.py`, read before this file; it is all here because this IS the example.
"""
import errand

# This directory is a project. What is said here is true of it only, whereas the environments
# below are known, by their names, to whatever is under this directory.

errand.project(
    src = [ "src" ],           # prepended to every child's PYTHONPATH
)

# Shared pieces are shared with plain Python. There is no second mechanism for
# this, and none is wanted: a list is a list.

CUDA = [
    errand.Apptainer(
        image  = "containers/cuda.sif",
        recipe = "containers/cuda.def",   # what to (re)build the image from
        flags  = [ "--nv" ],
        pip    = [ "jax[cuda13]" ],       # installed INTO the container
    ),
]

# A layer may read the tags that were SELECTED rather than fix a value, with a
# default for when nothing asked. Without this there would be a `local32`
# beside every `local` and a `gpu32` beside every `gpu`, with the precision
# written twice in each -- once to be matched by `--fp`, once to be handed to
# the child process.

FTYPE = [ errand.Vars( lambda t: { "DEMO_FTYPE": f"FP{ t.get( 'fp', '64' ) }" } ) ]


# --- the environments -------------------------------------------------------
#
# The first one declared is the default; `default_env = "gpu"` in `errand.project` says otherwise.
#
# Keyword arguments are TAGS: what this environment is. Nothing declares them
# in advance -- every name used here becomes a flag of its own (--driver,
# --cuda, --fp), and an environment that omits one matches any value of it.
#
# Nothing says `fp` below: an environment that does not mention a dimension
# covers every value of it, so `--grid=, --fp 32,64` is two runs in ONE environment.
# `cluster` pins it, and is therefore not selected by `--fp 32`.

errand.envs[ "local" ] = errand.Env(
     [ errand.Micromamba( "demo", python = "3.13", requirements = "requirements.txt" ) ] + FTYPE,
     driver = "cpu" )

errand.envs[ "gpu" ] = errand.Env(
     CUDA + FTYPE,
     driver = "cuda", cuda = True )

# The same idea where apptainer does not exist -- a mac, a laptop without root.
# Only the layer changes: same tags, same fingerprint, same output paths.

errand.envs[ "boxed" ] = errand.Env(
     [ errand.Docker( image = "errand-demo:1", recipe = "containers/Dockerfile" ) ] + FTYPE,
     driver = "cpu", boxed = True )

# A remote machine is not a separate concept. `Ssh` first, then the same
# layers as anywhere else -- they run over there instead of here.

errand.envs[ "box" ] = errand.Env(
     [ errand.Ssh( host = "gpu-box" ) ] + CUDA + FTYPE,
     driver = "cuda", cuda = True, remote = True )

# ...and a batch system is one more layer, not a separate mode. `--batch`
# turns the `srun` below into an `sbatch`; everything else is unchanged.

errand.envs[ "cluster" ] = errand.Env(
     [ errand.Ssh( host = "login.hpc", store = "/scratch/me/errand" ),
       errand.Slurm( partition = "gpu", gpus = 1, cpus = 16, time = "2:00:00" ) ] + CUDA + FTYPE,
     driver = "cuda", cuda = True, fp = "64", remote = True )

# A machine errand installs and boots is one more layer too. Windows wants an
# x86-64 host with QEMU, which a mac on ARM is not: an `Ssh` in front of it
# boots it over there instead, and the layers keep their order -- ssh around
# the virtual machine around the command. Everything is decided here and done
# over there through ssh; `build` comes back all the way here.
#
#     errand setup --env windows                   # once, over there: 20 to 60 minutes
#     errand run --env windows cmake -B build -G Ninja
#
# A driver of its own, so that `--driver cpu` does not sweep it into a
# benchmark: a virtual machine takes commands, not entries, for now.

errand.envs[ "windows" ] = errand.Env(
     [ errand.Ssh( host = "lmo", store = "/data/errand" ),
       errand.Windows( fetch = [ "build" ] ) ],
     driver = "msvc", remote = True )
