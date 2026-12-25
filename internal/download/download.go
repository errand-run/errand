// A file by its URL ( ADR 0013 ), and the requests of runs that have no way to it ( ADR 0035 ). Since ADR 0045 the copies
// are in the cache of the file system that asks ( package data ); what is here is how a URL is fetched, how a request
// is left and answered, and the project's own downloads of before, still read:
//
//	<root>/errand-cache/downloads/<sha256>/<its name>          a file fetched before ADR 0045: read, never written any more
//	<root>/errand-cache/downloads/by-url/<hash of the URL>.json    which hash a URL gave, then
//	<dir>/.errand-work/                                        what is under way: parts, and
//	    wanted/<id>.json                                       a request left by a run that cannot reach its URL
//	    answers/<id>/answer.json                               its answer, where the run waits for it
//
// **A run with no way to its URL leaves a request, and waits.** No link is kept for it. It is answered by the first that
// has a way -- the agent that holds the run, the agent that one depends on, whoever follows the run from another
// machine ( which fetches it there, and sends it into the cache over there ). With nobody there, it waits: it is not lost.

package download

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/dirlock"
	"github.com/errand-run/errand/internal/kit"
)

const (
	downloadsZone2 = "errand-cache/downloads" // a project's downloads of before ADR 0045: read, never written
	workDir        = ".errand-work"           // excluded from every sync
)

// Want is a request a run left: a file it needs, and where it waits for the answer.
type Want struct {
	V      int    `json:"v"`
	ID     string `json:"id"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256,omitempty"`
	Name   string `json:"name"`
	Dir    string `json:"dir"` // the copies' directory, on the disk the run sees
	// the project of the run that asks: whoever follows its runs is told
	Project string  `json:"project,omitempty"`
	Answer  string  `json:"answer"` // where the run waits for it
	Host    string  `json:"host"`
	Since   float64 `json:"since"`
}

type wantAnswer struct {
	SHA256 string `json:"sha256,omitempty"`
	Error  string `json:"error,omitempty"`
}

// offlineError: there is no way from here to that URL -- as opposed to a way that leads to a refusal
type offlineError struct{ why string }

func (e offlineError) Error() string { return e.why }

func downloadsOf(root string) string { return filepath.Join(root, filepath.FromSlash(downloadsZone2)) }

// nameOf: the file's name, from the URL's path: what a tool that reads the extension needs
func NameFromURL(raw string) string {
	u, err := url.Parse(raw)
	path := raw
	if err == nil {
		path = u.Path
	}
	path = strings.TrimRight(path, "/")
	name := path[strings.LastIndex(path, "/")+1:]
	if un, err := url.PathUnescape(name); err == nil {
		name = un
	}
	var b strings.Builder
	for _, c := range name {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._-+", c) || c > 127 {
			b.WriteRune(c)
		} else {
			b.WriteByte('_')
		}
	}
	if name = strings.TrimLeft(b.String(), "."); name == "" {
		return "download"
	}
	return name
}

func urlKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])[:32]
}

// haveDownload: the file, if it is already here -- by its hash when given, else through the URL's index
func haveDownload(d, raw, sha, name string) string {
	if sha == "" {
		var got struct{ SHA256, Name string }
		data, err := os.ReadFile(filepath.Join(d, "by-url", urlKey(raw)+".json"))
		if err != nil || kit.JsonUnmarshal(data, &got) != nil || got.SHA256 == "" {
			return ""
		}
		sha = got.SHA256
		if got.Name != "" {
			name = got.Name
		}
	}
	p := filepath.Join(d, sha, name)
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

// surroundingsOf: a variable in the surroundings a download is made in -- those of whoever asked ( its proxy, what
// it says of its way out ), this process's when nobody said
func surroundingsOf(environ []string, name string) string {
	if environ == nil {
		return os.Getenv(name)
	}
	out := ""
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			out = v
		}
	}
	return out
}

