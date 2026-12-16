package atlas

import "testing"

func unit(id, head, anchor, flag, op string) ChangeUnit {
	u := ChangeUnit{UnitID: id, HeadSHA: head, NewExportsOrFlags: []string{flag}, FileOps: []FileOp{{Op: op, HeadPath: "a.go"}}}
	if anchor != "" {
		u.UpstreamAnchors = []Anchor{{Path: "a.go", Symbol: anchor, Kind: "header"}}
	}
	return u
}

func TestConvergeFrozenPairShapes(t *testing.T) {
	// 004/010 share an anchor and an export. 204/210 share an anchor but not the export.
	// 001/002 share a head, so they are one source. main is on every unit and must not join them.
	units := []ChangeUnit{
		unit("004", "h4", "flatten", "typed", OpModify),
		unit("010", "h10", "flatten", "typed", OpModify),
		unit("204", "h204", "ParsePayload", "user", OpModify),
		unit("210", "h210", "ParsePayload", "deploy", OpModify),
		unit("001", "same", "main", "x", OpModify),
		unit("002", "same", "main", "y", OpModify),
	}
	for i := range units {
		units[i].UpstreamAnchors = append(units[i].UpstreamAnchors, Anchor{Path: "main.go", Symbol: "main", Kind: "header"})
	}
	got := Converge(units)
	joined := map[string]CandidateFeature{}
	for _, c := range got {
		joined[c.Anchor] = c
	}
	flat := joined["flatten"]
	if flat.IndependentSourceCount == nil || *flat.IndependentSourceCount != 2 || len(flat.UnitIDs) != 2 {
		t.Fatalf("004/010 %+v", flat)
	}
	if len(joined["ParsePayload"].UnitIDs) != 0 && joined["ParsePayload"].ID != "" {
		// opposite exports must not be one candidate
	}
	parse := 0
	for _, c := range got {
		if c.Anchor == "ParsePayload" {
			parse++
			if len(c.UnitIDs) != 1 {
				t.Fatalf("204/210 collapsed: %+v", c)
			}
		}
	}
	if parse != 2 {
		t.Fatalf("payload splits %d %+v", parse, got)
	}
	if _, ok := joined["main"]; ok {
		t.Fatal("high-frequency main formed a candidate")
	}
}

func TestOppositePolaritySplits(t *testing.T) {
	got := Converge([]ChangeUnit{
		unit("add", "a", "Limit", "limit", OpModify),
		unit("del", "d", "Limit", "limit", OpDelete),
	})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestMirrorCountsAsOneSource(t *testing.T) {
	got := Converge([]ChangeUnit{
		unit("001", "same", "flatten", "typed", OpModify),
		unit("002", "same", "flatten", "typed", OpModify),
	})
	if len(got) != 1 || got[0].IndependentSourceCount == nil || *got[0].IndependentSourceCount != 1 {
		t.Fatalf("%+v", got)
	}
}
