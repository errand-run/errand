// chan for JavaScript: the parser/encoder of SPEC.md and the drawing of chan_render.py (records -> doc -> text | html).
// One file, no imports. A classic script defines the global `chan`; under Node it is a CommonJS module (`module.exports = chan`).
//
//     chan.parse(text)  chan.encode(records)  new chan.Parser().feed(line) / .flush()  chan.item(value, fields)
//     chan.Opts(overrides)  chan.parseOpts(text)  chan.layout(record, opts)  chan.render(doc, medium, opts)
//     chan.renderRecords(records, medium, opts)  chan.renderText(text, medium, opts)  chan.renderStream(lines, write, medium, opts)
//     chan.CSS  new chan.Columns()
//
// Records: {name, tag, value, fields: {name: [item]}} or {raw}; an absent value or tag is null. Columns count code points, so
// every slice and length of displayed text goes through Array.from (JS strings are UTF-16).
var chan = (function () {
  "use strict";

  const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
  // Python's str.isspace() set (what strip() and \s use there), so that blank lines and trims agree with the reference
  const WS = "\\t\\n\\v\\f\\r\\x1c-\\x1f \\x85\\xa0\\u1680\\u2000-\\u200a\\u2028\\u2029\\u202f\\u205f\\u3000";
  const BLANK = new RegExp("^[" + WS + "]*$");
  const strip = s => s.replace(new RegExp("^[" + WS + "]+|[" + WS + "]+$", "g"), "");
  const cpLen = s => Array.from(s).length;
  const spaces = n => " ".repeat(Math.max(0, n));

  // ── parser and encoder ─────────────────────────────────────────────────────

  const PRELUDE = /^( *)([A-Za-z_][A-Za-z0-9_.\-]*)(?:\[([^\]|]*)\])? *\|(?: ([^\n]*)|([^\n]*))$/;
  const CONT = /^( *)\.\.\. *\|(?: ([^\n]*)|([^\n]*))$/;
  const COLUMN = 14;                         // where the encoder puts the `|`; a reader accepts any column

  // -> ["row", depth, name, tag, value | null] | ["cont", value] | ["raw", line] | ["blank"]
  function split(line) {
    if (BLANK.test(line)) return ["blank"];
    let m = CONT.exec(line);
    if (m) return ["cont", m[2] !== undefined ? m[2] : m[3]];
    m = PRELUDE.exec(line);
    if (m) {
      const value = m[4] !== undefined ? m[4] : m[5];
      if (m[5] !== undefined && m[5] !== "") return ["raw", line];     // `name |x`: the bar is followed by a space, or ends the line
      return ["row", m[1].length, m[2], m[3] === undefined ? null : m[3], value !== "" ? value : null];
    }
    return ["raw", line];
  }

  // fields[name].push(item), also for a name like `__proto__` or `constructor`
  function addField(fields, name, item) {
    if (has(fields, name)) fields[name].push(item);
    else Object.defineProperty(fields, name, { value: [item], enumerable: true, writable: true, configurable: true });
  }

  class Parser {
    constructor() { this.cur = null; this.stack = []; }     // the record being built; [[depth, item]] from it down to the last row

    feed(line) {
      const out = [], text = line.replace(/\n+$/, ""), [kind, ...rest] = split(text);
      if (kind === "blank") return out;
      if (kind === "raw") {
        out.push(...this.flush());
        out.push({ raw: rest[0] });
      } else if (kind === "cont") {
        if (this.stack.length) {
          const item = this.stack[this.stack.length - 1][1];
          item.value = (item.value || "") + "\n" + (rest[0] || "");
        } else out.push({ raw: text });
      } else {
        const [depth, name, tag, value] = rest;
        let item = { value, fields: {} };
        if (depth === 0 || !this.stack.length) {
          out.push(...this.flush());
          this.cur = { name, tag, ...item };
          item = this.cur;
          this.stack = [[0, item]];
        } else {
          while (this.stack.length > 1 && this.stack[this.stack.length - 1][0] >= depth) this.stack.pop();
          addField(this.stack[this.stack.length - 1][1].fields, name, item);
          this.stack.push([depth, item]);
        }
      }
      return out;
    }

    flush() {
      const out = this.cur !== null ? [this.cur] : [];
      this.cur = null; this.stack = [];
      return out;
    }
  }

  function parse(text) {
    const p = new Parser(), out = [];
    for (const line of text.split("\n")) out.push(...p.feed(line));
    return out.concat(p.flush());
  }

  function rows(depth, name, item, out, tag) {
    const pad = " ".repeat(depth) + name + (tag ? `[${tag}]` : "");
    const [first, ...rest] = (item.value !== null && item.value !== undefined ? item.value : "").split("\n");
    out.push(pad.padEnd(COLUMN) + " |" + (first !== "" ? ` ${first}` : ""));
    for (const r of rest) out.push((" ".repeat(depth) + "...").padEnd(COLUMN) + " |" + (r !== "" ? ` ${r}` : ""));
    for (const [n, items] of Object.entries(item.fields))
      for (const it of items) rows(depth + 1, n, it, out);
  }

  function encode(records) {
    const out = [];
    for (const r of records) {
      if ("raw" in r) out.push(r.raw);
      else rows(0, r.name, r, out, r.tag);
    }
    return out.join("\n");
  }

  // an item from a value and fields (a bare string, or an item, or a list of them, in a field)
  function item(value = null, fields = {}) {
    const f = {};
    for (const [k, v] of Object.entries(fields))
      f[k] = (Array.isArray(v) ? v : [v]).map(x => x !== null && typeof x === "object" ? x : { value: String(x), fields: {} });
    return { value, fields: f };
  }

  // ── options ────────────────────────────────────────────────────────────────

  // width: null = no wrapping. color/links: what the text form may emit. link: template of the OSC 8 / href target
  // (`{abs} {path} {line} {col} {host}`), default `file://{host}{abs}`. indent: how far note/help/stack sit under their error
  // (0 = the old n3 form). base: a path prefix removed from places. cwd/host: what relative paths and `{host}` resolve against.
  // columns: the widths of the `info` lines drawn so far; keep one `Columns` from a record to the next to have their values under each other.
  const DEFAULTS = { width: null, color: false, links: false, link: null, indent: 2, window: 100, max_frames: 12, base: "", cwd: null, host: null };

  // The width of each value of the `info` lines that show the same things (the same texts of arguments, in the same order): it only
  // grows. A value wider than MAX does not push the others.
  class Columns {
    constructor() { this.widths = new Map(); }

    see(rec) {
      if (rec.name !== "info") return null;
      const args = each(rec, "arg"), key = args.map(val).join("\n");
      if (!this.widths.has(key)) this.widths.set(key, args.map(() => 0));
      const w = this.widths.get(key);
      args.forEach((a, i) => { const n = cpLen(shownOf(a)); if (n <= Columns.MAX) w[i] = Math.max(w[i], n); });
      return w;
    }
  }
  Columns.MAX = 40;

  function Opts(overrides) {
    const o = Object.assign({}, DEFAULTS, overrides);
    o.columns = o.columns || new Columns();
    return o;
  }

  // `key=value` lines (the vectors' `opts` files)
  function parseOpts(text) {
    const o = Opts();
    for (const line of text.split(/\r\n|[\n\r\v\f\x1c-\x1e\x85\u2028\u2029]/)) {
      if (strip(line) === "" || line.startsWith("#")) continue;
      const eq = line.indexOf("=");
      if (eq < 0) throw new Error("opts: no `=` in " + JSON.stringify(line));
      const k = strip(line.slice(0, eq)), v = strip(line.slice(eq + 1));
      if (k === "width" || k === "indent" || k === "window" || k === "max_frames") {
        if (v !== "" && !/^[+-]?\d+$/.test(v)) throw new Error("opts: " + k + " is not an integer: " + v);
        o[k] = v ? parseInt(v, 10) : null;
      } else if (k === "color" || k === "links") o[k] = ["1", "yes", "true", "always"].includes(v);
      else o[k] = v || null;
    }
    return o;
  }

  const STYLE_CODE = { b: "1", dim: "2", err: "1;31", warn: "1;33", info: "1;36", ok: "1;32", caret: "1;31" };
  const SEVERITY = { error: "err", warning: "warn", note: "info" };

  // a span: [text, style, link, data]
  const S = (text, style = null, link = null, data = null) => [text, style, link, data];

  // ── reading a record ───────────────────────────────────────────────────────

  function one(it, name) { const x = has(it.fields, name) ? it.fields[name] : null; return x && x.length ? x[0] : null; }
  function each(it, name) { return has(it.fields, name) ? it.fields[name] : []; }
  function val(it) { return (it && it.value) || ""; }
  function shownOf(arg) { return val(one(arg, "sem")).replace(/\n/g, "\\n"); }     // the value of an argument of `info`, on one line

  const AT = /^([^\n]*?):(\d+):(\d+)(?:-(?:(\d+):)?(\d+))?(?=\n?$)/;

  // `path:line:col`, `path:line:col-col`, `path:line:col-line:col` -> [path, line, col, endLine, endCol]; the end is the column
  // after the last one (`a` of `a + b` is 5-6); with no end the span is one character.
  function parseAt(v) {
    const m = AT.exec(v || "");
    if (!m) return null;
    const l1 = parseInt(m[2], 10), c1 = parseInt(m[3], 10);
    return [m[1], l1, c1, m[4] ? parseInt(m[4], 10) : l1, m[5] ? parseInt(m[5], 10) : c1 + 1];
  }

  const SRC = new RegExp("^[" + WS + "]*(\\d+) \\| ?([^\\n]*)(?=\\n?$)");

  function sourceRows(it) {
    const out = [];
    for (const s of each(it, "source")) {
      const m = SRC.exec(val(s));
      if (m) out.push([parseInt(m[1], 10), m[2]]);
    }
    return out;
  }

  // ── the stages: records -> doc ─────────────────────────────────────────────
  // doc item: ["line", spans] | ["fold", spans, items, open] | ["raw", text]
  //         | ["info", spans, stack items, left, right, pops]   its whole line and its stack (the text form), then what html draws:
  //           the values, what goes to the right, and a panel per value, pop = [title, type, text, what it shows as items, raw as items, group, its number]

  function where(span, opts) {
    const w = `${span[0]}:${span[1]}:${span[2]}`;
    return opts.base && w.startsWith(opts.base) ? Array.from(w).slice(cpLen(opts.base)).join("") : w;
  }

  // prefix spans + text, folded at the width (on spaces) when it is known; continuation lines start with `hang` spaces
  function wrap(prefix, text, style, opts, hang) {
    const out = [];
    text.split("\n").forEach((para, k) => {
      let pre = k === 0 ? prefix : [S(spaces(hang))];
      let plen = pre.reduce((n, s) => n + cpLen(s[0]), 0);
      if (!opts.width || plen + cpLen(para) <= opts.width) {
        out.push(["line", pre.concat([S(para, style)])]);
        return;
      }
      let cur = "";
      for (const w of para.split(" ")) {
        if (cur && plen + cpLen(cur) + 1 + cpLen(w) > opts.width) {
          out.push(["line", pre.concat([S(cur, style)])]);
          pre = [S(spaces(hang))]; plen = hang; cur = w;
        } else cur = cur === "" ? w : cur + " " + w;
      }
      out.push(["line", pre.concat([S(cur, style)])]);
    });
    return out;
  }

  // the lines of `span` (not the context) with a caret line under each; `pad` spaces in front
  function excerpt(srcRows, span, pad, opts) {
    const own = srcRows.filter(r => span[1] <= r[0] && r[0] <= span[3]);
    if (!own.length) return [];
    const gutter = String(span[3]).length;
    const window = !opts.width ? opts.window : Math.max(20, opts.width - pad - gutter - 5);
    const half = Math.floor(window / 2);
    const shown = own.length <= 4 ? own : own.slice(0, 3).concat([null], own.slice(-1));
    const out = [];
    for (const r of shown) {
      if (r === null) {
        out.push(["line", [S(spaces(pad) + spaces(gutter) + " | ...", "dim")]]);
        continue;
      }
      const [num, text] = r, tc = Array.from(text);
      const frm = num === span[1] ? span[2] - 1 : 0;
      let to = num === span[3] ? span[4] - 1 : tc.length;
      if (to <= frm) to = frm + 1;
      let cut = 0, lead = "", tail = "", view = tc;
      if (tc.length > window) {
        cut = frm > half ? frm - half : 0;
        view = tc.slice(cut, cut + window);
        tail = cut + window < tc.length ? "..." : "";
        lead = cut ? "..." : "";
      }
      out.push(["line", [S(spaces(pad) + String(num).padStart(gutter) + " | " + lead + view.join("") + tail, "dim")]]);
      const under = spaces(lead.length) + tc.slice(cut, frm).map(c => c === "\t" ? "\t" : " ").join("");
      out.push(["line", [S(spaces(pad) + spaces(gutter) + " | " + under, "dim"), S("^".repeat(Math.max(0, Math.min(to - frm, window))), "caret")]]);
    }
    return out;
  }

  const atLink = a => `${a[0]}:${a[1]}:${a[2]}`;

  // the calls, innermost first; past `max_frames` the middle is counted
  function framesDoc(frames, ind, opts) {
    const frame = f => {
      const fat = parseAt(val(one(f, "at"))), fl = [];
      fl.push(["line", [S(ind + "  ")].concat(fat ? [S(where(fat, opts), null, atLink(fat)), S("  ")] : [], [S(val(f), "dim")])]);
      for (const [num, text] of sourceRows(f)) {
        const trimmed = text.replace(/^[ \t]+/, "");
        if (fat && num === fat[1] && trimmed.replace(/[ \t]+$/, "") !== "")
          fl.push(["line", [S(ind + "      "), S(Array.from(trimmed).slice(0, 100).join(""), "dim")]]);
      }
      return fl;
    };
    const n = frames.length;
    let body = [];
    if (n <= opts.max_frames) {
      for (const f of frames) body = body.concat(frame(f));
    } else {
      const headN = Math.floor(opts.max_frames / 2);
      for (const f of frames.slice(0, headN)) body = body.concat(frame(f));
      body.push(["line", [S(ind + `  ... ${n - opts.max_frames} more calls`, "dim")]]);
      for (const f of frames.slice(n - (opts.max_frames - headN))) body = body.concat(frame(f));
    }
    return body;
  }

  // a value shown, or what it designates when it is a pointer
  function aimed(sem) {
    for (let t; sem && (t = one(sem, "target"));) sem = one(t, "sem");
    return sem;
  }

  const numberOf = (sem, name) => sem ? val(one(sem, name)) : "";

  // the names of the attributes of the items of a list ( or a map ), when they are all objects of the same shape: drawn as a table
  function columnsOf(sem) {
    const rows = each(sem, "part");
    let names = null;
    if (rows.length < 2 || !["list", "map"].includes(numberOf(sem, "form"))) return [];
    for (const r of rows) {
      const sub = aimed(one(r, "sem")), own = sub && !each(sub, "cut").length ? each(sub, "part").map(q => val(q)) : [];
      if (!own.length || own.includes("") || val(r) || (names && names.join("\n") !== own.join("\n")) || val(one(r, "type")) !== val(one(rows[0], "type"))) return [];
      names = own;
    }
    return names;
  }

  // what a value shows of itself: each part with its name, its key or its rank, its text and type -- and, under it, its own parts ( its text
  // goes when it is open: style `sum` ). One shown before is a reference to it ( styles `ref:N`, `id:N` )
  function partsDoc(sem, depth) {
    if (!(sem = aimed(sem))) return [];
    const pad = "  ".repeat(depth), ps = each(sem, "part"), cols = columnsOf(sem), out = [];
    const labels = ps.map((p, i) => one(p, "key") ? shownOf(one(p, "key")) : val(p) || `[${i}]`), subs = ps.map(p => aimed(one(p, "sem")));
    let cells = [], first = 0, wide = [];
    if (cols.length) {
      cells = subs.map(sub => each(sub, "part").map(q => { const t = shownOf(q), long = cpLen(t) > 40; return [long ? Array.from(t).slice(0, 39).join("") + "…" : t, aimed(one(q, "sem")), long]; }));
      first = Math.max(...labels.map(cpLen));
      wide = cols.map((c, k) => Math.max(cpLen(c), ...cells.map(row => cpLen(row[k][0]))));
      const ty = val(one(ps[0], "type"));
      out.push(["line", [S(pad + " ".repeat(first) + cols.map((c, k) => "  " + c + " ".repeat(wide[k] - cpLen(c))).join("") + (ty ? "  " + ty : ""), "dim")]]);
    }
    ps.forEach((p, i) => {
      const ty = val(one(p, "type")), sub = subs[i], key = one(p, "key"), num = numberOf(sub, "id"), ref = numberOf(sub, "ref");
      const head = [S(pad), S(labels[i], num ? "id:" + num : "b")];
      let body = partsDoc(sub, depth + 1);
      if (cols.length) {
        let end = first - cpLen(labels[i]);
        cells[i].forEach(([text, at], k) => {
          const n = numberOf(at, "id"), r = numberOf(at, "ref");
          head.push(S(" ".repeat(end + 2)), S(text, r ? "ref:" + r : n ? "id:" + n : null));
          end = wide[k] - cpLen(text);
        });
        body = body.filter((_, k) => { const [, at, long] = cells[i][k]; return long || (at && each(at, "part").length); });   // what the row does not say already
      } else {
        if (body.length) head.push(S(": " + shownOf(p), "sum"));
        else head.push(S(": "), S(shownOf(p), ref ? "ref:" + ref : null));
        if (ty) head.push(S("  " + ty, "dim"));
      }
      const inside = key ? partsDoc(one(key, "sem"), depth + 2) : [];
      if (inside.length) body = [["fold", [S(pad + "  "), S("key", "dim")], inside, false]].concat(body);
      out.push(body.length ? ["fold", head, body, false] : ["line", head]);
    });
    return out.concat(each(sem, "cut").map(x => ["line", [S(pad + "... " + val(x), "dim")]]));
  }

  // the data of a value as it is in memory: its type, its place, its number -- or its parts, its live variant, what it points at
  function rawDoc(it, label, depth) {
    const ty = val(one(it, "type")), bits = val(one(it, "bits")), off = val(one(it, "offset")), value = val(one(it, "value")), pad = "  ".repeat(depth);
    const meta = [].concat(ty ? [ty] : [], bits ? [bits + " bits"] : [], off ? ["@" + off] : []).join(" \u00b7 ");
    const head = [S(pad), S(label, "b")].concat(meta ? [S("  " + meta, "dim")] : [], value ? [S(" = " + value.replace(/\n/g, "\\n"))] : []);
    const body = [];
    for (const x of each(it, "part")) body.push(...rawDoc(x, val(x), depth + 1));
    for (const x of each(it, "variant")) body.push(...rawDoc(x, "variant " + val(x), depth + 1));
    for (const t of each(it, "target")) {
      const sub = [];
      each(t, "item").forEach((x, i) => sub.push(...rawDoc(x, `[${i}]`, depth + 2)));
      for (const x of each(t, "cut")) sub.push(["line", [S(pad + "    ... " + val(x), "dim")]]);
      const th = [S(pad + "  "), S("-> " + val(t), "dim")];
      body.push(sub.length ? ["fold", th, sub, depth < 1] : ["line", th]);
    }
    for (const x of each(it, "cut")) body.push(["line", [S(pad + "  ... " + val(x), "dim")]]);
    return body.length ? [["fold", head, body, depth < 2]] : [["line", head]];
  }

  // one line: `a -> 12, b + 1 -> 42`, each value as wide as those of the lines before; the place and the hour at the right end
  function layoutInfo(r, opts) {
    const widths = opts.columns.see(r), args = each(r, "arg"), left = [], pops = [];
    const group = val(one(r, "time")) + "/" + val(one(r, "elapsed"));
    args.forEach((a, i) => {
      const text = shownOf(a);
      if (val(a)) {
        const raw = one(a, "raw"), sem = one(a, "sem");
        left.push(S(val(a).replace(/\n/g, " ") + " -> ", "dim"), S(text || '""', "pop", null, pops.length));
        pops.push([val(a), val(one(a, "type")), val(sem), partsDoc(sem, 1), raw ? rawDoc(raw, "", 0) : [], `${group}/${i}`, sem ? val(one(aimed(sem), "id")) : ""]);
      } else left.push(S(text));                                  // (a text written as it is)
      if (i + 1 < args.length) left.push(S("," + spaces(1 + Math.max(0, widths[i] - cpLen(text)))));
    });
    const at = parseAt(val(one(r, "at"))), hour = val(one(r, "time"));
    const right = at ? [S(where(at, opts), null, atLink(at))] : [];
    if (hour) right.push(S((right.length ? "  " : "") + Array.from(hour.split("T").pop()).slice(0, 12).join(""), "dim"));
    const room = (opts.width || opts.window) - left.concat(right).reduce((n, s) => n + cpLen(s[0]), 0);
    const frames = each(r, "frame");
    return [["info", right.length ? left.concat([S(spaces(Math.max(2, room)))], right) : left, frames.length > 1 ? framesDoc(frames, "", opts) : [], left, right, pops]];
  }

  function layoutError(r, opts) {
    const sev = has(SEVERITY, r.name) ? SEVERITY[r.name] : "info";
    const code = val(r), msg = val(one(r, "message")), ind = spaces(opts.indent);
    const at = parseAt(val(one(r, "at"))), srcRows = sourceRows(r);
    let head = [];
    if (at) head.push(S(where(at, opts), null, atLink(at)), S(": "));
    head = head.concat([S(r.name, sev)], code ? [S(`[${code}]`, "dim")] : [], [S(": ", "b")]);
    let doc = wrap(head, msg, "b", opts, 4);
    const first = doc[0];
    doc = doc.slice(1);
    if (at) doc = doc.concat(excerpt(srcRows, at, 2, opts));
    for (const n of each(r, "note")) {
      const nat = parseAt(val(one(n, "at"))), nrows = sourceRows(n);
      const here = !!(nat && at && nat[0] === at[0] && nat[1] === at[1] && nat[3] === at[1]);
      const line = wrap([S(ind), S("note", "info"), S(": ")], val(n), "dim", opts, opts.indent + 6);
      const tail = here ? [S(` (column ${nat[2]})`, "dim")]
        : nat ? [S(" (", "dim"), S(where(nat, opts), null, atLink(nat)), S(")", "dim")] : [];
      if (tail.length) {
        const [kind, spans] = line[line.length - 1];
        line[line.length - 1] = [kind, spans.concat(tail)];
      }
      if (nat && !here)     // (a note with an extract of its own folds in html: its line, then its extract)
        doc.push(["fold", line[0][1], line.slice(1).concat(excerpt(nrows, nat, 2 + opts.indent, opts)), true]);
      else doc = doc.concat(line);
    }
    const help = one(r, "help");
    if (help) doc = doc.concat(wrap([S(ind), S("help", "ok"), S(": ")], val(help), "dim", opts, opts.indent + 6));
    const frames = each(r, "frame");
    if (frames.length > 1) {       // (one frame is the place already said)
      doc.push(["fold", [S(ind), S("call stack (innermost first):", "dim")], framesDoc(frames, ind, opts), false]);
    }
    return doc.length ? [["fold", first[1], doc, true]] : [first];
  }

  function fraction(done) {
    done = strip(done);
    let f, m;
    if ((m = new RegExp("^(\\d+(?:\\.\\d+)?)[" + WS + "]*/[" + WS + "]*(\\d+(?:\\.\\d+)?)$").exec(done))) {
      f = parseFloat(m[2]) ? parseFloat(m[1]) / parseFloat(m[2]) : null;
    } else if (new RegExp("^(\\d+(?:\\.\\d+)?)[" + WS + "]*%$").test(done)) {
      f = Number(done.slice(0, -1)) / 100;
    } else if (/^\d*\.?\d+$/.test(done)) {
      f = Number(done);
    } else return null;
    return f === null ? null : Math.max(0, Math.min(1, f));
  }

  // Python's round(): halves go to the even neighbour
  function roundEven(x) {
    const r = Math.round(x);
    return Math.abs(x % 1) === 0.5 && r % 2 !== 0 ? r - 1 : r;
  }

  const BAR = 20;

  function layoutStep(r) {
    const done = strip(val(one(r, "done")));
    const frac = done ? fraction(done) : null;
    const spans = [S("step", "info")];
    if (val(r)) spans.push(S(": "), S(val(r), "b"));
    if (frac !== null) {
      const full = roundEven(frac * BAR);
      spans.push(S("  ["), S("#".repeat(full) + "-".repeat(BAR - full), "bar", null, frac), S("]"));
    }
    if (done) spans.push(S("  " + done));
    const facts = Object.entries(r.fields).filter(([k]) => k !== "done" && k !== "v").map(([k, xs]) => `${k}=${xs.map(val).join(", ")}`);
    if (facts.length) spans.push(S("  " + facts.join("  "), "dim"));
    return [["line", spans]];
  }

  function layoutTree(it, name, tag, depth) {
    const first = val(it).split("\n")[0], rest = val(it).split("\n").slice(1);
    const head = [S("  ".repeat(depth)), S(name, "b")].concat(tag ? [S(`[${tag}]`, "dim")] : [], first ? [S(": " + first)] : []);
    const pad = "  ".repeat(depth + 1);
    let lines = rest.map(r => ["line", [S(pad + r)]]);
    for (const [k, xs] of Object.entries(it.fields))
      for (const x of xs) lines = lines.concat(layoutTree(x, k, null, depth + 1));
    return lines.length ? [["fold", head, lines, depth === 0]] : [["line", head]];
  }

  function layout(rec, opts) {
    opts = Opts(opts);
    if ("raw" in rec) return [["raw", rec.raw]];
    const name = rec.name;
    if (has(SEVERITY, name)) return layoutError(rec, opts);
    if (name === "step") return layoutStep(rec);
    if (name === "info") return layoutInfo(rec, opts);
    if (name === "stdout" && !Object.keys(rec.fields).length) return val(rec).split("\n").map(l => ["raw", l]);
    return layoutTree(rec, name, rec.tag, 0);
  }

  // ── serializers: doc -> text | html ────────────────────────────────────────

  // Python's os.path.normpath for a posix path
  function normpath(path) {
    if (path === "") return ".";
    const lead = path.startsWith("//") && !path.startsWith("///") ? 2 : path.startsWith("/") ? 1 : 0;
    const out = [];
    for (const c of path.split("/")) {
      if (c === "" || c === ".") continue;
      if (c !== ".." || (!lead && !out.length) || (out.length && out[out.length - 1] === "..")) out.push(c);
      else if (out.length) out.pop();
    }
    return "/".repeat(lead) + out.join("/") || ".";
  }

  // urllib.parse.quote(s) (safe "/"): UTF-8 bytes of everything but A-Za-z0-9_.-~ percent-encoded
  function quote(s) {
    let out = "";
    for (const c of s) {
      if (/^[A-Za-z0-9_.\-~\/]$/.test(c)) out += c;
      else for (const b of new TextEncoder().encode(c)) out += "%" + (b < 16 ? "0" : "") + b.toString(16).toUpperCase();
    }
    return out;
  }

  function hostname() {
    try { if (typeof require === "function") return require("os").hostname(); } catch (e) { /* a browser */ }
    return "";
  }

  function linkUri(link, opts) {
    const m = AT.exec(link), path = m[1];
    const cwd = opts.cwd || (typeof process !== "undefined" && process.cwd ? process.cwd() : "");
    const abs = path.startsWith("/") ? path : normpath(cwd === "" || cwd.endsWith("/") ? cwd + path : cwd + "/" + path);
    const vars = { abs: quote(abs), path, line: m[2], col: m[3], host: opts.host !== null && opts.host !== undefined ? opts.host : hostname() };
    return (opts.link || "file://{host}{abs}").replace(/\{\{|\}\}|\{([A-Za-z_]+)\}/g,
      (s, k) => s === "{{" ? "{" : s === "}}" ? "}" : has(vars, k) ? vars[k] : s);
  }

  function merge(spans) {
    const out = [];
    for (const s of spans) {
      const last = out[out.length - 1];
      if (last && last[1] === s[1] && last[2] === s[2] && s[1] !== "bar" && last[3] === null && s[3] === null)
        out[out.length - 1] = [last[0] + s[0], last[1], last[2], last[3]];
      else if (s[0] !== "") out.push(s);
    }
    return out;
  }

  function flat(doc, out) {
    for (const it of doc) {
      if (it[0] === "fold" || it[0] === "info") { out.push(["line", it[1]]); flat(it[2], out); }
      else out.push(it);
    }
    return out;
  }

  function spanText(s, opts) {
    let text = s[0];
    const code = [has(STYLE_CODE, s[1]) ? STYLE_CODE[s[1]] : null, s[2] ? "4" : null].filter(Boolean).join(";");   // (a position is underlined)
    if (opts.color && code) text = `\x1b[${code}m${text}\x1b[0m`;
    if (opts.links && s[2]) text = `\x1b]8;;${linkUri(s[2], opts)}\x1b\\${text}\x1b]8;;\x1b\\`;
    return text;
  }

  const esc = s => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

  // Python's f"{x:.3f}" (round half to even on the exact value; toFixed rounds an exact tie up)
  function fixed3(x) {
    const t = x * 16;
    if (Number.isInteger(t) && t % 2 !== 0) {     // x = odd/16: an exact tie at the third decimal
      const lo = Math.floor(x * 1000);
      return ((lo % 2 === 0 ? lo : lo + 1) / 1000).toFixed(3);
    }
    return x.toFixed(3);
  }

  function spanHtml(s, opts) {
    const [text, style, link, data] = s;
    if (style === "bar") return `<progress class="bar" value="${fixed3(data)}" max="1" title="${esc(text)}"></progress>`;
    let h = esc(text);
    if (style && style.startsWith("ref:"))     // (a click goes to the value shown before)
      h = `<button class="ref" type="button" onclick="let d=this.closest('.panel').querySelector('[data-id=&quot;${esc(style.slice(4))}&quot;]');if(d){for(let e=d;e=e.parentElement.closest('.sem details.cfold');)e.open=true;d.scrollIntoView({block:'nearest'});d.classList.add('hit');setTimeout(()=>d.classList.remove('hit'),900)}">${h}</button>`;
    else if (style && style.startsWith("id:")) h = `<span class="s-b" data-id="${esc(style.slice(3))}">${h}</span>`;
    else if (style && style !== "pop") h = `<span class="s-${style}">${h}</span>`;
    if (link) {
      const href = opts.link ? ` href="${esc(linkUri(link, opts))}"` : "";
      h = `<a class="at" data-at="${esc(link)}"${href}>${h}</a>`;
    }
    return h;
  }

  const CLOSE = `<button class="close" type="button" title="close" onclick="this.closest('details').open=false">&#215;</button>`;
  const STACK = `<svg class="ico" viewBox="0 0 16 16" role="img" aria-label="call stack"><path d="M3.2 5.2A5.5 5.5 0 1 1 2.5 8M3 2.2v3.2h3.2M8 5v3.2l2.2 1.4"/></svg>`;

  // the values (a click opens the panel of one, another closes it, as its cross does), then what stays at the right
  function infoHtml(it, opts) {
    const [, , stack, left, right, pops] = it;
    const panel = (what, title, inside) => `<details class="pop"><summary>${what}</summary><div class="panel"><div class="title">${CLOSE}${title}</div>${inside}</div></details>`;
    const vals = merge(left).map(s => {
      if (s[1] !== "pop") return spanHtml(s, opts);
      const [title, ty, text, parts, raw, group, num] = pops[s[3]], tab = `<label><input type="radio" name="${esc(group)}"`;
      const inside = (raw.length ? `<div class="tabs">${tab} checked>sem</label>${tab}>raw</label></div>` : "") + `<div class="view sem">${parts.length ? "" : esc(text)}${htmlItems(parts, opts).join("")}</div>` +
        (raw.length ? `<div class="view data">${htmlItems(raw, opts).join("")}</div>` : "");
      return panel(esc(s[0]), `<b${num ? ` data-id="${esc(num)}"` : ""}>${esc(title)}</b> <span class="s-dim">${esc(ty)}</span>`, inside);
    }).join("");
    const end = stack.length ? panel(STACK, "<b>call stack</b>", htmlItems(stack, opts).join("")) + "  " : "";
    return `<div class="l info"><span class="vals">${vals}</span><span class="right">${end}${merge(right).map(s => spanHtml(s, opts)).join("")}</span></div>`;
  }

  function htmlItems(doc, opts) {
    return doc.map(it => {
      if (it[0] === "line") return '<div class="l">' + merge(it[1]).map(s => spanHtml(s, opts)).join("") + "</div>";
      if (it[0] === "raw") return `<div class="l raw">${esc(it[1])}</div>`;
      if (it[0] === "info") return infoHtml(it, opts);
      const summary = merge(it[1]).map(s => spanHtml(s, opts)).join("");
      return `<details class="cfold"${it[3] ? " open" : ""}><summary class="l">${summary}</summary>${htmlItems(it[2], opts).join("")}</details>`;
    });
  }

  // (String.raw: the file chan.css holds `\25B8`, and tools/sync_css.py copies it as it is between these markers)
  const CSS = String.raw/*css*/`.chan { font: 13px/1.3 ui-monospace, Menlo, monospace; padding-left: 1.6ch; }
.chan details, .chan summary, .chan .l { margin: 0; padding: 0; border: 0; border-radius: 0; background: none; box-shadow: none; color: inherit; }
.chan .l { white-space: pre; } .chan .raw { opacity: .85; }
.chan details.cfold > summary { cursor: pointer; list-style: none; position: relative; } .chan details.cfold > summary::-webkit-details-marker { display: none; }
.chan details.cfold > summary::before { content: "\25B8"; position: absolute; left: -1.5ch; opacity: .45; font-size: .85em; }
.chan details.cfold[open] > summary::before { content: "\25BE"; }
.chan .s-b { font-weight: 700; } .chan .s-dim { opacity: .55; } .chan .s-err, .chan .s-caret { color: #e5584a; font-weight: 700; }
.chan .s-warn { color: #d9a400; font-weight: 700; } .chan .s-info { color: #2aa6c4; font-weight: 700; } .chan .s-ok { color: #3aa86a; font-weight: 700; }
.chan a.at { color: inherit; text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 2px; } .chan a.at:hover { text-decoration-thickness: 2px; } .chan progress.bar { width: 14ch; height: .8em; vertical-align: baseline; }
.chan .info { display: flex; justify-content: space-between; gap: 2ch; } .chan .info .right { flex: none; opacity: .8; } .chan .info .vals { min-width: 0; white-space: pre-wrap; }
.chan details.pop { display: inline-block; position: relative; } .chan details.pop > summary { cursor: pointer; list-style: none; border-radius: 3px; background: #8882; } .chan details.pop > summary::-webkit-details-marker { display: none; }
.chan details.pop > summary:hover, .chan details.pop[open] > summary { background: #8885; }
.chan .panel { position: absolute; z-index: 20; left: 0; top: 1.5em; min-width: 36ch; max-width: 100ch; max-height: 60vh; overflow: auto; resize: both; white-space: pre; padding: 6px 12px 10px; color: CanvasText; background: Canvas; border: 1px solid #8888; border-radius: 6px; box-shadow: 0 6px 24px #0006; }
.chan .right .panel { left: auto; right: 0; } .chan .panel .title { padding: 0 3ch 4px 0; } .chan .panel .close { position: absolute; top: 3px; right: 4px; padding: 0 6px; border: 0; background: none; color: inherit; font: inherit; font-size: 1.3em; line-height: 1; opacity: .6; cursor: pointer; } .chan .panel .close:hover { opacity: 1; }
.chan .ico { width: 1.1em; height: 1.1em; vertical-align: -.2em; margin: 0 3px; fill: none; stroke: currentColor; stroke-width: 1.4; stroke-linecap: round; stroke-linejoin: round; } .chan .tabs { border-bottom: 1px solid #8885; margin-bottom: 6px; }
.chan .tabs label { display: inline-block; padding: 0 1ch; cursor: pointer; opacity: .6; } .chan .tabs input { position: absolute; opacity: 0; } .chan .tabs label:has(input:checked) { opacity: 1; border-bottom: 2px solid; } .chan .tabs label:has(input:focus-visible) { outline: 1px solid; }
.chan .panel .data { display: none; padding-left: 1.6ch; } .chan .panel:has(label:last-child input:checked) .data { display: block; } .chan .panel:has(label:last-child input:checked) .sem { display: none; }
.chan details.cfold[open] > summary .s-sum { display: none; } .chan .ref { padding: 0; border: 0; background: none; color: #2aa6c4; font: inherit; cursor: pointer; } .chan .ref:hover { text-decoration: underline; } .chan .hit { outline: 2px solid #2aa6c4; outline-offset: 2px; }
`/*end css*/;

  // medium "text": plain, or with `opts.color` / `opts.links` ANSI and OSC 8; folds are flattened. medium "html": a `<div class="chan">`.
  function render(doc, medium = "text", opts) {
    opts = Opts(opts);
    if (medium === "html") return '<div class="chan">' + htmlItems(doc, opts).join("") + "</div>";
    return flat(doc, []).map(it => it[0] === "raw" ? it[1] : merge(it[1]).map(s => spanText(s, opts)).join("")).join("\n");
  }

  function renderRecords(records, medium = "text", opts) {
    opts = Opts(opts);
    let doc = [];
    for (const r of records) opts.columns.see(r);     // (all of them first: the widest is known from the first line on)
    for (const r of records) doc = doc.concat(layout(r, opts));
    return render(doc, medium, opts);
  }

  function renderText(text, medium = "text", opts) { return renderRecords(parse(text), medium, opts); }

  // `lines`: an iterable of lines; `write(str)` gets each drawn piece. What is not chan is passed through in order.
  function renderStream(lines, write, medium = "text", opts) {
    opts = Opts(opts);
    const p = new Parser();
    const emit = recs => { for (const r of recs) write(renderRecords([r], medium, opts) + "\n"); };
    for (const line of lines) emit(p.feed(line));
    emit(p.flush());
  }

  return { parse, encode, Parser, item, COLUMN, Opts, parseOpts, layout, render, renderRecords, renderText, renderStream, Columns, CSS };
})();
if (typeof module !== "undefined" && module.exports) module.exports = chan;
