package atlas

// Pair is one compatibility result. Status is "compatible" when the units
// touch no common path, otherwise "path_overlap".
type Compat struct {
	A      string
	B      string
	Status string
	Paths  []string
}

// Pairwise compares every unit pair. Overlap is a path collision, not a
// merge-tree result. Use ProbeMerge when both sides are commits.
func Pairwise(units []ChangeUnit) []Compat {
	var out []Compat
	for i := range units {
		for j := i + 1; j < len(units); j++ {
			shared := overlap(units[i], units[j])
			status := "compatible"
			if len(shared) > 0 {
				status = "path_overlap"
			}
			out = append(out, Compat{A: units[i].UnitID, B: units[j].UnitID, Status: status, Paths: shared})
		}
	}
	return out
}

func overlap(a, b ChangeUnit) []string {
	seen := map[string]bool{}
	for _, op := range a.FileOps {
		p := op.HeadPath
		if p == "" {
			p = op.BasePath
		}
		if p != "" {
			seen[p] = true
		}
	}
	var shared []string
	got := map[string]bool{}
	for _, op := range b.FileOps {
		p := op.HeadPath
		if p == "" {
			p = op.BasePath
		}
		if seen[p] && !got[p] {
			got[p] = true
			shared = append(shared, p)
		}
	}
	return shared
}
