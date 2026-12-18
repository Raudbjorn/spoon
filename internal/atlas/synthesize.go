package atlas

// Synthesis is the cross-unit layer the atlas view used to omit.
type Synthesis struct {
	Candidates []CandidateFeature
	Composites []CompositeFeature
	Hotspots   []MissingExtensionPoint
}

// Synthesize groups units that already carry anchors. It does not fetch
// anything. Tree-sitter slicing is a later replacement for the header anchor.
func Synthesize(units []ChangeUnit) Synthesis {
	cands := Converge(units)
	var ids []string
	for _, c := range cands {
		ids = append(ids, c.ID)
	}
	var touches []Touch
	for _, u := range units {
		for _, a := range u.UpstreamAnchors {
			if a.Symbol == "" {
				continue
			}
			touches = append(touches, Touch{ForkID: u.SourceFork, HeadSHA: u.HeadSHA, Symbol: a.Symbol, Exports: u.NewExportsOrFlags})
		}
	}
	var hot []MissingExtensionPoint
	for _, h := range Hotspots(touches, HotspotK) {
		hot = append(hot, MissingExtensionPoint{Symbol: h.Symbol, Path: h.Symbol, UnitIDs: h.Forks})
	}
	return Synthesis{Candidates: cands, Composites: Compose(ids, "", "path", nil), Hotspots: hot}
}
