package means

import (
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// The instructions of a processor a condition may be about ( `lib/errand/condition.py` has the same list ), each with those that
// come with it on every processor there is
var instructions = []struct {
	name string
	with []string
}{
	{"sse4_2", nil}, {"avx", []string{"sse4_2"}}, {"avx2", []string{"avx", "fma", "f16c", "bmi2"}}, {"fma", nil}, {"f16c", nil}, {"bmi2", nil},
	{"avx512f", []string{"avx2"}}, {"avx512bw", []string{"avx512f"}}, {"avx512dq", []string{"avx512f"}}, {"avx512vl", []string{"avx512bw", "avx512dq"}},
	{"avx512_vnni", []string{"avx512f"}}, {"avx512_bf16", []string{"avx512f"}}, {"avx512_fp16", []string{"avx512vl"}},
	{"amx_tile", []string{"avx512vl"}}, {"amx_int8", []string{"amx_tile"}}, {"amx_bf16", []string{"amx_tile"}},
	{"neon", nil}, {"dotprod", []string{"neon"}}, {"fp16", []string{"neon"}}, {"i8mm", []string{"dotprod"}}, {"bf16", []string{"dotprod"}},
	{"sve", []string{"neon"}}, {"sve2", []string{"sve"}}, {"sme", nil}, {"sme2", []string{"sme"}},
}

// asTheySay: what a system calls otherwise
var asTheySay = map[string]string{"asimd": "neon", "asimddp": "dotprod", "asimdhp": "fp16", "avx1.0": "avx", "sse4.2": "sse4_2"}

func withOf(name string) []string {
	for _, i := range instructions {
		if i.name == name {
			return i.with
		}
	}
	return nil
}

func isInstruction(name string) bool {
	return slices.ContainsFunc(instructions, func(i struct {
		name string
		with []string
	}) bool {
		return i.name == name
	})
}

// allOf: those instructions and all that come with them
func allOf(said []string) map[string]bool {
	out := map[string]bool{}
	var add func(name string)
	add = func(name string) {
		if !out[name] {
			out[name] = true
			for _, w := range withOf(name) {
				add(w)
			}
		}
	}
	for _, s := range said {
		add(s)
	}
	return out
}

// leastOf: the fewest that say the same, in the order of the list
func leastOf(said []string) []string {
	brought := map[string]bool{}
	for _, s := range said {
		for w := range allOf(withOf(s)) {
			brought[w] = true
		}
	}
	var out []string
	for _, i := range instructions {
		if slices.Contains(said, i.name) && !brought[i.name] {
			out = append(out, i.name)
		}
	}
	return out
}

// cpuFlags: the instructions of this machine's processor, the fewest that say them all
func cpuFlags() []string {
	var words []string
	switch runtime.GOOS {
	case "linux":
		data, _ := os.ReadFile("/proc/cpuinfo")
		words = flagsIn(string(data))
	case "darwin":
		out, _ := exec.Command("sysctl", "hw.optional", "machdep.cpu.features", "machdep.cpu.leaf7_features").Output()
		words = sysctlFlags(string(out))
	}
	var known []string
	for _, w := range words {
		if said, ok := asTheySay[w]; ok {
			w = said
		}
		if isInstruction(w) && !slices.Contains(known, w) {
			known = append(known, w)
		}
	}
	return leastOf(known)
}

// flagsIn: what `/proc/cpuinfo` says of the first processor: `flags` on x86, `Features` on ARM
func flagsIn(cpuinfo string) []string {
	for _, line := range strings.Split(cpuinfo, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			if k = strings.TrimSpace(k); k == "flags" || k == "Features" {
				return strings.Fields(v)
			}
		}
	}
	return nil
}

var featureSaid = regexp.MustCompile(`(?m)^hw\.optional\.(?:arm\.FEAT_|arm\.)?(\w+): 1$`)

// sysctlFlags: what macOS says: `hw.optional.arm.FEAT_BF16: 1`, and on an Intel one `machdep.cpu.features: FPU … AVX1.0`
func sysctlFlags(said string) []string {
	var out []string
	for _, m := range featureSaid.FindAllStringSubmatch(said, -1) {
		out = append(out, strings.ToLower(m[1]))
	}
	for _, line := range strings.Split(said, "\n") {
		if v, ok := strings.CutPrefix(line, "machdep.cpu."); ok {
			_, v, _ = strings.Cut(v, ":")
			out = append(out, strings.Fields(strings.ToLower(v))...)
		}
	}
	return out
}
