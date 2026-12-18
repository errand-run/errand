"""What errand wrote in a user's file, between two marks, inside a list of what a machine has ( ADR 0057 ):

    errand.add_machine( "lmo", access = errand.Ssh(), hardware = [
        errand.Gpu( ram = "46G" ),                 # the user's: the first of each kind wins
        # ---- written by errand ----
        errand.Gpu( 1, arch = "sm89", ram = "48G", cuda = "13.2" ),
        errand.Cpu( 32, "avx2" ),
        # ---- end ----
    ] )

What is between the marks is errand's, rewritten when it sees otherwise; what is outside is the user's. Python does not see comments:
the declaration is read again from its file, by the line of the call, to know which of the items of a list were errand's.
"""
from __future__ import annotations

import ast
import functools
import io
import re
import tokenize
from pathlib import Path

START, END = "# ---- written by errand ----", "# ---- end ----"
_START, _END = re.compile( r"#\s*-+\s*written by errand\s*-+\s*$" ), re.compile( r"#\s*-+\s*end\s*-+\s*$" )
DECLARING = ( "add_machine", "add_partition" )


def ranges( text: str ) -> list[ tuple[ int, int ] ]:
    """the lines between a start mark and its end, the marks included"""
    out, start = [ ], None
    try:
        for tok in tokenize.generate_tokens( io.StringIO( text ).readline ):
            if tok.type != tokenize.COMMENT:
                continue
            if _START.match( tok.string ):
                start = tok.start[ 0 ]
            elif _END.match( tok.string ) and start is not None:
                out.append( ( start, tok.start[ 0 ] ) )
                start = None
    except ( tokenize.TokenError, SyntaxError ):
        return [ ]
    return out


def called( node ) -> str:
    """the name of what is called: `add_machine` of `errand.add_machine( … )` and of `add_machine( … )`"""
    if not isinstance( node, ast.Call ):
        return ""
    f = node.func
    return f.attr if isinstance( f, ast.Attribute ) else f.id if isinstance( f, ast.Name ) else ""


def declaring( tree: ast.AST, name: str ) -> list[ ast.Call ]:
    """the calls that declare a machine or a partition by that name"""
    return [ n for n in ast.walk( tree ) if called( n ) in DECLARING and n.args and isinstance( n.args[ 0 ], ast.Constant )
             and n.args[ 0 ].value == name ]


def keyword( call: ast.Call, name: str ):
    return next( ( k.value for k in call.keywords if k.arg == name ), None )


def errands( text: str, items: list[ ast.expr ] ) -> list[ bool ]:
    """which of the items of a list are between marks"""
    marked = ranges( text )
    return [ any( a < i.lineno < b for a, b in marked ) for i in items ]


@functools.cache
def _read( path: str ) -> tuple[ str, ast.AST ] | None:
    try:
        text = Path( path ).read_text( encoding = "utf-8" )
        return text, ast.parse( text )
    except ( OSError, SyntaxError, ValueError ):
        return None


def split( where: tuple[ str, int ] | None, name: str, what: str, values: list ) -> tuple[ list, list ]:
    """the items of `what = [ … ]` in the declaration of `name` made at `where` ( a file, a line ) -> the user's, errand's. All are the
    user's where the list is not written as one in that call"""
    read = where and _read( where[ 0 ] )
    if not read:
        return list( values ), [ ]
    text, tree = read
    calls = [ c for c in declaring( tree, name ) if c.lineno <= where[ 1 ] <= c.end_lineno ]
    listed = keyword( calls[ 0 ], what ) if len( calls ) == 1 else None
    if not isinstance( listed, ast.List ) or len( listed.elts ) != len( values ) or any( isinstance( e, ast.Starred ) for e in listed.elts ):
        return list( values ), [ ]
    marked = errands( text, listed.elts )
    return [ v for v, m in zip( values, marked ) if not m ], [ v for v, m in zip( values, marked ) if m ]
