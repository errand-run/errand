"""What a machine was seen to have, written in the file that declares it, between errand's marks ( ADR 0057, `marks.py` ): nothing errand
knows of a machine is hidden somewhere else.

    python -m errand.noted FILE NAME HARDWARE TOOLS [LIKE [NOTE]]
        "node22" '[ errand.Gpu( 2, arch = "sm86" ), errand.Cpu( 64, "avx2" ) ]' '[ errand.Apptainer() ]' "node*"

In the call that declares NAME, the lists `hardware` and `tools` get what is between the marks, added where there are none, replaced where
there are; a `"?"` the user wrote outside them is replaced by what is seen. LIKE: the name with a `*` that stands for a machine not
declared by its own name; a call of its own is added after that one's. NOTE: a comment at the end of the tools, what errand saw and leaves
out ( "and 1385 other modules, …" ). The rest of the file stays as it was written, its comments and its
layout with it. Exit codes: 0 written, 4 nothing to change, 3 nowhere to write it ( a machine declared in a loop, say ).
"""
from __future__ import annotations

import ast
import os
import sys
import tempfile
from pathlib import Path

from . import marks
from .marks import END, START

NOWHERE, UNCHANGED = 3, 4
ASKED = "?"


def noted( text: str, name: str, hardware: str, tools: str, like: str = "", note: str = "" ) -> str | None:
    """the text with what a machine has between errand's marks; None when there is nowhere to write it"""
    if not marks.declaring( ast.parse( text ), name ) and like:
        text = added( text, name, like )
        if text is None:
            return None
    calls = marks.declaring( ast.parse( text ), name )
    if len( calls ) != 1 or any( isinstance( a, ast.Starred ) for a in calls[ 0 ].args ) or any( k.arg is None for k in calls[ 0 ].keywords ):
        return None
    prefix = prefix_of( calls[ 0 ] )
    seen = { "hardware": items( hardware, prefix ), "tools": items( tools, prefix ) }
    for what, said in seen.items():
        if what == "tools" and not said and marks.keyword( calls[ 0 ], what ) is None:
            continue                                     # ( nothing to say: no list for it )
        text = listed( text, name, what, said, note if what == "tools" else "" )
        if text is None:
            return None
    text = asked( text, name, seen[ "hardware" ] )
    if not prefix:
        text = imported( text, names_in( seen[ "hardware" ] + seen[ "tools" ] ) )
    try:
        return text if len( marks.declaring( ast.parse( text ), name ) ) == 1 else None
    except SyntaxError:
        return None


# ── what is written ──────────────────────────────────────────────────────────

def prefix_of( call: ast.Call ) -> str:
    """how the file names errand's: `errand.`, `e.`, or nothing for `from errand import add_machine`"""
    f = call.func
    return f"{f.value.id}." if isinstance( f, ast.Attribute ) and isinstance( f.value, ast.Name ) else ""


def items( listed_source: str, prefix: str ) -> list[ str ]:
    """`[ errand.Gpu( … ), errand.Cpu( … ) ]` -> each, as the file names them, what is inside them too ( `provides = [ errand.Cuda( … ) ]` )"""
    tree = ast.parse( listed_source, mode = "eval" ).body
    return [ named( ast.get_source_segment( listed_source, e ), prefix ) for e in tree.elts ]


def named( source: str, prefix: str ) -> str:
    """`errand.X` in a piece of source, as the file names errand's"""
    spots = sorted( ( ( n.col_offset, n.value.end_col_offset ) for n in ast.walk( ast.parse( source, mode = "eval" ) )
                      if isinstance( n, ast.Attribute ) and isinstance( n.value, ast.Name ) and n.value.id == "errand" ), reverse = True )
    out = source.encode()
    for start, end in spots:                               # ( `errand` and its dot )
        out = out[ : start ] + prefix.encode() + out[ end + 1 : ]
    return out.decode()


def names_in( said: list[ str ] ) -> list[ str ]:
    """the names of errand's that what is written calls"""
    return sorted( { n.func.id for s in said for n in ast.walk( ast.parse( s, mode = "eval" ) ) if isinstance( n, ast.Call ) and isinstance( n.func, ast.Name ) } )


