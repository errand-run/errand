package project

// BuildSaid: what a project builds, as a need of an environment ( `errand.Build`, ADR 0057 )
type BuildSaid struct {
	Name     string            `json:"name"`
	Variable string            `json:"variable"` // what the run is given its prefix by: GEOGRAM_DIR
	Sources  Source            `json:"sources"`
	Also     map[string]Source `json:"also"` // more sources, put inside the first at the path said
	Run      any               `json:"run"`  // a script of the project, or a command as a list of words; nil: the sources are the result
	Native   bool              `json:"native"`
	With     []Tool            `json:"with"` // what it needs besides the run's environment, added to it
}

// Source: where a build's sources are -- a commit of a repository, an archive, or a directory of the project
type Source struct {
	Git        string `json:"git"`
	Branch     string `json:"branch"`
	Tag        string `json:"tag"`
	Commit     string `json:"commit"`
	Submodules bool   `json:"submodules"`
	Archive    string `json:"archive"`
	SHA256     string `json:"sha256"`
	Path       string `json:"path"`
}
