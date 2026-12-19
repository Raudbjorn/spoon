package atlas

import (
	"strings"
)

// Dossier is the source material for a missing backend. It does not generate code.
type Dossier struct {
	From    []string     `json:"from"`
	To      string       `json:"to"`
	Have    []ChangeUnit `json:"have"`
	Missing bool         `json:"missing"`
}

// PortingDossier keeps units whose paths name a source backend and reports
// whether the target backend has any unit at all.
func PortingDossier(units []ChangeUnit, from []string, to string) Dossier {
	normFrom := make([]string, 0, len(from))
	seenFrom := map[string]bool{}
	for _, src := range from {
		src = strings.ToLower(strings.TrimSpace(src))
		if src == "" || seenFrom[src] {
			continue
		}
		seenFrom[src] = true
		normFrom = append(normFrom, src)
	}
	normTo := strings.ToLower(strings.TrimSpace(to))
	var have []ChangeUnit
	missing := true
	for _, u := range units {
		backends := unitBackends(u)
		if normTo != "" && backends[normTo] {
			missing = false
		}
		for _, src := range normFrom {
			if backends[src] {
				have = append(have, u)
				break
			}
		}
	}
	return Dossier{From: normFrom, To: normTo, Have: have, Missing: missing}
}

func unitBackends(u ChangeUnit) map[string]bool {
	out := map[string]bool{}
	for _, op := range u.FileOps {
		if b := pathBackend(op.HeadPath); b != "" {
			out[b] = true
		}
		if b := pathBackend(op.BasePath); b != "" {
			out[b] = true
		}
	}
	return out
}

func pathBackend(raw string) string {
	p := strings.ToLower(raw)
	switch {
	case strings.Contains(p, "cuda"):
		return "cuda"
	case strings.Contains(p, "metal"):
		return "metal"
	case strings.Contains(p, "sycl"):
		return "sycl"
	case strings.Contains(p, "vulkan"):
		return "vulkan"
	case strings.Contains(p, "cpu"):
		return "cpu"
	}
	return ""
}
