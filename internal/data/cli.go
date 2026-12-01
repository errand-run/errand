package data

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/errand-run/errand/internal/kit"
	"github.com/errand-run/errand/internal/project"
	"github.com/errand-run/errand/internal/reach"
)

// EnvServed: where a run's tool writes what it was given, for the run's record ( result.json's `data` )
const EnvServed = "ERRAND_DATA"

// EnvAgent: the directory of the agent that holds a run, so that what the run asks goes to that one
const EnvAgent = "ERRAND_AGENT_DIR"

// LocalPathMain: `errand local-path ADDRESS [--sha256 H] [--name NAME]` -- the path of that data on this machine,
// printed; asked of this machine's agent, which holds the copy and its transfer. `errand download` is the same.
func LocalPathMain(verb string, args []string) int {
	usage := "`errand " + verb + " ADDRESS [--sha256 HASH] [--name NAME]`: prints the path of that data here ( errand://MACHINE/abs/path, http(s)://…, file:///abs/path )"
	bad := func(format string, a ...any) int {
		fmt.Fprintf(os.Stderr, "errand "+verb+": "+format+"\n", a...)
		return 1
	}
	req := Request{Root: os.Getenv("ERRAND_ROOT"), Environ: os.Environ(), Wait: os.Getenv("ERRAND_PROTOCOL") != ""}
	for i := 0; i < len(args); i++ {
		value := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch a := args[i]; {
		case a == "--sha256":
			req.SHA256 = strings.ToLower(value())
		case a == "--name":
			req.Name = value()
		case a == "--root":
			req.Root = value()
		case a == "-h" || a == "--help":
			fmt.Println(usage)
			return 0
		case strings.HasPrefix(a, "-"):
			return bad("%s: not an option of it. %s", a, usage)
		default:
			req.Address = a
		}
	}
	if req.Address == "" {
		return bad("%s", usage)
	}
	if !strings.Contains(req.Address, "://") && strings.HasPrefix(req.Address, "/") {
		req.Address = "file://" + req.Address
	}
	if req.Root == "" {
		cwd, _ := os.Getwd()
		req.Root, _ = project.FindRoot(cwd)
	}
	if s, ok := givenAtLaunch(req); ok { // what the launch made ready ( --data ): the run reads that one
		fmt.Println(s.Path)
		return 0
	}
	var l *reach.Link
	var err error
	if dir := os.Getenv(EnvAgent); dir != "" {
		l, err = reach.LinkToAgent(dir)
	}
	if l == nil {
		l, err = reach.LinkTo(&reach.Term{Environ: os.Environ(), Emit: func(byte, []byte) {}}, nil)
	}
	if err != nil {
		return bad("%v", err)
	}
	defer l.Close()
	c := l.Open(map[string]any{"op": "data", "request": req})
	defer c.Close()
	steps := os.Getenv("ERRAND_STEPS")
	step := func(text string, done float64) {
		if steps == "" {
			return
		}
		line := map[string]any{"t": kit.Seconds(time.Now()), "text": text}
		if done >= 0 {
			line["done"] = done
		}
		_ = kit.AppendLine(steps, line)
	}
	for {
		kind, payload, err := c.Recv()
		if err != nil {
			return bad("%s: %v", req.Address, err)
		}
		switch kind {
		case kit.NOTE:
			var n struct {
				Say      string    `json:"say"`
				Transfer *Transfer `json:"transfer"`
			}
			if json.Unmarshal(payload, &n) != nil {
				continue
			}
			if n.Say != "" {
				fmt.Fprintln(os.Stderr, strings.TrimLeft(n.Say, " "))
				step(strings.TrimLeft(n.Say, " "), -1)
			}
			if t := n.Transfer; t != nil {
				done := -1.0
				if t.Size > 0 {
					done = float64(t.Done) / float64(t.Size)
				}
				step("copy "+t.Said(), done)
			}
		case kit.REPLY:
			var got struct {
				Error  string `json:"error"`
				Served Served `json:"served"`
			}
			if err := json.Unmarshal(payload, &got); err != nil {
				return bad("an answer that cannot be read: %v", err)
			}
			if got.Error != "" {
				return bad("%s", got.Error)
			}
			if got.Served.Said != "" {
				fmt.Fprintln(os.Stderr, "errand: "+got.Served.Said)
			}
			if path := os.Getenv(EnvServed); path != "" {
				_ = kit.AppendLine(path, got.Served)
			}
			fmt.Println(got.Served.Path)
			return 0
		}
	}
}

// givenAtLaunch: what the run was given of that address before it started ( `--data` ), when its path is still there --
// one version of the data for the whole run, and no second look at its source
func givenAtLaunch(req Request) (Served, bool) {
	path := os.Getenv(EnvServed)
	if path == "" {
		return Served{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Served{}, false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		var s Served
		if json.Unmarshal([]byte(line), &s) != nil || s.Address != req.Address || s.Path == "" {
			continue
		}
		if req.SHA256 != "" && s.SHA256 != req.SHA256 {
			continue
		}
		if _, err := os.Stat(s.Path); err == nil {
			return s, true
		}
	}
	return Served{}, false
}
