"""What a node was seen to have, written in the file that declares it ( ADR 0057 ): nothing errand knows of a machine is hidden somewhere else.

    python -m errand.noted FILE PLACE HAS          "n22", '[ errand.Gpu( 2, arch = "sm86" ), errand.Cpu( 64, "avx2" ) ]'

The one change is `has = …` in the call that declares the place, where it says none; the rest of the file stays as it was written, its
comments and its layout with it. A place declared otherwise than by its name, in a loop for instance, has nowhere to be written: nothing is
done, and the exit code is 3.
"""
from __future__ import annotations

import ast
import os
import sys
import tempfile
from pathlib import Path

NOWHERE = 3


def declares( tree: ast.AST, place: str ):
    """the call that declares a place: `{ "n22": errand.Node( … ) }`, `errand.add_machine( "lmo", … )`, `errand.machines[ "lmo" ] =
    errand.Machine( … )`; None when none does, or several"""
    found = [ ]
    for n in ast.walk( tree ):
        if isinstance( n, ast.Dict ):
            found += [ v for k, v in zip( n.keys, n.values ) if _is( k, place ) and _called( v ) == "Node" ]
        elif isinstance( n, ast.Call ) and _called( n ) == "add_machine" and n.args and _is( n.args[ 0 ], place ):
            found.append( n )
        elif isinstance( n, ast.Assign ) and _called( n.value ) == "Machine" and any( isinstance( t, ast.Subscript ) and _is( t.slice, place ) for t in n.targets ):
            found.append( n.value )
    return found[ 0 ] if len( found ) == 1 else None


def _is( node, value: str ) -> bool:
    return isinstance( node, ast.Constant ) and node.value == value


def _called( node ) -> str:
    """the name of what is called of a module: `Node` of `errand.Node( … )`"""
    return node.func.attr if isinstance( node, ast.Call ) and isinstance( node.func, ast.Attribute ) and isinstance( node.func.value, ast.Name ) else ""


def noted( text: str, place: str, has: str ) -> str | None:
    """the text with what a place has; None when there is nowhere to write it, or something is said already"""
    call = declares( ast.parse( text ), place )
    if call is None or any( k.arg in ( "has", None ) for k in call.keywords ) or any( isinstance( a, ast.Starred ) for a in call.args ):
        return None
    has = has.replace( "errand.", call.func.value.id + "." )
    said = [ *call.args, *( k.value for k in call.keywords ) ]
    if not said:
        return None
    last = max( said, key = lambda a: ( a.end_lineno, a.end_col_offset ) )
    lines = text.splitlines( keepends = True )
    line = lines[ last.end_lineno - 1 ].encode()                # ( the columns of `ast` are of bytes )
    closed = line[ last.end_col_offset : ]
    lines[ last.end_lineno - 1 ] = ( line[ : last.end_col_offset ] + f", has = {has}".encode() + closed ).decode()
    out = "".join( lines )
    return out if _same_but_for_has( text, out, place ) else None


def _same_but_for_has( before: str, after: str, place: str ) -> bool:
    """the change says what it is meant to, and nothing else"""
    try:
        tree = ast.parse( after )
    except SyntaxError:
        return False
    call = declares( tree, place )
    if call is None or not call.keywords or call.keywords[ -1 ].arg != "has":
        return False
    call.keywords.pop()
    return ast.dump( tree ) == ast.dump( ast.parse( before ) )


def write( path: Path, text: str ):
    """the file, whole or not at all, as readable by others as it was"""
    path = path.resolve()
    fd, tmp = tempfile.mkstemp( dir = path.parent, prefix = path.name )
    with os.fdopen( fd, "w", encoding = "utf-8", newline = "" ) as f:
        f.write( text )
    os.chmod( tmp, path.stat().st_mode & 0o777 )
    os.replace( tmp, path )


def main( argv = None ) -> int:
    path, place, has = sys.argv[ 1 : ] if argv is None else argv
    with open( path, encoding = "utf-8", newline = "" ) as f:
        text = f.read()
    out = noted( text, place, has )
    if out is None:
        return NOWHERE
    write( Path( path ), out )
    return 0


if __name__ == "__main__":
    sys.exit( main() )
