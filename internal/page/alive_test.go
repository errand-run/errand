package page

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strconv"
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

// The pages open in one browser hold one stream between them: with one each, the six connections a browser opens to a
// server were all taken at the sixth page, and an answer sent waited for good ( 2026-12-26 ). The one that holds it refused
// ( its view went ), another takes its turn.
func TestThePagesOfABrowserShareOneStream(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node to run the script")
	}
	if exec.Command(node, "-e", "process.exit( globalThis.navigator?.locks ? 0 : 1 )").Run() != nil {
		t.Skip("this node has no locks")
	}
	const browser = `
const streams = [], sleep = ms => new Promise(r => setTimeout(r, ms));
class EventSource {
  static OPEN = 1; static CLOSED = 2;
  constructor(url) { this.url = url; this.readyState = 1; streams.push(this); setTimeout(() => this.onopen?.(), 5); }
  addEventListener() {}
  close() { this.readyState = 2; }
}
const open = () => streams.filter(s => s.readyState === 1).map(s => s.url).join(" ");
const page = n => {
  const window = { EventSource, BroadcastChannel }; window.top = window;
  new Function("window", "document", "EventSource", script)(window, { currentScript: { src: "/v" + n + "/.errand/alive.js" } }, EventSource);
};
(async () => {
  for (let n = 1; n <= 8; n++) page(n);
  await sleep(200); console.log("eight pages:", open());
  streams[0].readyState = 2; streams[0].onerror();
  await sleep(200); console.log("the first refused:", open());
  process.exit();
})();`
	js := "const script = " + strconv.Quote(aliveJS) + ";" + browser
	out, err := exec.Command(node, "-e", js).CombinedOutput()
	if want := "eight pages: /v1/.errand/alive\nthe first refused: /v2/.errand/alive\n"; err != nil || string(out) != want {
		t.Errorf("%v\n%s\nand not\n%s", err, out, want)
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
