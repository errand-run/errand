// What a view's page may write ( ADR 0049 ): only to a target that exists, beside which a file `<target>.errand-post`
// says on what terms.
//
//	POST <view>/.errand/post/<path>[?name=<sent name>]    the body, raw     { path, bytes } -- or { error }
//	GET  <view>/.errand/run/<name>                         -> errand's page, /r/<name>
//
// Every post accepted is a line of `<view>/.posted`, which `errand posted DIR [TARGET …]` waits on.

package page

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/errand-run/errand/internal/kit"
)

const (
	postSuffix  = ".errand-post"
	postJournal = ".posted"
	postCeiling = 100 << 20
)

// postRule: what a `.errand-post` file allows
type postRule struct {
	mode  string // append | replace | new
	max   int64
	count int
	types []string
	once  bool
	for_  time.Duration
}

var postMu sync.Mutex // ( posts are written one at a time: one server per user )

// readPostRule: the rule of a `.errand-post` file; a word errand does not know refuses everything
func readPostRule(path string, dir bool) (postRule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return postRule{}, err
	}
	r := postRule{mode: "append", max: 64 << 10}
	if dir {
		r.mode, r.max = "new", 10<<20
	}
	for i, line := range strings.Split(string(data), "\n") {
		if k := strings.Index(line, "#"); k >= 0 {
			line = line[:k]
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		bad := func(why string) (postRule, error) {
			return postRule{}, fmt.Errorf("%s:%d: %s", filepath.Base(path), i+1, why)
		}
		one := func() (string, bool) { return strings.Join(f[1:], " "), len(f) == 2 }
		switch f[0] {
		case "append", "replace", "new":
			if len(f) != 1 {
				return bad(f[0] + " takes nothing after it")
			}
			if (f[0] == "new") != dir {
				return bad(f[0] + " is for a " + map[bool]string{true: "file", false: "directory"}[f[0] != "new"] + " target")
			}
			r.mode = f[0]
		case "once":
			if len(f) != 1 {
				return bad("once takes nothing after it")
			}
			r.once = true
		case "max":
			v, ok := one()
			n, err := parseSize(v)
			if !ok || err != nil {
				return bad("max SIZE ( 64k, 20M )")
			}
			r.max = n
		case "count":
			v, ok := one()
			n, err := strconv.Atoi(v)
			if !ok || err != nil || n < 0 || !dir {
				return bad("count N, for a directory target")
			}
			r.count = n
		case "types":
			if len(f) < 2 || !dir {
				return bad("types EXT …, for a directory target")
			}
			for _, t := range f[1:] {
				r.types = append(r.types, strings.ToLower(strings.TrimPrefix(t, ".")))
			}
		case "for":
			v, ok := one()
			d, err := parseDuration(v)
			if !ok || err != nil {
				return bad("for DURATION ( 14d, 2h, 30m )")
			}
			r.for_ = d
		default:
			return bad(fmt.Sprintf("%q: not a word of .errand-post ( append replace new once max count types for )", f[0]))
		}
	}
	if r.max > postCeiling {
		r.max = postCeiling
	}
	return r, nil
}

func parseSize(s string) (int64, error) {
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "k"), strings.HasSuffix(s, "K"):
		mult, s = 1<<10, s[:len(s)-1]
	case strings.HasSuffix(s, "M"):
		mult, s = 1<<20, s[:len(s)-1]
	case strings.HasSuffix(s, "G"):
		mult, s = 1<<30, s[:len(s)-1]
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("not a size")
	}
	return n * mult, nil
}

