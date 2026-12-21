package layer

import "strings"

// LockedTool: the version a tool came to, and where its site has it, system by system ( `macos-arm64` ): said by whoever launches,
// so that every machine takes the same ( ADR 0057 )
type LockedTool struct {
	Version  string                   `json:"version"`
	Archives map[string]LockedArchive `json:"archives,omitempty"`
	Over     map[string]OverModule    `json:"over,omitempty"` // of a Python: by the module of a cluster taken, what completes it
}

type LockedArchive struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// KeepTools: of the tools, only those still `asked`
func (l *Lock) KeepTools(asked map[string]bool) {
	for key := range l.Tools {
		if !asked[key] {
			delete(l.Tools, key)
		}
	}
}

// hasArchive: whether one of the tools is the archive of that id
func (l *Lock) hasArchive(id string) bool {
	for _, t := range l.Tools {
		for _, a := range t.Archives {
			if id != "" && strings.HasPrefix(a.SHA256, id) {
				return true
			}
		}
	}
	return false
}
