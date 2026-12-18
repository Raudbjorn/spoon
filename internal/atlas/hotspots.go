package atlas

// HotspotK is the independent-fork threshold. The pilot's max retained count
// was 4, and K=3 would have flagged only readRowGroup in that sample.
const HotspotK = 3

// Touch is one fork's edit of one symbol.
type Touch struct {
	ForkID  string
	HeadSHA string
	Symbol  string
	Exports []string
	Related bool
}

// Hotspot is a symbol touched by enough independent forks with low lexical overlap.
type Hotspot struct {
	Symbol string   `json:"symbol"`
	Forks  []string `json:"forks"`
}

// Hotspots groups by symbol. Related forks and a shared head count once.
// Low overlap means the export sets are not the same. K-1 touches emit nothing.
func Hotspots(touches []Touch, k int) []Hotspot {
	if k <= 0 {
		k = HotspotK
	}
	type acc struct {
		forks   []string
		seen    map[string]bool
		heads   map[string]bool
		exports map[string]bool
	}
	by := map[string]*acc{}
	var order []string
	for _, t := range touches {
		if t.Related {
			continue
		}
		a := by[t.Symbol]
		if a == nil {
			a = &acc{seen: map[string]bool{}, heads: map[string]bool{}, exports: map[string]bool{}}
			by[t.Symbol] = a
			order = append(order, t.Symbol)
		}
		head := t.HeadSHA
		if head == "" {
			head = t.ForkID
		}
		if a.heads[head] || a.seen[t.ForkID] {
			continue
		}
		a.heads[head] = true
		a.seen[t.ForkID] = true
		a.forks = append(a.forks, t.ForkID)
		for _, e := range t.Exports {
			a.exports[e] = true
		}
	}
	var out []Hotspot
	for _, sym := range order {
		a := by[sym]
		if len(a.forks) < k {
			continue
		}
		if len(a.exports) < 2 {
			continue
		}
		out = append(out, Hotspot{Symbol: sym, Forks: a.forks})
	}
	return out
}