func parseDuration(s string) (time.Duration, error) {
	if n, ok := strings.CutSuffix(s, "d"); ok {
		d, err := strconv.Atoi(n)
		if err != nil || d < 0 {
			return 0, errors.New("not a duration")
		}
		return time.Duration(d) * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}

type postError struct {
	code int
	msg  string
}

func (e postError) Error() string { return e.msg }

func refuse(code int, f string, a ...any) error { return postError{code, fmt.Sprintf(f, a...)} }

// viewPost: a post of a view's page, to one of its targets
func (w *webServer) viewPost(rw http.ResponseWriter, r *http.Request, dir string, rest []string) {
	got, err := w.post1(rw, r, dir, rest)
	if err != nil {
		code := http.StatusBadRequest
		var pe postError
		if errors.As(err, &pe) {
			code = pe.code
		}
		sendJSON(rw, code, map[string]any{"error": err.Error()})
		return
	}
	sendJSON(rw, 200, got)
}

func (w *webServer) post1(rw http.ResponseWriter, r *http.Request, dir string, rest []string) (map[string]any, error) {
	if r.Method != http.MethodPost {
		return nil, refuse(http.StatusMethodNotAllowed, "a post")
	}
	if o, err := url.Parse(r.Header.Get("Origin")); err != nil || o.Host != r.Host {
		return nil, refuse(http.StatusForbidden, "not from this page")
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, refuse(http.StatusNotFound, "no such view here")
	}
	if held, err := filepath.EvalSymlinks(filepath.Join(kit.LocalCache(), "views")); err == nil && strings.HasPrefix(root, held+string(filepath.Separator)) {
		return nil, refuse(http.StatusForbidden, "this view is a copy of a directory of another machine: a post would not reach it")
	}
	rel, err := url.PathUnescape(strings.Join(rest, "/"))
	if err != nil || rel == "" {
		return nil, refuse(http.StatusNotFound, "no target")
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			return nil, refuse(http.StatusForbidden, "%s: not a target ( hidden, or not a plain path )", rel)
		}
	}
	if strings.HasSuffix(rel, postSuffix) || strings.HasSuffix(rel, postSuffix+".used") {
		return nil, refuse(http.StatusForbidden, "%s: an authorization is not a target", rel)
	}
	target := filepath.Join(root, filepath.FromSlash(rel))
	if real, err := filepath.EvalSymlinks(target); err != nil || real != target { // ( no link anywhere below the view )
		return nil, refuse(http.StatusForbidden, "%s: no such target, or through a link", rel)
	}
	ruleFile := target + postSuffix
	st, err := os.Lstat(ruleFile)
	if err != nil || !st.Mode().IsRegular() {
		return nil, refuse(http.StatusForbidden, "%s: no %s beside it", rel, filepath.Base(ruleFile))
	}
	tst, err := os.Stat(target)
	if err != nil {
		return nil, refuse(http.StatusNotFound, "%s: not there", rel)
	}
	rule, err := readPostRule(ruleFile, tst.IsDir())
	if err != nil {
		return nil, refuse(http.StatusForbidden, "%v", err)
	}
	if rule.for_ > 0 && time.Since(st.ModTime()) > rule.for_ {
		return nil, refuse(http.StatusForbidden, "%s: the right ended %s", rel, st.ModTime().Add(rule.for_).Format("02/01 15:04"))
	}
	if r.ContentLength > rule.max {
		return nil, refuse(http.StatusRequestEntityTooLarge, "%s: at most %d bytes a post", rel, rule.max)
	}
	body, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, rule.max))
	if err != nil {
		return nil, refuse(http.StatusRequestEntityTooLarge, "%s: at most %d bytes a post", rel, rule.max)
	}

	postMu.Lock()
	defer postMu.Unlock()
	if _, err := os.Lstat(ruleFile); err != nil { // ( spent by the post before )
		return nil, refuse(http.StatusForbidden, "%s: no %s beside it", rel, filepath.Base(ruleFile))
	}
	line := map[string]any{"t": kit.Seconds(time.Now()), "target": rel, "bytes": len(body)}
	var path string
	switch rule.mode {
	case "append":
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			return nil, err
		}
		at, _ := f.Seek(0, io.SeekEnd)
		_, err = f.Write(body)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
		path, line["at"] = rel, at
	case "replace":
		tmp := filepath.Join(filepath.Dir(target), fmt.Sprintf(".%s.%d.tmp", filepath.Base(target), os.Getpid()))
		if err := os.WriteFile(tmp, body, tst.Mode().Perm()); err != nil {
			return nil, err
		}
		if err := os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
			return nil, err
		}
		path, line["at"] = rel, 0
	case "new":
		name, err := receive(target, r.URL.Query().Get("name"), body, rule)
		if err != nil {
			return nil, err
		}
		path = rel + "/" + name
	}
	line["path"] = path
	if rule.once {
		_ = os.Rename(ruleFile, ruleFile+".used")
	}
	if f, err := os.OpenFile(filepath.Join(root, postJournal), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644); err == nil {
		b, _ := json.Marshal(line)
		_, _ = f.Write(append(b, '\n'))
		_ = f.Close()
	}
	return map[string]any{"path": path, "bytes": len(body)}, nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// receive: a file sent to a directory target, under a name of errand's: never one there already
