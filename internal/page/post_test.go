package page

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// post: a view's page posting body to target, from its own origin unless origin says another
func post(t *testing.T, dir, target, origin string, body []byte) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:20503/tok/vid/.errand/post/"+target, bytes.NewReader(body))
	if origin == "" {
		origin = "http://127.0.0.1:20503"
	}
	r.Header.Set("Origin", origin)
	rw := httptest.NewRecorder()
	path, _, _ := strings.Cut(target, "?")
	(&webServer{}).viewPost(rw, r, dir, strings.Split(path, "/"))
	var got map[string]any
	_ = json.Unmarshal(rw.Body.Bytes(), &got)
	return rw.Code, got
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAPageWritesOnlyWhereAFileBesideAllowsIt(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	dir := t.TempDir()
	write(t, filepath.Join(dir, "answers.md"), "")
	if code, got := post(t, dir, "answers.md", "", []byte("hi")); code != http.StatusForbidden {
		t.Fatalf("no authorization: %d %v", code, got)
	}
	write(t, filepath.Join(dir, "answers.md.errand-post"), "append\nmax 8   # bytes\n")
	if code, got := post(t, dir, "answers.md", "", []byte("one\n")); code != 200 || got["path"] != "answers.md" {
		t.Fatalf("allowed: %d %v", code, got)
	}
	post(t, dir, "answers.md", "", []byte("two\n"))
	if b, _ := os.ReadFile(filepath.Join(dir, "answers.md")); string(b) != "one\ntwo\n" {
		t.Errorf("appended: %q", b)
	}
	for _, c := range []struct {
		why, target, origin string
		body                string
		code                int
	}{
		{"too big", "answers.md", "", "123456789", http.StatusRequestEntityTooLarge},
		{"another origin", "answers.md", "http://evil.example", "x", http.StatusForbidden},
		{"another port", "answers.md", "http://127.0.0.1:20501", "x", http.StatusForbidden},
		{"the authorization itself", "answers.md.errand-post", "", "x", http.StatusForbidden},
		{"hidden", ".posted", "", "x", http.StatusForbidden},
		{"above", "../x", "", "x", http.StatusForbidden},
		{"no target", "other.md", "", "x", http.StatusForbidden},
	} {
		if code, got := post(t, dir, c.target, c.origin, []byte(c.body)); code != c.code {
			t.Errorf("%s: %d %v", c.why, code, got)
		}
	}
	// the journal: one line a post accepted, where the text added begins
	lines, _ := readJournal(filepath.Join(dir, ".posted"), 0)
	if len(lines) != 2 || lines[1].At == nil || *lines[1].At != 4 || lines[1].Bytes != 4 {
		t.Errorf("journal: %+v", lines)
	}
	// an authorization file with a word errand does not know refuses everything
	write(t, filepath.Join(dir, "answers.md.errand-post"), "append\nforever\n")
	if code, got := post(t, dir, "answers.md", "", []byte("x")); code != http.StatusForbidden || !strings.Contains(got["error"].(string), ":2:") {
		t.Errorf("unknown word: %d %v", code, got)
	}
}

func TestOnceSpendsTheRight(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	dir := t.TempDir()
	write(t, filepath.Join(dir, "choice.txt"), "old")
	write(t, filepath.Join(dir, "choice.txt.errand-post"), "replace\nonce\n")
	if code, got := post(t, dir, "choice.txt", "", []byte("new")); code != 200 {
		t.Fatalf("%d %v", code, got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "choice.txt")); string(b) != "new" {
		t.Errorf("replaced: %q", b)
	}
	if code, _ := post(t, dir, "choice.txt", "", []byte("again")); code != http.StatusForbidden {
		t.Errorf("once: the second post went through ( %d )", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "choice.txt.errand-post.used")); err != nil {
		t.Errorf("spent: %v", err)
	}
}

func TestADirectoryReceivesNewFiles(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "images"), 0o755)
	write(t, filepath.Join(dir, "images.errand-post"), "new\ncount 2\ntypes png pdf\n")
	png := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 16))
	code, got := post(t, dir, "images?name=..%2FMy%20shot%20(1).png", "", png)
	if code != 200 || !strings.HasPrefix(got["path"].(string), "images/") || !strings.HasSuffix(got["path"].(string), "-My-shot-1.png") {
		t.Fatalf("received: %d %v", code, got)
	}
	if code, _ := post(t, dir, "images?name=a.png", "", []byte("not a png at all")); code != http.StatusUnsupportedMediaType {
		t.Errorf("content not a png: %d", code)
	}
	if code, _ := post(t, dir, "images?name=a.exe", "", []byte("x")); code != http.StatusUnsupportedMediaType {
		t.Errorf("type not listed: %d", code)
	}
	post(t, dir, "images?name=b.png", "", png)
	if code, _ := post(t, dir, "images?name=c.png", "", png); code != http.StatusForbidden {
		t.Errorf("count: a third file went in ( %d )", code)
	}
	// a word for a file target, on a directory
	write(t, filepath.Join(dir, "images.errand-post"), "append\n")
	if code, _ := post(t, dir, "images?name=d.png", "", png); code != http.StatusForbidden {
		t.Errorf("append on a directory: %d", code)
	}
}

func TestACopyOfAViewTakesNoPost(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("ERRAND_CACHE_DIR", cache)
	dir := filepath.Join(cache, "main", "views", "abc")
	os.MkdirAll(dir, 0o755)
	write(t, filepath.Join(dir, "a.md"), "")
	write(t, filepath.Join(dir, "a.md.errand-post"), "append\n")
	if code, got := post(t, dir, "a.md", "", []byte("x")); code != http.StatusForbidden {
		t.Errorf("a copy: %d %v", code, got)
	}
}