// proxyOf: the proxy those surroundings name for a request, as `curl` and `pip` read it
func proxyOf(environ []string) func(*http.Request) (*url.URL, error) {
	if environ == nil {
		return http.ProxyFromEnvironment
	}
	return func(req *http.Request) (*url.URL, error) {
		host := req.URL.Hostname()
		for _, no := range strings.Split(surroundingsOf(environ, "NO_PROXY")+","+surroundingsOf(environ, "no_proxy"), ",") {
			if no = strings.TrimSpace(strings.TrimPrefix(no, ".")); no != "" && (no == "*" || host == no || strings.HasSuffix(host, "."+no)) {
				return nil, nil
			}
		}
		for _, name := range []string{req.URL.Scheme + "_proxy", strings.ToUpper(req.URL.Scheme) + "_PROXY", "ALL_PROXY", "all_proxy"} {
			if p := surroundingsOf(environ, name); p != "" {
				if !strings.Contains(p, "://") {
					p = "http://" + p
				}
				return url.Parse(p)
			}
		}
		return nil, nil
	}
}

// FetchURL: `raw` into `d/<its hash>/name`, checked against `sha` when given -> its hash. An offlineError when
// there is no way to it; any other error for a way that led to a refusal, or contents that are not those asked.
func FetchURL(raw, d, name, sha string, environ []string, progress func(done, total int64)) (string, error) {
	if surroundingsOf(environ, "ERRAND_NO_INTERNET") != "" && !strings.HasPrefix(raw, "file:") && !strings.HasPrefix(raw, "git+file:") {
		return "", offlineError{raw + ": this place is said to have no way out ( ERRAND_NO_INTERNET )"}
	}
	parts := filepath.Join(d, workDir, "parts")
	if err := os.MkdirAll(parts, 0o755); err != nil {
		return "", err
	}
	var body io.ReadCloser
	var total int64
	from := raw
	if IsGit(raw) { // ( made here into an archive, then taken as a file )
		made, err := gitArchive(raw, parts, environ)
		if err != nil {
			return "", err
		}
		defer os.Remove(made)
		from = "file://" + made
	}
	if path, ok := strings.CutPrefix(from, "file://"); ok {
		f, err := os.Open(path)
		if err != nil {
			return "", fmt.Errorf("%s: %v", raw, err)
		}
		if st, err := f.Stat(); err == nil {
			total = st.Size()
		}
		body = f
	} else {
		req, err := http.NewRequest("GET", raw, nil)
		if err != nil {
			return "", fmt.Errorf("%s: %v", raw, err)
		}
		req.Header.Set("User-Agent", "errand")
		client := &http.Client{Transport: &http.Transport{Proxy: proxyOf(environ),
			DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout:   30 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second}}
		resp, err := client.Do(req)
		if err != nil { // never got an answer: no way from here
			var said *url.Error
			if errors.As(err, &said) {
				err = said.Err
			}
			return "", offlineError{fmt.Sprintf("%s: %v", raw, err)}
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			resp.Body.Close()
			return "", fmt.Errorf("%s: %s", raw, resp.Status)
		}
		body, total = resp.Body, resp.ContentLength
	}
	defer body.Close()
	part := filepath.Join(parts, fmt.Sprintf("%s.%d.%d", name, os.Getpid(), time.Now().UnixNano()))
	f, err := os.Create(part)
	if err != nil {
		return "", err
	}
	defer os.Remove(part)
	h := sha256.New()
	buf := make([]byte, 1<<20)
	var size int64
	said := time.Time{}
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return "", werr
			}
			h.Write(buf[:n])
			size += int64(n)
			if progress != nil && time.Since(said) > 500*time.Millisecond {
				said = time.Now()
				progress(size, total)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			f.Close()
			return "", fmt.Errorf("%s: cut after %d bytes ( %v )", raw, size, err)
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if sha != "" && digest != strings.ToLower(sha) {
		return "", fmt.Errorf("%s: its sha256 is %s, not %s as asked -- removed", raw, digest, sha)
	}
	if err := os.MkdirAll(filepath.Join(d, digest), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(part, filepath.Join(d, digest, name)); err != nil {
		return "", err
	}
	return digest, nil
}

// lockDownload: one fetch of a URL at a time in a directory -- a directory made by `mkdir`, atomic on NFS and Lustre.
// One left by a run that died is taken over after an hour.
func lockDownload(d, raw string) (func(), error) {
	dir := filepath.Join(d, workDir, "locks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	release, _, err := dirlock.Take(filepath.Join(dir, urlKey(raw)), dirlock.Me("a download", raw), dirlock.How{})
	return release, err
}

// AnswerWant: what a run wants, fetched into its directory by this process, and the answer written where it waits.
// -> whether it was answered ( a file, or a refusal ): not when there is no way from here either
func AnswerWant(w Want) (wantAnswer, bool) {
	sha := ""
	if found := haveDownload(w.Dir, w.URL, w.SHA256, w.Name); found != "" {
		sha = filepath.Base(filepath.Dir(found))
	} else {
		var err error
		if sha, err = FetchURL(w.URL, w.Dir, w.Name, w.SHA256, nil, nil); err != nil {
			var off offlineError
			if errors.As(err, &off) {
				return wantAnswer{Error: err.Error()}, false
			}
			a := wantAnswer{Error: err.Error()}
			sayAnswer(w, a)
			return a, true
		}
	}
	a := wantAnswer{SHA256: sha}
	sayAnswer(w, a)
	return a, true
}

func sayAnswer(w Want, a wantAnswer) {
	_ = os.MkdirAll(filepath.Dir(w.Answer), 0o755)
	_ = kit.WriteRecord(w.Answer, a)
}

// WantsIn: the requests left in a project's downloads, not answered yet
func WantsIn(root string) []Want {
	var out []Want
	files, _ := filepath.Glob(filepath.Join(downloadsOf(root), workDir, "wanted", "*.json"))
	for _, f := range files {
		var w Want
		if data, err := os.ReadFile(f); err == nil && kit.JsonUnmarshal(data, &w) == nil && w.ID != "" {
			if _, answered := os.Stat(w.Answer); answered != nil {
				out = append(out, w)
			}
		}
	}
	return out
}

// HaveOld: a file the project downloaded before ADR 0045, in its `errand-cache/downloads` -- read, never filled
func HaveOld(root, raw, sha, name string) string {
	return haveDownload(downloadsOf(root), raw, sha, name)
}

// Offline: an error that says there is no way from here to a URL, as opposed to a way that led to a refusal
func Offline(err error) bool {
	var off offlineError
	return errors.As(err, &off)
}

// Answered: the answer to a request, when it is there -> its hash, or why it failed
func Answered(w Want) (string, error, bool) {
	var a wantAnswer
	data, err := os.ReadFile(w.Answer)
	if err != nil || kit.JsonUnmarshal(data, &a) != nil {
		return "", nil, false
	}
	if a.Error != "" {
		return "", errors.New(a.Error), true
	}
	if _, err := os.Stat(filepath.Join(w.Dir, a.SHA256, w.Name)); err != nil {
		return "", fmt.Errorf("%s: answered, but %s is not there", w.URL, filepath.Join(w.Dir, a.SHA256, w.Name)), true
	}
	return a.SHA256, nil, true
}

// LockURL: one fetch of a URL at a time into a directory
func LockURL(d, raw string) (func(), error) { return lockDownload(d, raw) }

// AnswerOf: the answer written at a path, when it is there -> its hash, or why there is none
func AnswerOf(path string) (sha, why string, ok bool) {
	var a wantAnswer
	data, err := os.ReadFile(path)
	if path == "" || err != nil || kit.JsonUnmarshal(data, &a) != nil {
		return "", "", false
	}
	return a.SHA256, a.Error, true
}

// AnswerBody: what a request is answered with -- its hash, or why not
func AnswerBody(sha, why string) any { return wantAnswer{SHA256: sha, Error: why} }