func receive(dir, sent string, body []byte, rule postRule) (string, error) {
	sent = filepath.Base(sent)
	clean := func(s string) string { return strings.Trim(unsafeName.ReplaceAllString(s, "-"), ".-") }
	stem, ext0 := clean(strings.TrimSuffix(sent, filepath.Ext(sent))), clean(filepath.Ext(sent))
	if stem == "" {
		stem = "file"
	}
	sent = stem
	if ext0 != "" {
		sent += "." + ext0
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(sent), "."))
	if len(rule.types) > 0 {
		ok := false
		for _, t := range rule.types {
			ok = ok || t == ext
		}
		if !ok {
			return "", refuse(http.StatusUnsupportedMediaType, "%s: not one of %s", sent, strings.Join(rule.types, " "))
		}
	}
	if !looksLike(ext, body) {
		return "", refuse(http.StatusUnsupportedMediaType, "%s: its content is not a %s", sent, ext)
	}
	if rule.count > 0 {
		entries, _ := os.ReadDir(dir)
		n := 0
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), ".") {
				n++
			}
		}
		if n >= rule.count {
			return "", refuse(http.StatusForbidden, "%s: holds %d files already, its most", filepath.Base(dir), n)
		}
	}
	stem = time.Now().Format("2006-01-02_15h04m05") + "-" + stem
	for i := 1; ; i++ {
		name := stem
		if i > 1 {
			name += fmt.Sprintf("-%d", i)
		}
		name += filepath.Ext(sent)
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(body)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return name, err
	}
}

// looksLike: whether the content is what its extension says, for the kinds that say it in their first bytes
func looksLike(ext string, body []byte) bool {
	kind := http.DetectContentType(body)
	switch ext {
	case "png":
		return kind == "image/png"
	case "jpg", "jpeg":
		return kind == "image/jpeg"
	case "gif":
		return kind == "image/gif"
	case "webp":
		return kind == "image/webp"
	case "pdf":
		return kind == "application/pdf"
	}
	return true
}

// runLink: a view's relative link to a run, sent to errand's page by the name the view was reached by
func (w *webServer) runLink(rw http.ResponseWriter, r *http.Request, rest []string) {
	host := "127.0.0.1"
	if h := r.Host; strings.HasPrefix(h, "localhost:") || h == "localhost" {
		host = "localhost"
	}
	port := w.said.Port
	if w.said.Public > 0 {
		port = w.said.Public
	}
	name, _ := url.PathUnescape(strings.Join(rest, "/"))
	http.Redirect(rw, r, fmt.Sprintf("http://%s:%d/r/%s", host, port, url.PathEscape(name)), http.StatusSeeOther)
}

// ── errand posted DIR [TARGET …] ──────────────────────────────────────────────

// postedMain: waits for the next post to one of the targets ( any when none is named ), and prints it
func postedMain(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "errand posted DIR [TARGET …]")
		return 2
	}
	dir := args[0]
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		fmt.Fprintln(os.Stderr, "errand posted:", dir+": not a directory")
		return 1
	}
	wanted := map[string]bool{}
	for _, t := range args[1:] {
		wanted[strings.Trim(filepath.ToSlash(t), "/")] = true
	}
	journal := filepath.Join(dir, postJournal)
	var from int64
	if st, err := os.Stat(journal); err == nil {
		from = st.Size()
	}
	go servedWhileWaiting(10 * time.Second) // ( what is waited for comes through the server: alive.go )
	for {
		lines, end := readJournal(journal, from)
		from = end
		said := false
		for _, l := range lines {
			if len(wanted) > 0 && !wanted[l.Target] {
				continue
			}
			said = true
			printPost(dir, l)
		}
		if said {
			return 0
		}
		time.Sleep(300 * time.Millisecond)
	}
}

type postLine struct {
	T      float64 `json:"t"`
	Target string  `json:"target"`
	Path   string  `json:"path"`
	At     *int64  `json:"at"`
	Bytes  int64   `json:"bytes"`
}

// readJournal: the whole lines of the journal from an offset, and where they end
func readJournal(path string, from int64) ([]postLine, int64) {
	f, err := os.Open(path)
	if err != nil {
		return nil, from
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, from
	}
	var out []postLine
	rd := bufio.NewReader(f)
	for {
		b, err := rd.ReadBytes('\n')
		if err != nil { // ( a line not ended yet is read next time )
			return out, from
		}
		from += int64(len(b))
		var l postLine
		if json.Unmarshal(b, &l) == nil {
			out = append(out, l)
		}
	}
}

func printPost(dir string, l postLine) {
	p := filepath.Join(dir, filepath.FromSlash(l.Path))
	if l.At == nil { // a file received
		fmt.Printf("received %s ( %d bytes )\n", p, l.Bytes)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		fmt.Printf("posted to %s, gone since\n", p)
		return
	}
	defer f.Close()
	buf := make([]byte, l.Bytes)
	n, _ := f.ReadAt(buf, *l.At)
	fmt.Print(string(buf[:n]))
	if n > 0 && buf[n-1] != '\n' {
		fmt.Println()
	}
}
