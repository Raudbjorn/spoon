package atlas

import (
	"encoding/json"
	"sort"
)

// RankedUnit is one competitor. A nil score means that dimension was not computed.
type RankedUnit struct {
	ID         string
	Drift      *float64
	Centrality *float64
	HasTests   bool
	PatchLines int
	Truncated  bool
}

// Rank is one unit's visible sub-scores and the order key.
type Rank struct {
	ID           string   `json:"id"`
	Drift        *float64 `json:"drift_survival,omitempty"`
	Centrality   *float64 `json:"mdg_invasiveness,omitempty"`
	Completeness float64  `json:"completeness_hygiene"`
}

// Tournament is the ordered result. Undecided is set when the deciding
// dimension is unknown for either side. Order is still deterministic.
type Tournament struct {
	Ranks     []Rank `json:"ranks"`
	Winner    string `json:"winner,omitempty"`
	RunnerUp  string `json:"runner_up,omitempty"`
	Deciding  string `json:"deciding,omitempty"`
	Undecided bool   `json:"undecided,omitempty"`
}

// RankUnits orders by higher drift, then lower centrality, then higher
// completeness, then id. Unknown does not beat a known value and does not
// count as a loss. Heat is not an input.
func RankUnits(units []RankedUnit) Tournament {
	ranks := make([]Rank, len(units))
	for i, u := range units {
		ranks[i] = Rank{ID: u.ID, Drift: u.Drift, Centrality: u.Centrality, Completeness: completeness(u)}
	}
	ignoreDrift, ignoreCent := false, false
	for _, r := range ranks {
		if r.Drift == nil {
			ignoreDrift = true
		}
		if r.Centrality == nil {
			ignoreCent = true
		}
	}
	sort.SliceStable(ranks, func(i, j int) bool {
		return compareRank(ranks[i], ranks[j], ignoreDrift, ignoreCent) < 0
	})
	out := Tournament{Ranks: ranks}
	if len(ranks) == 0 {
		return out
	}
	out.Winner = ranks[0].ID
	if len(ranks) == 1 {
		out.Deciding = "only"
		return out
	}
	out.RunnerUp = ranks[1].ID
	out.Deciding, out.Undecided = deciding(ranks[0], ranks[1])
	if out.Undecided {
		out.Winner = ""
		out.RunnerUp = ""
	}
	return out
}

func completeness(u RankedUnit) float64 {
	s := 0.0
	if u.HasTests {
		s += 0.4
	}
	if u.PatchLines > 0 && u.PatchLines <= PreviewLineCap && !u.Truncated {
		s += 0.4
	}
	if u.PatchLines == 0 {
		s += 0
	}
	return s
}

func compareRank(a, b Rank, ignoreDrift, ignoreCent bool) int {
	if !ignoreDrift {
		if c := cmpPtr(a.Drift, b.Drift, true); c != 0 {
			return c
		}
	}
	if !ignoreCent {
		if c := cmpPtr(a.Centrality, b.Centrality, false); c != 0 {
			return c
		}
	}
	if a.Completeness != b.Completeness {
		if a.Completeness > b.Completeness {
			return -1
		}
		return 1
	}
	if a.ID < b.ID {
		return -1
	}
	if a.ID > b.ID {
		return 1
	}
	return 0
}

// higherWins: a larger value sorts first. A nil does not beat a value and does not lose to one.
func cmpPtr(a, b *float64, higherWins bool) int {
	if a == nil || b == nil || *a == *b {
		return 0
	}
	if higherWins == (*a > *b) {
		return -1
	}
	return 1
}

func deciding(a, b Rank) (string, bool) {
	if a.Drift != nil && b.Drift != nil && *a.Drift != *b.Drift {
		return "drift_survival", false
	}
	if (a.Drift == nil) != (b.Drift == nil) {
		return "drift_survival", true
	}
	if a.Centrality != nil && b.Centrality != nil && *a.Centrality != *b.Centrality {
		return "mdg_invasiveness", false
	}
	if (a.Centrality == nil) != (b.Centrality == nil) {
		return "mdg_invasiveness", true
	}
	if a.Completeness != b.Completeness {
		return "completeness_hygiene", false
	}
	return "unit_id", false
}

// JSON returns the stable encoding used by the shuffle test.
func (t Tournament) JSON() ([]byte, error) { return json.Marshal(t) }
