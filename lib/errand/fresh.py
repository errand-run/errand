"""The code of a run is the one that was pushed, also just after the push, on a disk reached by NFS.

A node keeps for a while what it knows of a file: its date and its size are asked of what it remembers, while OPENING the
file asks the disk. Python compares the date and the size with those of its compiled copy, and does not open the source if
they agree: a source replaced a second ago ran in its old version, without a word ( seen on cinaps's node22, 2026-12-28: a
run with the defaults of the version before ). So here the source is opened first, and asked of that."""
from __future__ import annotations

import os
from importlib.machinery import SourceFileLoader


def sources_under( directory ):
    """from now on in this process, a module whose file is under `directory` is compared with its source as the disk has it"""
    under, stats = os.path.join( os.path.realpath( directory ), "" ), SourceFileLoader.path_stats

    def path_stats( self, path ):
        if not os.path.realpath( path ).startswith( under ):
            return stats( self, path )
        with open( path, "rb" ) as f:
            st = os.fstat( f.fileno() )
        return { "mtime": st.st_mtime, "size": st.st_size }

    SourceFileLoader.path_stats = path_stats
