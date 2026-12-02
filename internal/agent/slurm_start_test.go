package agent

import (
	"testing"
	"time"
)

// When slurm expects a job that waits to start, said: the time alone today, the day with it after
func TestWhenSlurmExpectsItToStart(t *testing.T) {
	now := time.Date(2026, 12, 1, 13, 0, 0, 0, time.Local)
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{time.Time{}, ""},
		{time.Date(2026, 12, 1, 14, 5, 0, 0, time.Local), "slurm expects it to start at 14:05"},
		{time.Date(2026, 12, 4, 3, 37, 10, 0, time.Local), "slurm expects it to start Fri 4 Dec 03:37"},
	} {
		if got := startSaid(c.at, now); got != c.want {
			t.Errorf("startSaid(%v) = %q, want %q", c.at, got, c.want)
		}
	}
}