def block( indent: str, said: list[ str ], note: str = "" ) -> list[ str ]:
    noted_too = [ f"{indent}# {note}\n" ] if note else []
    return [ f"{indent}{START}\n", *( f"{indent}{s},\n" for s in said ), *noted_too, f"{indent}{END}\n" ]


def indent_of( line: str ) -> str:
    return line[ : len( line ) - len( line.lstrip() ) ]


def listed( text: str, name: str, what: str, said: list[ str ], note: str = "" ) -> str | None:
    """`what = [ … ]` in the call, with `said` between the marks"""
    call = marks.declaring( ast.parse( text ), name )[ 0 ]
    lines = text.splitlines( keepends = True )
    indent = indent_of( lines[ call.lineno - 1 ] )
    value = marks.keyword( call, what )
    if value is None:                                      # no list: one, after what is said
        last = max( [ *call.args, *( k.value for k in call.keywords ) ], key = lambda a: ( a.end_lineno, a.end_col_offset ) )
        return inserted( lines, last.end_lineno, last.end_col_offset, "".join( [ f", {what} = [\n", *block( indent + "    ", said, note ), f"{indent}]" ] ) )
    if not isinstance( value, ast.List ):
        return None
    marked = [ ( a, b ) for a, b in marks.ranges( text ) if value.lineno <= a and b <= value.end_lineno ]
    if marked:                                             # errand's: replaced
        a, b = marked[ 0 ]
        inner = indent_of( lines[ a - 1 ] )
        return "".join( lines[ : a - 1 ] + block( inner, said, note ) + lines[ b : ] )
    if value.elts:                                         # the user's alone: errand's after them
        end = value.elts[ -1 ]
        if end.end_lineno == value.end_lineno:
            return replaced( lines, ( end.end_lineno, end.end_col_offset ), ( value.end_lineno, value.end_col_offset - 1 ),
                             "".join( [ ",\n", *block( indent + "    ", said, note ), indent ] ) )
    if not value.elts and value.lineno == value.end_lineno:  # `[ ]`: the list, written again
        return replaced( lines, ( value.lineno, value.col_offset ), ( value.end_lineno, value.end_col_offset ),
                         "".join( [ "[\n", *block( indent + "    ", said, note ), indent, "]" ] ) )
    closing = lines[ value.end_lineno - 1 ].encode()[ : value.end_col_offset - 1 ]
    if value.elts and not closing.strip():                 # `]` on a line of its own: the marks on lines before it
        inner = indent_of( lines[ value.elts[ -1 ].lineno - 1 ] )
        return "".join( lines[ : value.end_lineno - 1 ] + block( inner, said, note ) + lines[ value.end_lineno - 1 : ] )
    return inserted( lines, value.end_lineno, value.end_col_offset - 1, "".join( [ "\n", *block( indent + "    ", said, note ), indent ] ) )


def inserted( lines: list[ str ], lineno: int, col: int, what: str ) -> str:
    """the text with `what` at a line and a column of `ast` ( which counts bytes )"""
    return replaced( lines, ( lineno, col ), ( lineno, col ), what )


def replaced( lines: list[ str ], start: tuple[ int, int ], end: tuple[ int, int ], what: str ) -> str:
    """the text with what is from `start` to `end`, on one line, replaced"""
    lineno = start[ 0 ]
    line = lines[ lineno - 1 ].encode()
    lines = list( lines )
    lines[ lineno - 1 ] = ( line[ : start[ 1 ] ] + what.encode() + line[ end[ 1 ] : ] ).decode()
    return "".join( lines )


def added( text: str, name: str, like: str ) -> str | None:
    """a call of its own for a machine a name with a `*` stands for, after that one's"""
    tree = ast.parse( text )
    calls = marks.declaring( tree, like )
    if len( calls ) != 1:
        return None
    stmt = next( ( s for s in ast.walk( tree ) if isinstance( s, ast.Expr ) and s.value is calls[ 0 ] ), None )
    if stmt is None:
        return None
    lines = text.splitlines( keepends = True )
    func = ast.get_source_segment( text, calls[ 0 ].func )
    return "".join( lines[ : stmt.end_lineno ] + [ f'{indent_of( lines[ stmt.lineno - 1 ] )}{func}( "{name}" )\n' ] + lines[ stmt.end_lineno : ] )


