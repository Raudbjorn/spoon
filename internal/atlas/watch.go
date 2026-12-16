package atlas

import "sort"

// ChangedHeads returns forks whose tip differs from the previous checkpoint.
// A fork missing from prev is new. Order is stable.
func ChangedHeads(prev, next map[string]string) []string {
	var out []string
	for fork, sha := range next {
		if prev[fork] != sha {
			out = append(out, fork)
		}
	}
	sort.Strings(out)
	return out
}
