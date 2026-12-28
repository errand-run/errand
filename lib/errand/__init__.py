"""errand's Python: what a project declares ( `errand-conf.py` ), and what a run written in Python says ( ADR 0032, 0034 ).

What launches, waits, carries and records is a program ( `cmd/errand` ); this package is what it asks of Python. A file of
work imports from here and nothing else, and finding the entries of a tree imports every one of them: the names below are
standard library only, the declarations are reached lazily.
"""
from __future__ import annotations

from .entries import (          # noqa: F401  -- the public surface of a file of work
    Args,
    Param,
    bench,
    build_dir,
    cache_dir,
    download,
    entry,
    experiment,
    has_tag,
    library_cache,
    local_path,
    memo,
    out_dir,
    require,
    tag,
    test,
    track,
)
from .local import Skipped, have, need, skip, value   # noqa: F401
from .rows import row                                 # noqa: F401
from .steps import Lin, Log, Static, result, step, view  # noqa: F401

try:
    from ._version import __version__                 # written when it is built: the tag of a release, or what git says
except ImportError:
    __version__ = "0+source"

# The store here ( ADR 0050 ): `errand.local_store = errand.Store( "/Volumes/Data/errand" )`, or a path. It holds what belongs
# to no environment -- the runs, the snapshots, what `errand web` serves -- under `projects/`. None: `~/.cache/errand`.
local_store = None

_LAZY = {
    "main": "launcher",
    **dict.fromkeys( ( "configure", "project", "checkout", "uses", "Env", "add_env", "envs", "add_machine", "add_partition", "machines",
                       "images", "providers" ), "config" ),
    **dict.fromkeys( ( "add_image", "Image" ), "images" ),
    **dict.fromkeys( ( "Machine", "Partition", "Qemu", "Apt", "Dnf", "Brew", "Compiler" ), "machine" ),
    "when": "condition",
    **dict.fromkeys( ( "Build", "Git" ), "builds" ),
    **dict.fromkeys( ( "Tool", "Archive", "Python", "C", "Cpp", "Fortran", "Julia", "Rust", "Cuda", "Packages", "Gpu", "Cpu" ), "tools" ),
    **dict.fromkeys( ( "serve", "http", "Server", "ServeError" ), "servers" ),
    **dict.fromkeys( ( "runners", "Runner", "Errand", "Pytest", "Catch2", "Cargo", "Script", "Executable" ), "runner" ),
    **dict.fromkeys( ( "ModuleLoad", "Apptainer", "Singularity", "Ssh", "Slurm", "Store", "StoreDir" ), "layers" ),
}

__all__ = [ "Args", "Lin", "Log", "Param", "Skipped", "Static", "bench", "build_dir", "cache_dir", "local_store", "download", "entry",
            "experiment", "has_tag", "have", "library_cache", "local_path", "memo", "need", "out_dir", "require", "result", "row", "skip", "step", "tag",
            "test", "track", "value", "view", *_LAZY ]

from typing import TYPE_CHECKING
if TYPE_CHECKING:                # the same names, for whoever cannot follow `__getattr__`
    from .config import Env, add_env, add_machine, add_partition, checkout, envs, images, machines, project, providers, uses
    from .images import Image, add_image
    from .launcher import main
    from .machine import Apt, Brew, Compiler, Dnf, Machine, Partition, Qemu
    from .condition import when
    from .layers import Apptainer, ModuleLoad, Singularity, Slurm, Ssh, Store, StoreDir
    from .runner import Cargo, Catch2, Errand, Executable, Pytest, Runner, Script, runners
    from .tools import Archive, C, Cpp, Cpu, Cuda, Fortran, Gpu, Julia, Packages, Python, Rust, Tool
    from .servers import ServeError, Server, http, serve


# The layers one wrote environments with ( ADR 0057 ): what to say in place of each. Refused by an ImportError, whose words
# `from errand import …` keeps.
_LAYERS = {
    "Vars": "`vars = { … }`, of `errand.add_env` or of `errand.add_machine`",
    **dict.fromkeys( ( "Venv", "Micromamba", "Conda", "Uv" ),
                     "`errand.add_env( name, errand.Python( … ) )`, or nothing: errand reads the environment from the project's lock files" ),
    **dict.fromkeys( ( "Docker", "Podman" ), "`errand.add_env( name, …, via = \"image\" )`: errand makes the image" ),
    "Windows": "`errand.add_env( name, …, system = \"windows\" )`, and `errand.Qemu()` in the tools of a machine",
    **dict.fromkeys( ( "WindowsBox", "Mpi", "Preload" ), "it cannot be said yet with needs and machines ( ADR 0057 )" ),
    **dict.fromkeys( ( "Nix", "Guix", "Missing" ), "errand has it no more" ),
    "Sudo": "nothing, take it out of the tools: errand never tries sudo, it says the command to copy",
}

# What a server is comes with the request ( ADR 0040 )
_GONE = { **dict.fromkeys( ( "services", "Service", "http_json" ), "a server is asked for in full: errand.serve( … ), or errand serve [options] -- COMMAND" ),
          "sources": "errand serve source URL", **dict.fromkeys( ( "dev_sources", "Checkout" ), "errand serve dev REPOSITORY PATH" ) }


def __getattr__( name ):
    if name == "Module":             # a module of a cluster: in a machine's tools, `errand.Module( "cuda/12.8.0", provides = [ … ] )`; in a list of layers, loaded
        name = "ModuleLoad"
    if name in _LAYERS:
        raise ImportError( f"errand.{name} is not read any more: {_LAYERS[ name ]}" )
    if name in _GONE:
        raise AttributeError( f"errand.{name} is not read any more: {_GONE[ name ]}" )
    if name in _LAZY:
        import importlib
        return getattr( importlib.import_module( f"errand.{_LAZY[ name ]}" ), name )
    raise AttributeError( f"module {__name__!r} has no attribute {name!r}" )


def __dir__( ):
    return sorted( { *__all__, *globals() } )
