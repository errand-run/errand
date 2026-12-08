package page

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/errand-run/errand/internal/reach"
	"github.com/errand-run/errand/internal/runinfo"
	"github.com/errand-run/errand/internal/svc"
	"github.com/errand-run/errand/internal/units"
)

func (w *webServer) serveStatic(rw http.ResponseWriter, r *http.Request) {
	defer w.inUse()()
	if code := r.URL.Query().Get("o"); code != "" && loopback(r) { // opened by `errand open`: errand's page is this browser's too
		q := r.URL.Query()
		q.Del("o")
		where := r.URL.Path
		if rest := q.Encode(); rest != "" {
			where += "?" + rest
		}
		if spend(code) {
			w.setCookie(rw) // ( a cookie is the host's, whatever its port: errand's page has it )
		}
		http.Redirect(rw, r, where, http.StatusSeeOther)
		return
	}
	staticServe(rw, r, func(rw http.ResponseWriter, r *http.Request, dir, vid string, rest []string) {
		switch {
		case len(rest) == 1 && rest[0] == "alive": // ( held while the page is open: alive.go )
			w.alive(rw, r)
		case len(rest) == 1 && rest[0] == "alive.js": // ( what holds it, for a page that includes it )
			aliveScriptServed(rw)
		case len(rest) >= 2 && rest[0] == "post":
			w.viewPost(rw, r, dir, rest[1:])
		case len(rest) >= 2 && rest[0] == "run" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			w.runLink(rw, r, rest[1:])
		default:
			w.pageServices(rw, r, dir, vid, rest)
		}
	})
}

// inUse: the server is, from here to the call of what is returned
func (w *webServer) inUse() func() {
	count := func(by int) {
		w.mu.Lock()
		w.serving += by
		w.last = time.Now()
		w.mu.Unlock()
	}
	count(1)
	return func() { count(-1) }
}

// idle: for how long nobody has used it ( w.mu held )
func (w *webServer) idle() time.Duration {
	if w.serving > 0 {
		return 0
	}
	return time.Since(w.last)
}

// webKeep: the page's address, and the stores', kept by the system -- or given back
func webKeep(on bool) int {
	if !on {
		a, b := units.UnkeepPort(units.WebLabel()), units.UnkeepPort(units.StoresLabel())
		if a || b {
			fmt.Println("  given back")
		} else {
			fmt.Println("  the system kept nothing for the page")
		}
		return 0
	}
	if s, ok := runinfo.WebNow(); ok { // it holds the ports: it goes, and comes back behind them
		_ = stopPid(s.Pid)
	}
	self := reach.TypedPath(os.Getenv)
	for _, k := range []struct {
		label string
		port  int
		verb  string
	}{{units.WebLabel(), runinfo.PortOfUser(), "kept-page"}, {units.StoresLabel(), runinfo.PortOfUser() + 2, "kept-stores"}} {
		if err := units.KeepPort(k.label, []string{self, "web", "serve-" + k.verb}, "", k.port); err != nil {
			fmt.Fprintln(os.Stderr, "errand web keep:", err)
			return 1
		}
	}
	fmt.Printf("  http://127.0.0.1:%d/  kept by the system: the page starts at the first connection\n", runinfo.PortOfUser())
	return 0
}

func keptRelay(stores bool) int {
	l, err := units.InheritedListener()
	if err != nil {
		fmt.Fprintln(os.Stderr, "errand web: started by hand? the system hands this its socket ( errand web keep )")
		return 2
	}
	units.RelayKept(l, 5*time.Minute, func() (net.Conn, error) {
		// a server there, of whatever build, is used as it is: a relay outlives an install, and replacing a newer
		// server with its own build fought every command of the new errand, each replacing the other's ( 2026-12-07 )
		s, ok := runinfo.WebNow()
		if !ok {
			if s, err = ensureWeb(); err != nil {
				return nil, err
			}
		}
		port := s.Port
		if stores {
			port = s.Static
		}
		return net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 30*time.Second)
	})
	return 0
}

// openDir: a directory opened as it is ( its index.html ), with the services it asks for
func openDir(dir, app string) int {
	abs, err := filepath.Abs(dir)
	if err == nil {
		if st, serr := os.Stat(filepath.Join(abs, "index.html")); serr != nil || st.IsDir() {
			err = errors.New(dir + ": no index.html in it")
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "errand open:", err)
		return 1
	}
	if _, err := ensureWeb(); err != nil {
		fmt.Fprintln(os.Stderr, "errand open:", err)
		return 1
	}
	vid := viewID(abs, "")
	svc.RegisterView(vid, abs)
	link := staticURL(vid, "index.html")
	openWith(app, link+"?o="+once())
	fmt.Println(link)
	sayKeep()
	return 0
}

// sayKeep: on a machine of one's own whose system does not keep the page's address, how to have it kept -- a page left
// open, an answer written for an hour, a bookmark find it served ( Hugo, 2026-12-07: encouraged, rather than a script
// added to every page )
func sayKeep() {
	if !keepWorthSaying(os.Getenv, units.KeptPort(units.WebLabel()) > 0) {
		return
	}
	fmt.Fprintln(os.Stderr, "  ( served until it has been unused a while; `errand web keep` has this machine keep its address for good )")
}

func keepWorthSaying(env func(string) string, kept bool) bool {
	if kept || env("SSH_CONNECTION") != "" || env("ERRAND_NO_BROWSER") != "" {
		return false // ( kept; a machine reached from another, maybe shared: never kept there )
	}
	return runtime.GOOS == "darwin" || env("DISPLAY") != "" || env("WAYLAND_DISPLAY") != ""
}
