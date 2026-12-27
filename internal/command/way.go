package command

import (
	"fmt"
	"strings"
)

// setWay: `--via` or `--system`, which say in what form an environment is wanted ( ADR 0057 )
func (o *runOptions) setWay(option, value string) error {
	switch {
	case option == "--via" && value == "":
		return fmt.Errorf("--via: image, direct, or the name of an image of `errand.add_image`")
	case option == "--via":
		o.via = value
	case value != "windows":
		return fmt.Errorf("--system %s: windows, the one errand boots on a machine that has QEMU", value)
	default:
		o.system = value
	}
	return nil
}

// wayOption: `args[*i]` taken as `--via` or `--system`, with its value after `=` or next -> whether it was one of them
func (o *runOptions) wayOption(args []string, i *int) (bool, error) {
	name, value, joined := strings.Cut(args[*i], "=")
	if name != "--via" && name != "--system" {
		return false, nil
	}
	if !joined && *i+1 < len(args) {
		*i++
		value = args[*i]
	}
	return true, o.setWay(name, value)
}
