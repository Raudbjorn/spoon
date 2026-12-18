package atlas

import (
	"fmt"
	"sort"
	"strings"
)

// Cluster is one unique head and the forks that share it.
type Cluster struct {
	HeadSHA       string
	TreeSHA       string
	Forks         []string
	Units         []ChangeUnit
	Gaps          []Gap
	Filtered      int
	FilteredPaths []string
	Branch        string
	MergeBase     string
	Ahead         int
	Behind        int
	Reason        string
	DiffSource    string
}

// Digest is the executive brief for --view=digest.
func Digest(clusters []Cluster) string {
	var b strings.Builder
	forks, units, gaps := 0, 0, 0
	for _, c := range clusters {
		forks += len(c.Forks)
		units += len(c.Units)
		gaps += len(c.Gaps)
	}
	fmt.Fprintf(&b, "# Atlas digest\n\n%d forks, %d unique heads, %d units, %d gaps.\n\n", forks, len(clusters), units, gaps)
	b.WriteString("## Heads\n\n")
	sort.SliceStable(clusters, func(i, j int) bool { return len(clusters[i].Units) > len(clusters[j].Units) })
	for _, c := range clusters {
		if len(c.Units) == 0 {
			continue
		}
		head := c.HeadSHA
		if len(head) > 12 {
			head = head[:12]
		}
		fmt.Fprintf(&b, "- `%s` ×%d via %s: %d units\n", head, len(c.Forks), c.Forks[0], len(c.Units))
		seen := map[string]int{}
		for _, u := range c.Units {
			for _, op := range u.FileOps {
				p := op.HeadPath
				if p == "" {
					p = op.BasePath
				}
				seen[p]++
			}
		}
		type pair struct {
			p string
			n int
		}
		var paths []pair
		for p, n := range seen {
			paths = append(paths, pair{p, n})
		}
		sort.Slice(paths, func(i, j int) bool { return paths[i].n > paths[j].n })
		limit := len(paths)
		if limit > 5 {
			limit = 5
		}
		for _, p := range paths[:limit] {
			fmt.Fprintf(&b, "  - %s (%d)\n", p.p, p.n)
		}
	}
	b.WriteString("\n## Backends\n\n")
	backends := map[string]int{}
	for _, c := range clusters {
		for _, u := range c.Units {
			for _, op := range u.FileOps {
				p := op.HeadPath + op.BasePath
				switch {
				case strings.Contains(p, "cuda"):
					backends["cuda"]++
				case strings.Contains(p, "metal"):
					backends["metal"]++
				case strings.Contains(p, "sycl"):
					backends["sycl"]++
				case strings.Contains(p, "vulkan"):
					backends["vulkan"]++
				case strings.Contains(p, "cpu"):
					backends["cpu"]++
				}
			}
		}
	}
	if len(backends) == 0 {
		b.WriteString("- none named in the compared units\n")
	}
	for name, n := range backends {
		fmt.Fprintf(&b, "- %s: %d\n", name, n)
	}
	b.WriteString("\n## Gaps\n\n")
	reasons := map[string]int{}
	for _, c := range clusters {
		for _, g := range c.Gaps {
			reasons[g.Reason]++
		}
	}
	for reason, n := range reasons {
		fmt.Fprintf(&b, "- %s: %d\n", reason, n)
	}
	return b.String()
}
