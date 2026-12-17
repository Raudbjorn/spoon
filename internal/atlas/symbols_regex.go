package atlas

import (
	"regexp"
	"sort"
	"strings"
)

var cFunction = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\s*\([^;{}]*\)\s*\{`)
var cMacro = regexp.MustCompile(`^\s*#\s*define\s+([A-Za-z_][A-Za-z0-9_]*)`)

// AddedSymbols extracts conservative C-family function and macro names from
// added diff lines. It is deliberately a fallback when a grammar is absent.
func AddedSymbols(patch string) []string {
	seen := map[string]bool{}
	for _, line := range strings.Split(patch, "\n") {
		if !strings.HasPrefix(line, "+") || strings.HasPrefix(line, "+++") {
			continue
		}
		line = strings.TrimPrefix(line, "+")
		if m := cMacro.FindStringSubmatch(line); len(m) == 2 {
			seen[m[1]] = true
		}
		if m := cFunction.FindStringSubmatch(line); len(m) == 2 {
			seen[m[1]] = true
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
