package means

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// The modules of a cluster ( environment modules, Lmod ) are seen on the machine one logs in to, and written in its `tools`; its
// nodes, which share its disks, take them ( ADR 0057 ).

// ModulesHere: the modules this machine offers, as `module -t avail` says them; none where there is no `module`
func ModulesHere() []string {
	if !hasModules() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bash", "-lc", "module -t avail 2>&1").Output()
	if err != nil {
		return nil
	}
	return modulesIn(string(out))
}

// hasModules: whether a system of modules is installed
func hasModules() bool {
	if os.Getenv("MODULESHOME") != "" || os.Getenv("LMOD_CMD") != "" {
		return true
	}
	for _, p := range []string{"/etc/profile.d/modules.sh", "/etc/profile.d/lmod.sh", "/usr/share/lmod", "/usr/share/modules"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// those of the system of modules itself, which give nothing
var ofModules = map[string]bool{"dot": true, "module-git": true, "module-info": true, "modules": true, "null": true, "use.own": true}

// modulesIn: the names `module -t avail` writes, one a line under the directories they are in
func modulesIn(said string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(said, "\n") {
		name := strings.TrimSpace(line)
		for _, mark := range []string{"(default)", "(D)", "<L>"} {
			name = strings.TrimSpace(strings.TrimSuffix(name, mark))
		}
		if name == "" || strings.HasSuffix(name, ":") || strings.HasSuffix(name, "/") || strings.ContainsAny(name, " \t") || ofModules[name] || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}
