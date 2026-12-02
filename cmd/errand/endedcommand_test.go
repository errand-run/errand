//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A command that is ended ( `timeout`, SIGTERM; a terminal closed, SIGHUP ) lets go of the run it follows, which goes
// on as after a lost connection: only Ctrl-C stops a run
func TestARunOutlivesTheCommandThatIsEnded(t *testing.T) {
	p := newPlace(t)
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		marker := filepath.Join(p.root, "finished-"+sig.String())
		cmd := p.command("run", "sh", "-c", "echo started; sleep 3; touch '"+marker+"'")
		var out lockedBuffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 200 && !strings.Contains(out.String(), "started"); i++ {
			time.Sleep(50 * time.Millisecond)
		}
		_ = cmd.Process.Signal(sig)
		ended := make(chan error, 1)
		go func() { ended <- cmd.Wait() }()
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			t.Fatalf("%v: the command did not end\n%s", sig, out.String())
		}
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(marker); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Errorf("%v: the run was stopped with the command\n%s", sig, out.String())
		}
	}
}

// What a command is given to read is left to whoever reads after, unless it hands it to something ( a run )
func TestACommandLeavesItsInputUnread(t *testing.T) {
	p := newPlace(t)
	p.errand("", "run", "true")
	list := p.write("list", "one\ntwo\nthree\n")
	cmd := p.command()
	cmd.Path, cmd.Args = "/bin/sh", []string{"sh", "-c", `while read f; do "$0" status > /dev/null; echo "seen $f"; done < "$1"`, cmd.Path, list}
	got, err := cmd.CombinedOutput()
	if err != nil || strings.Count(string(got), "seen ") != 3 {
		t.Fatalf("%v\n%s", err, got)
	}
}
