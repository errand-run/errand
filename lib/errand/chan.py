"""chan -- a line-prefixed channel: `name | value`, readable raw.

Reference implementation of SPEC.md (parser, encoder, streaming reader).

Tree form (the one the conformance vectors use):

    item   = { "value": str | None, "fields": { name: [item, ...] } }
    record = { "name": str, "tag": str | None, "value": ..., "fields": ... }   (a root line and what is indented under it)
    raw    = { "raw": str }                                                      (a line that is not in the format)

Every field is a list: a name written once is a list of one item (SPEC.md, "Data model").
"""
import re

PRELUDE = re.compile(r"^( *)([A-Za-z_][A-Za-z0-9_.\-]*)(?:\[([^\]|]*)\])?[ ]*\|(?: (.*)|(.*))$")
CONT = re.compile(r"^( *)\.\.\.[ ]*\|(?: (.*)|(.*))$")
COLUMN = 14   # where the encoder puts the `|` (the parser accepts any column)


def _split(line):
    """-> ("row", depth, name, tag, value|None) | ("cont", value) | ("raw", line) | ("blank",)"""
    if line.strip() == "":
        return ("blank",)
    m = CONT.match(line)
    if m:
        return ("cont", m.group(2) if m.group(2) is not None else m.group(3))
    m = PRELUDE.match(line)
    if m:
        val = m.group(4) if m.group(4) is not None else m.group(5)
        if m.group(5) is not None and m.group(5) != "":
            return ("raw", line)          # `name |x`: the bar must be followed by a space or the end of the line
        return ("row", len(m.group(1)), m.group(2), m.group(3), val if val != "" else None)
    return ("raw", line)


class Parser:
    """Incremental: feed(line) returns the records that are now complete (a root line ends the previous record)."""

    def __init__(self):
        self.cur = None      # the record being built
        self.stack = []      # [(depth, item)] from the record down to the last row

    def feed(self, line):
        out = []
        kind, *rest = _split(line.rstrip("\n"))
        if kind == "blank":
            return out
        if kind == "raw":
            out += self.flush()
            out.append({"raw": rest[0]})
        elif kind == "cont":
            if self.stack:
                item = self.stack[-1][1]
                item["value"] = (item["value"] or "") + "\n" + (rest[0] or "")
            else:
                out.append({"raw": line.rstrip("\n")})
        else:
            depth, name, tag, value = rest
            item = {"value": value, "fields": {}}
            if depth == 0 or not self.stack:
                out += self.flush()
                self.cur = {"name": name, "tag": tag, **item}
                item = self.cur
                self.stack = [(0, item)]
            else:
                while len(self.stack) > 1 and self.stack[-1][0] >= depth:
                    self.stack.pop()
                self.stack[-1][1]["fields"].setdefault(name, []).append(item)
                self.stack.append((depth, item))
        return out

    def flush(self):
        out = [self.cur] if self.cur is not None else []
        self.cur, self.stack = None, []
        return out


def parse(text):
    p = Parser()
    out = []
    for line in text.split("\n"):
        out += p.feed(line)
    return out + p.flush()


def _rows(depth, name, item, out, tag=None):
    pad = " " * depth + name + (f"[{tag}]" if tag else "")
    value = item["value"]
    first, *rest = (value if value is not None else "").split("\n")
    out.append(pad.ljust(COLUMN) + " |" + (f" {first}" if first != "" else ""))
    for r in rest:
        out.append((" " * depth + "...").ljust(COLUMN) + " |" + (f" {r}" if r != "" else ""))
    for n, items in item["fields"].items():
        for it in items:
            _rows(depth + 1, n, it, out)


def encode(records):
    out = []
    for r in records:
        if "raw" in r:
            out.append(r["raw"])
        else:
            _rows(0, r["name"], r, out, r.get("tag"))
    return "\n".join(out)


def item(value=None, **fields):
    """helper: item("x", a=[item("1")]) -- values may be given as str, and a bare str / item in a field is a list of one."""
    f = {}
    for k, v in fields.items():
        vs = v if isinstance(v, list) else [v]
        f[k] = [x if isinstance(x, dict) else {"value": str(x), "fields": {}} for x in vs]
    return {"value": value, "fields": f}
