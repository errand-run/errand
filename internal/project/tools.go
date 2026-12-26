package project

import (
	_ "embed"
	"encoding/json"
)

// Tool: a module of an environment, as it is declared ( ADR 0057, `lib/errand/tools.py` ): what a language or a tool needs, whoever
// installs it. Where a field is `any`, it may hold an `errand.when( … )`, answered once the place is known ( `internal/means` ).
type Tool struct {
	Tool     string            `json:"tool"` // its class: Python, Cpp, Cuda, …
	Said     string            `json:"said"` // as it was written, for whoever reads it
	Optional bool              `json:"optional"`
	Needs    string            `json:"needs"` // what the place must have, in the words of a condition
	GPU      bool              `json:"gpu"`   // it makes use of a card
	Share    any               `json:"share"` // of such a card, what a run takes when it says nothing: 75%, 24G
	Python   any               `json:"python"`
	Pip      any               `json:"pip"`
	Develop  any               `json:"develop"`
	Packages any               `json:"packages"`
	Programs map[string]string `json:"programs"` // the variables that say where its programs are
	Norm     int               `json:"norm"`     // of a compiled language: the one its sources are written in
	Compiler string            `json:"compiler"` // the compiler asked for: "gcc >= 14"; "": the machine's that accepts the norm
	Vars     map[string]any    `json:"vars"`
	// of a language with tools of its own
	Version  any        `json:"version"`
	Project  string     `json:"project"`  // the directory its files are in, from the root
	Files    []string   `json:"files"`    // what says what the project needs of it
	Lock     string     `json:"lock"`     // what its own tool writes from them
	Versions [][]string `json:"versions"` // where they say which version it takes: a file, a pattern, `==` or `>=`
	Prepare  []string   `json:"prepare"`  // the command that installs what they say
	Finds    []string   `json:"finds"`    // the command that says the version of the one a machine has
	Modules  []string   `json:"modules"`  // the names of the modules of a cluster that give it: julia, cuda
	Archive  *Archive   `json:"archive"`
	// of what the project builds
	Build *BuildSaid `json:"build"`
}

// Archive: where the site of a tool has it, ready to be unpacked ( `errand.Archive` )
type Archive struct {
	Index  string            `json:"index"`
	URL    string            `json:"url"`
	System map[string]string `json:"system"`
	Arch   map[string]string `json:"arch"`
}

// Asks: what an environment is asked to be: its modules, and the variables of its runs
type Asks struct {
	Tools  []Tool         `json:"tools"`
	Vars   map[string]any `json:"vars"`
	Via    string         `json:"via"`    // "image", "direct": how it is put on a place, said; "": as errand finds
	System string         `json:"system"` // "windows": its runs are on the Windows errand boots; "": the place's own
}

// Has: what is said of a place that has it ( `hardware = [ errand.Gpu( … ), errand.Cpu( … ) ]` ); nil: not said
type Has struct {
	GPU *HasGPU `json:"gpu"`
	CPU *HasCPU `json:"cpu"`
}

type HasGPU struct {
	Count int    `json:"count"`
	Arch  string `json:"arch"` // sm86
	RAM   string `json:"ram"`  // of one card: 48G
	Cuda  string `json:"cuda"` // how far its driver goes: 13.2
}

type HasCPU struct {
	Count int      `json:"count"` // 0: not said
	Flags []string `json:"flags"`
}

// languages is what errand's Python writes of the modules whose project is told by its own files: a directory nobody declared
// anything about has an environment too, with no Python asked. A test holds the two together.
//
//go:embed tools.json
var languages []byte

// Languages: these modules, by the name of their class
func Languages() map[string]Tool {
	out := map[string]Tool{}
	if err := json.Unmarshal(languages, &out); err != nil {
		panic(err)
	}
	return out
}
