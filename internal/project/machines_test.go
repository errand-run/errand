package project

import (
	"encoding/json"
	"strings"
	"testing"
)

const cluster = `{ "v": 1, "rev": 10, "root": "/p", "envs": {
    "cpu": { "asks": { "pip": [ "numpy" ] }, "needs": {} }, "gpu": { "asks": { "pip": [ "torch" ] }, "needs": { "gpus": 1 } }, "big": { "asks": {}, "needs": { "gpus": 4 } } },
  "machines": { "cinaps": [ { "type": "Ssh", "host": "cinaps" } ], "n15": [ { "type": "Ssh", "host": "cinaps" }, { "type": "Slurm", "nodelist": "node15" } ],
                "n22": [ { "type": "Ssh", "host": "cinaps" }, { "type": "Slurm", "nodelist": "node22" } ] },
  "offers": { "cinaps": { "machine": "cinaps", "nodes": [ "n15", "n22" ] }, "n15": { "machine": "cinaps", "cuda": false, "cpus": 56 },
              "n22": { "machine": "cinaps", "cuda": "13", "gpus": 2 } } }`

// ADR 0057: a cluster is one machine: a run goes on the first of its nodes that has what it takes
func TestARunGoesOnTheFirstNodeThatSuitsIt(t *testing.T) {
	on := func(asked Share, machines ...string) (*Document, map[string]Composed) {
		var d Document
		if err := json.Unmarshal([]byte(cluster), &d); err != nil {
			t.Fatal(err)
		}
		got, err := d.On(machines, asked)
		if err != nil {
			t.Fatal(err)
		}
		by := map[string]Composed{}
		for _, c := range got {
			by[c.Machine+" "+c.Env] = c
		}
		return &d, by
	}
	d, got := on(Share{}, "cinaps", "n22")
	for pair, name := range map[string]string{"cinaps cpu": "n15-cpu", "cinaps gpu": "n22-gpu", "cinaps local": "n15", "n22 cpu": "n22-cpu"} {
		if c := got[pair]; c.Name != name || c.Why != nil {
			t.Errorf("%s: %+v", pair, c)
		}
	}
	if c := got["cinaps big"]; c.Why == nil || !strings.Contains(c.Why.Error(), "no node of cinaps has what the run takes, 4 gpus: declared are n15 ( 0 gpus, 56 cpus ), n22 ( 2 gpus )") {
		t.Errorf("%+v", c)
	}
	e := d.Envs["n22-gpu"]
	if e.Place != "n22" || e.Asks == nil || len(e.Stack) != 2 || e.Stack[1].String("nodelist") != "node22" {
		t.Errorf("%+v", e)
	}
	if node, _ := d.Envs["n15-cpu"].Stack[1]["node"].(map[string]any); node["cpus"] != 56.0 {
		t.Errorf("what the node has goes with its scheduler: %v", d.Envs["n15-cpu"].Stack)
	}
	// what the command asks is over what the environment says
	if _, got = on(Share{GPUs: 2}, "cinaps"); got["cinaps cpu"].Name != "n22-cpu" {
		t.Errorf("%+v", got["cinaps cpu"])
	}
	if _, got = on(Share{CPUs: 60}, "cinaps"); got["cinaps cpu"].Name != "n22-cpu" {
		t.Errorf("a node too small: %+v", got["cinaps cpu"])
	}
}
