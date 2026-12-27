package queue

import "testing"

func TestARunMadeAgainNeverClaimsLess(t *testing.T) {
	pct := func(p float64) Share { return Share{Percent: p} }
	mb := func(m float64) Share { return Share{MB: m} }
	for _, c := range []struct {
		why         string
		held, asked Needs
		size        float64
		want        Share
	}{
		{"a smaller share", Needs{GPUs: 1, GPURam: pct(75)}, Needs{GPURam: pct(30)}, 24000, pct(75)},
		{"a smaller size", Needs{GPUs: 1, GPURam: mb(20000)}, Needs{GPURam: mb(8000)}, 24000, mb(20000)},
		{"a size under the share held", Needs{GPUs: 1, GPURam: pct(75)}, Needs{GPURam: mb(10000)}, 24000, pct(75)},
		{"a card held whole", Needs{GPUs: 1}, Needs{GPURam: mb(10000)}, 24000, Share{}},
		{"a share and a size on an unknown card", Needs{GPUs: 1, GPURam: pct(25)}, Needs{GPURam: mb(8000)}, 0, Share{}},
	} {
		if got := UpFront(c.held, c.asked, false, c.size).GPURam; got != c.want {
			t.Errorf("%s: claims %q, not %q", c.why, got, c.want)
		}
	}
}
