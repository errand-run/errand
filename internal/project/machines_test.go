package project

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const cluster = `{ "v": 1, "rev": 11, "root": "/p", "envs": {
    "cpu": { "asks": { "tools": [ { "tool": "Python" } ] } }, "gpu": { "asks": { "tools": [ { "tool": "Cuda", "needs": "cuda" } ] } }, "big": { "asks": {} } },
  "machines": { "cinaps": [ { "type": "Ssh", "host": "cinaps" } ], "n15": [ { "type": "Ssh", "host": "cinaps" }, { "type": "Slurm", "nodelist": "node15" } ],
                "n22": [ { "type": "Ssh", "host": "cinaps" }, { "type": "Slurm", "nodelist": "node22" } ] },
  "offers": { "cinaps": { "machine": "cinaps", "nodes": [ "n15", "n22" ] }, "n15": { "machine": "cinaps" },
              "n22": { "machine": "cinaps", "has": { "gpu": { "count": 2, "arch": "sm86" } } } } }`

// ADR 0057: a cluster is one machine: a run goes on the first of its nodes that suits it
func TestARunGoesOnTheFirstNodeThatSuitsIt(t *testing.T) {
	var d Document
	if err := json.Unmarshal([]byte(cluster), &d); err != nil {
		t.Fatal(err)
	}
	asked := map[string]int{}
	suits := func(node string, e Env) error {
		asked[node+" "+e.Bare]++
		switch {
		case e.Asks != nil && e.Asks.Tools == nil:
			return errors.New("too big")
		case e.Asks != nil && e.Asks.Tools[0].Needs != "" && d.Offers[node].Has.GPU == nil:
			return errors.New("no card")
		}
		return nil
	}
	got, err := d.On([]string{"cinaps", "n22"}, nil, suits)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Composed{}
	for _, c := range got {
		by[c.Machine+" "+c.Env] = c
	}
	for pair, name := range map[string]string{"cinaps cpu": "n15-cpu", "cinaps gpu": "n22-gpu", "cinaps local": "n15", "n22 cpu": "n22-cpu"} {
		if c := by[pair]; c.Name != name || c.Why != nil {
			t.Errorf("%s: %+v", pair, c)
		}
	}
	if c := by["cinaps big"]; c.Why == nil || !strings.Contains(c.Why.Error(), "no node of cinaps suits it:\n  n15: too big\n  n22: too big") {
		t.Errorf("%+v", c)
	}
	e := d.Envs["n22-gpu"]
	if e.Place != "n22" || e.Asks == nil || len(e.Stack) != 2 || e.Stack[1].String("nodelist") != "node22" {
		t.Errorf("%+v", e)
	}
	// only what the command names is put somewhere, and asked about
	if got, _ := d.On([]string{"cinaps"}, []string{"cpu"}, suits); len(got) != 1 || got[0].Name != "n15-cpu" {
		t.Errorf("%+v", got)
	}
}
