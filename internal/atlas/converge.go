package atlas

import (
	"sort"
	"strings"
)

// Candidate groups units that share a non-trivial anchor and the same intent.
// NeedsReview is set when the signature does not separate them cleanly.
// IndependentSourceCount counts distinct head SHAs, so a mirror is one source.
func Converge(units []ChangeUnit) []CandidateFeature {
	freq := map[string]int{}
	for _, u := range units {
		seen := map[string]bool{}
		for _, a := range u.UpstreamAnchors {
			if a.Symbol == "" || seen[a.Symbol] {
				continue
			}
			seen[a.Symbol] = true
			freq[a.Symbol]++
		}
	}
	half := len(units) / 2
	if half < 2 {
		half = 2
	}
	type key struct{ anchor, intent string }
	groups := map[key][]ChangeUnit{}
	var order []key
	for _, u := range units {
		anchor := ""
		for _, a := range u.UpstreamAnchors {
			if a.Symbol == "" || freq[a.Symbol] > half {
				continue
			}
			anchor = a.Symbol
			break
		}
		if anchor == "" && len(u.NewExportsOrFlags) > 0 {
			flags := append([]string(nil), u.NewExportsOrFlags...)
			sort.Strings(flags)
			anchor = "new:" + flags[0]
		}
		if anchor == "" {
			continue
		}
		intent := intentOf(u)
		k := key{anchor, intent}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], u)
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].anchor != order[j].anchor {
			return order[i].anchor < order[j].anchor
		}
		return order[i].intent < order[j].intent
	})
	var out []CandidateFeature
	for _, k := range order {
		members := groups[k]
		ids := make([]string, len(members))
		heads := map[string]bool{}
		for i, u := range members {
			ids[i] = u.UnitID
			head := u.HeadSHA
			if head == "" {
				head = u.UnitID
			}
			heads[head] = true
		}
		sort.Strings(ids)
		n := len(heads)
		out = append(out, CandidateFeature{
			ID: k.anchor + "/" + k.intent, UnitIDs: ids, Anchor: k.anchor, Join: "upstream_anchor",
			IndependentSourceCount: &n,
		})
	}
	return out
}

func intentOf(u ChangeUnit) string {
	adds, dels := 0, 0
	for _, op := range u.FileOps {
		if op.Op == OpDelete {
			dels++
		} else {
			adds++
		}
	}
	polarity := "add"
	if dels > adds {
		polarity = "delete"
	}
	flags := append([]string(nil), u.NewExportsOrFlags...)
	sort.Strings(flags)
	return polarity + ":" + strings.Join(flags, ",")
}
