package app

import (
	"fmt"
	"slices"
	"strings"
)

// The modules one binary can run. The -modules flag picks them; the
// default runs all three in one process.
const (
	ModuleBot  = "bot"  // the Discord gateway, its commands and the job workers
	ModuleWeb  = "web"  // the site and its API
	ModuleGame = "game" // the arena fight hub
)

var knownModules = []string{ModuleBot, ModuleWeb, ModuleGame}

// Modules is the set of modules the process runs.
type Modules map[string]bool

// ParseModules parses the comma-separated module list of the -modules
// flag. Every name must be one of bot, web or game, and the list cannot be
// empty: a process running nothing is a mistake, not a feature.
func ParseModules(s string) (Modules, error) {
	modules := Modules{}
	for _, name := range strings.Split(s, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("modules: %q has an empty module name", s)
		}
		if !slices.Contains(knownModules, name) {
			return nil, fmt.Errorf("modules: unknown module %q (known: %s)", name, strings.Join(knownModules, ", "))
		}
		modules[name] = true
	}
	return modules, nil
}

// Has reports whether the named module runs in this process.
func (m Modules) Has(name string) bool {
	return m[name]
}
