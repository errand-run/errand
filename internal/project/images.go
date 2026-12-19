package project

// Image: one an environment errand builds is put in, named ( `errand.add_image`, ADR 0057 ): the base it starts from, what is done to
// it first, as a script run as root, and the processor it is for when its name or its declaration says it
type Image struct {
	Base  string `json:"base"`
	Setup string `json:"setup,omitempty"`
	Arch  string `json:"arch,omitempty"`
}
