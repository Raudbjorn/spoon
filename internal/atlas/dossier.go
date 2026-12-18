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
	var have []ChangeUnit
	missing := true
	for _, u := range units {
		backend := unitBackend(u)
		if backend == to {
			missing = false
		}
		for _, src := range from {
			if backend == src {
				have = append(have, u)
			}
		}
	}
	return Dossier{From: from, To: to, Have: have, Missing: missing}
}

func unitBackend(u ChangeUnit) string {
	for _, op := range u.FileOps {
		p := strings.ToLower(op.HeadPath + op.BasePath)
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
	}
	return ""
}
