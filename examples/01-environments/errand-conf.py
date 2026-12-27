"""What errand knows of this project: what its work needs, and where it may run.

Ordinary Python. There is no entry point to call and nothing to return: `add_env` and `add_machine` keep what they are
given. Machines are yours rather than the project's, so they usually go in `~/.errand/errand-conf.py`, read before this
file; they are here because this IS the example.
"""
import errand

errand.project(
    src = [ "src" ],           # prepended to every child's PYTHONPATH
)

# Shared pieces are shared with plain Python. There is no second mechanism for this, and none is wanted.

PIP = [ "numpy", "matplotlib" ]


# --- what the work needs ----------------------------------------------------
#
# A module per language or tool. The first environment declared is the default. Nothing says where it runs, nor who
# installs it: errand finds that on the machine it goes to.
#
# What is not a module is a TAG: what this environment is. Nothing declares them in advance -- every name used here
# becomes a flag of its own ( --driver, --cuda ), and an environment that omits one matches any value of it.

errand.add_env( "local",
    errand.Python( "3.13", pip = PIP ),
    driver = "cpu" )

# It needs a card, and a run on it takes 75 % of one when the command says nothing else.
errand.add_env( "gpu",
    errand.Python( "3.13", pip = [ *PIP, errand.when( "cuda >= 13", "jax[cuda13]", otherwise = "jax" ) ] ),
    errand.Gpu( share = "75%" ),
    driver = "cuda", cuda = True )

# Windows is a need like another: errand boots it in a virtual machine, on a machine that has QEMU.
errand.add_env( "windows",
    errand.Python( "3.13", pip = PIP ),
    errand.Cpp( 23 ),
    system = "windows",
    driver = "msvc" )


# --- what the machines allow ------------------------------------------------
#
# `--on NAME` puts an environment on one. errand looks at what it has ( processor, cards, tools ) and writes it here.

errand.add_machine( "gpu-box", access = errand.Ssh() )

# A cluster: its front, where nothing runs, and the nodes its scheduler chooses among.
errand.add_machine( "hpc", access = errand.Ssh( hostname = "login.hpc" ), store = "/scratch/me/errand", computes = False )
errand.add_partition( "hpc-gpu", access = errand.Slurm( "hpc", partition = "gpu", time = "2:00:00" ) )