def asked( text: str, name: str, seen: list[ str ] ) -> str:
    """the `"?"` written in what a machine has, outside the marks, replaced by what is seen of that kind"""
    call = marks.declaring( ast.parse( text ), name )[ 0 ]
    value = marks.keyword( call, "hardware" )
    if not isinstance( value, ast.List ):
        return text
    kinds = { marks.called( c ): ( s, c ) for s, c in ( ( s, ast.parse( s, mode = "eval" ).body ) for s in seen ) }
    mine = [ e for e, m in zip( value.elts, marks.errands( text, value.elts ) ) if not m and isinstance( e, ast.Call ) ]
    changes = [ ]                                          # ( a constant, what replaces it )
    for e in mine:
        like = kinds.get( marks.called( e ) )
        if like is None:
            continue
        source, like = like
        for i, a in enumerate( e.args ):
            if _is_asked( a ):
                changes.append( ( a, _asked_arg( e, source, like, i ) ) )
        for k in e.keywords:
            if _is_asked( k.value ):
                v = marks.keyword( like, k.arg )
                changes.append( ( k.value, v is not None and ast.get_source_segment( source, v ) or None ) )
    lines = text.splitlines( keepends = True )
    for node, by in sorted( ( c for c in changes if c[ 1 ] ), key = lambda c: ( c[ 0 ].lineno, c[ 0 ].col_offset ), reverse = True ):
        line = lines[ node.lineno - 1 ].encode()
        lines[ node.lineno - 1 ] = ( line[ : node.col_offset ] + by.encode() + line[ node.end_col_offset : ] ).decode()
    return "".join( lines )


def _asked_arg( mine: ast.Call, source: str, seen: ast.Call, i: int ) -> str | None:
    """what replaces a `"?"` given as the i-th argument: for a `Cpu`, what is not said of the rest, its count or its instructions"""
    said = [ ast.get_source_segment( source, x ) for x in seen.args ]
    if marks.called( mine ) != "Cpu":
        return said[ i ] if i < len( said ) else None
    counted = any( isinstance( a, ast.Constant ) and isinstance( a.value, int ) for a in mine.args )
    return ", ".join( s for s in said if not ( counted and s.isdigit() ) ) or None


def _is_asked( node ) -> bool:
    return isinstance( node, ast.Constant ) and node.value == ASKED


def imported( text: str, names: list[ str ] ) -> str:
    """the names written, imported from errand where the file imports by name"""
    tree = ast.parse( text )
    froms = [ s for s in tree.body if isinstance( s, ast.ImportFrom ) and s.module == "errand" and not s.level ]
    have = { a.asname or a.name for s in froms for a in s.names }
    missing = [ n for n in names if n not in have ]
    if not froms or "*" in have or not missing:
        return text
    last = froms[ -1 ]
    lines = text.splitlines( keepends = True )
    if last.lineno == last.end_lineno and "(" not in ast.get_source_segment( text, last ):
        return inserted( lines, last.lineno, last.end_col_offset, "".join( f", {n}" for n in missing ) )
    return "".join( lines[ : last.end_lineno ] + [ f"from errand import {', '.join( missing )}\n" ] + lines[ last.end_lineno : ] )


# ── the file ─────────────────────────────────────────────────────────────────

def write( path: Path, text: str ):
    """the file, whole or not at all, as readable by others as it was"""
    path = path.resolve()
    fd, tmp = tempfile.mkstemp( dir = path.parent, prefix = path.name )
    with os.fdopen( fd, "w", encoding = "utf-8", newline = "" ) as f:
        f.write( text )
    os.chmod( tmp, path.stat().st_mode & 0o777 )
    os.replace( tmp, path )


def main( argv = None ) -> int:
    path, name, hardware, tools, *rest = sys.argv[ 1 : ] if argv is None else argv
    like, note = ( rest + [ "", "" ] )[ : 2 ]
    with open( path, encoding = "utf-8", newline = "" ) as f:
        text = f.read()
    out = noted( text, name, hardware, tools, like, note )
    if out is None:
        return NOWHERE
    if out == text:
        return UNCHANGED
    write( Path( path ), out )
    return 0


if __name__ == "__main__":
    sys.exit( main() )
