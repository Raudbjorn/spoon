package atlas

import "sort"

// WatchDelta is the fork set that changed between two tip maps.
type WatchDelta struct {
	Added []string `json:"added"`
	Moved []string `json:"moved"`
	Gone  []string `json:"gone"`
}

// DiffWatch compares fork to head SHA maps. It does not fetch or schedule.
func DiffWatch(prev, next map[string]string) WatchDelta {
	var d WatchDelta
	for fork, head := range next {
		old, ok := prev[fork]
		if !ok {
			d.Added = append(d.Added, fork)
			continue
		}
		if old != head {
			d.Moved = append(d.Moved, fork)
		}
	}
	for fork := range prev {
		if _, ok := next[fork]; !ok {
			d.Gone = append(d.Gone, fork)
		}
	}
	sort.Strings(d.Added)
	sort.Strings(d.Moved)
	sort.Strings(d.Gone)
	return d
}
