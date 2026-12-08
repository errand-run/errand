//go:build !windows

package reach

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A machine slow to answer ( a jump host late, a network that drops ) is tried again, ssh waiting longer each time; one
// that refuses is said at once. ( Its ssh is a shell script: not on Windows. )
func TestASlowWayIsTriedAgain(t *testing.T) {
	dir := t.TempDir()
	seen := filepath.Join(dir, "seen")
	ssh := filepath.Join(dir, "ssh")
	script := "#!/bin/sh\nfor a; do case \"$a\" in ConnectTimeout=*) echo \"$a\" >> " + seen + ";; esac; done\n" +
		"echo \"$SAYS\" >&2\nexit 255\n"
	if err := os.WriteFile(ssh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		says  string
		tries []string
	}{
		{"Connection to UNKNOWN port 65535 timed out", []string{"ConnectTimeout=10", "ConnectTimeout=30", "ConnectTimeout=60"}},
		{"user@nowhere: Permission denied (publickey).", []string{"ConnectTimeout=10"}},
	} {
		_ = os.Remove(seen)
		said := []string{}
		h := HostSpec{Host: "slow-" + filepath.Base(dir), Environ: append(os.Environ(), "ERRAND_SSH="+ssh, "SAYS="+c.says),
			Say: func(s string) { said = append(said, s) }}
		_, err := h.Connect()
		got, _ := os.ReadFile(seen)
		if tries := strings.Fields(string(got)); strings.Join(tries, " ") != strings.Join(c.tries, " ") {
			t.Errorf("%s: tried %v", c.says, tries)
		}
		if err == nil || !strings.Contains(err.Error(), "cannot reach") || len(said) != len(c.tries)-1 {
			t.Errorf("%s: %v, said %v", c.says, err, said)
		}
	}
}

// A machine that does not answer holds back only what goes to it: another machine is reached meanwhile.
func TestAMachineAwayHoldsBackNoOther(t *testing.T) {
	dir := t.TempDir()
	ssh := filepath.Join(dir, "ssh")
	script := "#!/bin/sh\nfor a; do host=\"$a\"; case \"$a\" in away-*) sleep 3;; esac; done\n" +
		"echo \"$host: Permission denied (publickey).\" >&2\nexit 255\n"
	if err := os.WriteFile(ssh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	term := &Term{Environ: append(os.Environ(), "ERRAND_SSH="+ssh), Emit: func(byte, []byte) {}}
	away := &HostSpec{Host: "away-" + filepath.Base(dir)}
	other := &HostSpec{Host: "other-" + filepath.Base(dir)}
	go func() { _, _ = LinkTo(term, away) }()
	time.Sleep(300 * time.Millisecond) // ( it is connecting )
	began := time.Now()
	if _, err := LinkTo(term, other); err == nil || !strings.Contains(err.Error(), "other-") {
		t.Fatalf("the other machine: %v", err)
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("the other machine waited %v for the one away", took)
	}
}

// What runs where is said for the machines that answer: one that does not -- away, its agent stuck -- is said not to,
// and holds back nobody's view of the others.
func TestAMachineThatDoesNotAnswerIsSaidSo(t *testing.T) {
	was := gatherPatience
	gatherPatience = 300 * time.Millisecond
	defer func() { gatherPatience = was }()
	never := make(chan struct{})
	defer close(never)
	began := time.Now()
	said := gather([]Machine{{Name: "lmo"}, {Name: "node14"}}, true, func(m Machine) (OverviewDoc, error) {
		if m.Name == "node14" {
			<-never
		}
		return OverviewDoc{V: 1, Host: m.Name}, nil
	})
	if took := time.Since(began); took > 2*time.Second {
		t.Fatalf("waited %v", took)
	}
	if said[0].Err != nil || said[0].Doc.Host != "lmo" || said[1].Err == nil || !strings.Contains(said[1].Err.Error(), "no answer") {
		t.Errorf("%+v", said)
	}
}
