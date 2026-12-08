package page

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/errand-run/errand/internal/svc"
)

// A view's page is served as it is on disk; one that includes errand's script holds a stream while it is open, quiet for
// hours ( an answer being written ), which keeps the server; closed, it no longer does.
func TestAnOpenPageKeepsTheServer(t *testing.T) {
	t.Setenv("ERRAND_CACHE_DIR", t.TempDir())
	dir := t.TempDir()
	const html = `<html><body><p>a question</p><script src=".errand/alive.js"></script></body></html>`
	write(t, filepath.Join(dir, "index.html"), html)
	svc.RegisterView("v1", dir)
	w := &webServer{}
	srv := httptest.NewServer(http.HandlerFunc(w.serveStatic))
	defer srv.Close()
	base := srv.URL + "/" + staticToken() + "/v1"

	// nothing added to it ( Hugo, 2026-12-07 ); the script it asks for, there
	if got := get(t, base+"/"); got != html {
		t.Errorf("the page, served:\n%s", got)
	}
	if js := get(t, base+"/.errand/alive.js"); !strings.Contains(js, "new EventSource(at)") || !strings.Contains(js, "errand web keep") {
		t.Errorf("the script:\n%s", js)
	}

	// the stream open: in use, however long nobody asked anything
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/.errand/alive", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if first, _ := bufio.NewReader(resp.Body).ReadString('\n'); !strings.HasPrefix(first, "retry:") {
		t.Errorf("the stream begins with %q", first)
	}
	long := time.Now().Add(-time.Hour)
	w.mu.Lock()
	w.last = long
	idle := w.idle()
	w.mu.Unlock()
	if idle != 0 {
		t.Errorf("a page open: idle for %v", idle)
	}

	// the tab closed: the server is free to go when nothing else uses it
	cancel()
	resp.Body.Close()
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		w.mu.Lock()
		serving := w.serving
		w.mu.Unlock()
		if serving == 0 {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("the page closed: still %d in use", serving)
		}
	}
}

func get(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %d %s", url, resp.StatusCode, b)
	}
	return string(b)
}

// `errand web keep` is suggested where it is of use: a machine of one's own, its address not kept yet
func TestKeepIsSuggestedOnOnesOwnMachine(t *testing.T) {
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i+1 < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	desk := env("DISPLAY", ":0")
	if !keepWorthSaying(desk, false) {
		t.Error("not said on a desk")
	}
	if keepWorthSaying(desk, true) {
		t.Error("said, kept already")
	}
	if keepWorthSaying(env("DISPLAY", ":0", "SSH_CONNECTION", "1 2 3 4"), false) {
		t.Error("said over ssh")
	}
}
