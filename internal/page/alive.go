// A view's page open in a tab may keep the server ( 2026-12-05 ): a page the skill opens for an answer may wait an hour
// for it, without a request -- the server, idle, went after `reach.KeepDflt`, and the answer had nowhere to go.
//
//	GET <view>/.errand/alive      a stream held while a page is open: a use of the server ( inUse ) as long as it is
//	GET <view>/.errand/alive.js   the script that holds it, for a page that asks for it:
//	                              <script src=".errand/alive.js"></script>
//
// Only a page that includes the script holds the stream: errand adds nothing to what it serves ( Hugo, 2026-12-07: a
// script added to every HTML page was intrusive -- a viewer whose bytes a store's index checks against its SHA-256 no
// longer matched ). What keeps a page's address for good is `errand web keep`. The stream cut and not opened again in a
// few seconds, the page says it is no longer served -- what it would send would not arrive -- and how to serve it again;
// served again, it says nothing any more. The pages open in one browser hold one stream between them: a browser opens six
// connections at most to a server, and with a stream each, nothing more got through at the sixth page, an answer sent
// included ( 2026-12-26 ). `errand posted`, which waits for what a page sends, serves it again itself.

package page

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/errand-run/errand/internal/runinfo"
)

const aliveEvery = 15 * time.Second // ( a stream silent for long is taken as one that broke )

// alive: the stream a view's open page holds
func (w *webServer) alive(rw http.ResponseWriter, r *http.Request) {
	fl, ok := rw.(http.Flusher)
	if !ok || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.Error(rw, "a stream", http.StatusBadRequest)
		return
	}
	rw.Header().Set("Content-Type", "text/event-stream")
	hello, _ := json.Marshal(map[string]any{"pid": w.said.Pid, "build": w.said.Build})
	if _, err := fmt.Fprintf(rw, "retry: 2000\nevent: alive\ndata: %s\n\n", hello); err != nil {
		return
	}
	fl.Flush()
	t := time.NewTicker(aliveEvery)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-t.C:
			if _, err := rw.Write([]byte("event: alive\ndata: {}\n\n")); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

// aliveJS: the script a page includes to hold its stream ( top-level only: a view in errand's page is kept by errand's page )
const aliveJS = `(() => {
  // errand ( alive.go ): the server stays while this page is open; gone, the page says so
  if (window.top !== window || !window.EventSource || !document.currentScript) return;
  const at = document.currentScript.src.replace(/\.js(\?.*)?$/, "");
  let heardAt = Date.now(), bar = null, check = null;
  const code = t => "<code style='background:rgba(255,255,255,.2);padding:1px 4px;border-radius:3px'>" + t + "</code>";
  const show = gone => {
    if (!gone) { if (bar) { bar.remove(); bar = null; } return; }
    if (bar) return;
    bar = document.createElement("div");
    bar.setAttribute("role", "alert");
    bar.style.cssText = "position:fixed;left:0;right:0;top:0;z-index:2147483647;padding:10px 16px;background:#b3261e;color:#fff;font:14px/1.4 system-ui,sans-serif;box-shadow:0 2px 8px rgba(0,0,0,.3)";
    bar.innerHTML = "<b>errand no longer serves this page</b>: what it sends will not arrive. " + code("errand web keep") +
      " has it served for good ( " + code("errand web url") + ": once ) -- this page then carries on by itself.";
    document.body.appendChild(bar);
  };

  // what the stream says, told to the other pages of this browser: one of them holds it for all
  const others = window.BroadcastChannel ? new BroadcastChannel("errand-alive") : null;
  const on = {
    heard() { heardAt = Date.now(); show(false); },
    cut() {
      const cutAt = Date.now();
      if (!check) check = setTimeout(() => { check = null; if (heardAt < cutAt) show(true); }, 4000);
    },
  };
  const tell = what => { on[what](); if (others) others.postMessage(what); };
  if (others) others.onmessage = e => { if (Object.hasOwn(on, e.data)) on[e.data](); };
  const silent = () => Date.now() - heardAt > 4 * 15000;   // ( a stream that broke, a machine that slept )

  // the stream, held until the server refuses it ( cut, the browser asks again by itself )
  const hold = () => new Promise(refused => {
    let es = null;
    const listen = () => {
      if (es) es.close();
      es = new EventSource(at);
      es.onopen = () => tell("heard");
      es.addEventListener("alive", () => tell("heard"));
      es.onerror = () => {
        tell("cut");
        if (es.readyState === EventSource.CLOSED) { clearInterval(again); refused(); }
      };
    };
    const again = setInterval(() => { if (silent()) listen(); }, 5000);
    listen();
  });
  // the pages wait for their turn to hold it: it comes when the one that does is closed. A browser without locks: a stream each
  const turn = () => (navigator.locks ? navigator.locks.request("errand-alive", hold) : hold()).then(() => setTimeout(turn, 3000));
  turn();
  setInterval(() => { if (silent()) show(true); }, 5000);
})();
`

// aliveScriptServed: the script, for a page that includes it
func aliveScriptServed(rw http.ResponseWriter) {
	rw.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-cache")
	_, _ = io.WriteString(rw, aliveJS)
}

// servedWhileWaiting: the server there as long as what a page sends is waited for -- started again if it went ( a page
// cannot start it ); one there, of whatever build, is left as it is
func servedWhileWaiting(every time.Duration) {
	for ; ; time.Sleep(every) {
		if _, ok := runinfo.WebNow(); !ok {
			_, _ = ensureWeb()
		}
	}
}
