package atlas

import "testing"

func TestUntouchedBeatsCollidedEvenIfNewerHasTests(t *testing.T) {
	got := RankUnits([]RankedUnit{
		{ID: "new", Drift: new(0.0), HasTests: true, PatchLines: 10},
		{ID: "old", Drift: new(1.0), PatchLines: 10},
	})
	if got.Winner != "old" || got.Deciding != "drift_survival" || got.Undecided {
		t.Fatalf("%+v", got)
	}
}

func TestLowerCentralityWinsWhenDriftTies(t *testing.T) {
	got := RankUnits([]RankedUnit{
		{ID: "core", Drift: new(1.0), Centrality: new(0.9)},
		{ID: "leaf", Drift: new(1.0), Centrality: new(0.1)},
	})
	if got.Winner != "leaf" || got.Deciding != "mdg_invasiveness" {
		t.Fatalf("%+v", got)
	}
}

func TestMissingCentralityDoesNotBeatKnown(t *testing.T) {
	got := RankUnits([]RankedUnit{
		{ID: "known", Drift: new(1.0), Centrality: new(0.9)},
		{ID: "missing", Drift: new(1.0)},
	})
	if !got.Undecided || got.Winner != "" {
		t.Fatalf("%+v", got)
	}
}

func TestMixedNilDoesNotCycle(t *testing.T) {
	got := RankUnits([]RankedUnit{
		{ID: "a", Drift: new(0.5), Centrality: new(0.1)},
		{ID: "b", Drift: new(1.0), Centrality: new(0.9)},
		{ID: "c", Centrality: new(0.5)},
	})
	if len(got.Ranks) != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestShuffleIsStable(t *testing.T) {
	a := RankUnits([]RankedUnit{{ID: "b", Drift: new(1.0)}, {ID: "a", Drift: new(1.0)}})
	b := RankUnits([]RankedUnit{{ID: "a", Drift: new(1.0)}, {ID: "b", Drift: new(1.0)}})
	aj, _ := a.JSON()
	bj, _ := b.JSON()
	if string(aj) != string(bj) || a.Winner != "a" {
		t.Fatalf("%s\n%s", aj, bj)
	}
}
