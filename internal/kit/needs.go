package kit

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/errand-run/errand/internal/queue"
)

// NeedsFrom: NEEDS among `args` -> the needs, whether the machine is asked whole, what is left of the arguments
func NeedsFrom(args []string) (queue.Needs, bool, []string, error) {
	var n queue.Needs
	exclusive := false
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, glued := strings.Cut(a, "=")
		take := func() (string, error) {
			if glued {
				return value, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s: a value is missing", a)
			}
			i++
			return args[i], nil
		}
		var err error
		var v string
		switch name {
		case "-x", "--exclusive":
			exclusive = true
		case "--gpus":
			if v, err = take(); err == nil {
				n.GPUs, err = CardsHere(v)
			}
		case "--cpus":
			if v, err = take(); err == nil {
				n.CPUs, err = strconv.ParseFloat(v, 64)
			}
		case "--ram":
			if v, err = take(); err == nil {
				n.RAM, err = queue.ParseSize(v)
			}
		case "--gpu-ram":
			if v, err = take(); err == nil {
				n.GPURam, err = queue.ParseShare(v)
			}
		default:
			rest = append(rest, a)
		}
		if err != nil {
			return n, false, nil, fmt.Errorf("%s: %v", name, err)
		}
	}
	return n, exclusive, rest, nil
}

// CardsHere: how many cards `1`, or `0-2`, comes to on this machine
func CardsHere(asked string) (int, error) {
	least, most, err := GPURange(asked)
	if err != nil || least == most {
		return most, err
	}
	return CardsOf(least, most, queue.Machine().GPUs)
}

// CardsOf: as many as a machine has, between two numbers
func CardsOf(least, most, has int) (int, error) {
	if has < least {
		return 0, fmt.Errorf("%d cards at least, and there is %d", least, has)
	}
	return min(most, has), nil
}

var aRange = regexp.MustCompile(`^\s*(\d+)\s*-\s*(\d+)\s*$`)

// GPURange: `1` ( that many ), or `"0-1"` ( as many as the machine has, between them )
func GPURange(v any) (int, int, error) {
	bad := fmt.Errorf(`gpus: a number, or "0-1" ( as many as the machine has, up to 1; got %v )`, v)
	switch x := v.(type) {
	case float64:
		if x < 0 || x != float64(int(x)) {
			return 0, 0, bad
		}
		return int(x), int(x), nil
	case string:
		if m := aRange.FindStringSubmatch(x); m != nil {
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			if a <= b {
				return a, b, nil
			}
		}
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil && n >= 0 {
			return n, n, nil
		}
	case int:
		return x, x, nil
	}
	return 0, 0, bad
}
