package reach

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A machine slow to answer ( a jump host late, a network that drops ) is tried again, ssh waiting longer each time; one
// that refuses is said at once.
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
