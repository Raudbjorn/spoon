package atlas

import "testing"

func TestSynthesizeGroupsAnchors(t *testing.T) {
	units := []ChangeUnit{
		{UnitID: "a", SourceFork: "o/a", HeadSHA: "h1", UpstreamAnchors: []Anchor{{Path: "a.go", Symbol: "Quantize", Kind: "header"}}},
		{UnitID: "b", SourceFork: "o/b", HeadSHA: "h2", UpstreamAnchors: []Anchor{{Path: "a.go", Symbol: "Quantize", Kind: "header"}}},
	}
	got := Synthesize(units)
	if len(got.Candidates) == 0 {
		t.Fatal("expected a candidate")
	}
}
