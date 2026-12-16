package atlas

import "testing"

func TestReadRowGroupRetainedCount(t *testing.T) {
	touches := []Touch{
		{ForkID: "001", HeadSHA: "a", Symbol: "readRowGroup", Exports: []string{"a"}},
		{ForkID: "003", HeadSHA: "b", Symbol: "readRowGroup", Exports: []string{"b"}},
		{ForkID: "004", HeadSHA: "c", Symbol: "readRowGroup", Exports: []string{"c"}},
		{ForkID: "006", HeadSHA: "d", Symbol: "readRowGroup", Exports: []string{"d"}},
		{ForkID: "002", HeadSHA: "a", Symbol: "readRowGroup", Exports: []string{"a"}, Related: true},
	}
	got := Hotspots(touches, 3)
	if len(got) != 1 || got[0].Symbol != "readRowGroup" || len(got[0].Forks) != 4 {
		t.Fatalf("%+v", got)
	}
}

func TestDivergentBackendsAreAHotspot(t *testing.T) {
	var touches []Touch
	for i, exp := range []string{"disk", "s3", "memory", "redis"} {
		touches = append(touches, Touch{ForkID: string(rune('a' + i)), HeadSHA: exp, Symbol: "NewStore", Exports: []string{exp}})
	}
	if len(Hotspots(touches, HotspotK)) != 1 {
		t.Fatal("expected a hotspot")
	}
}

func TestSameSOCKS5IsNotAHotspot(t *testing.T) {
	var touches []Touch
	for i := range 4 {
		touches = append(touches, Touch{ForkID: string(rune('a' + i)), HeadSHA: string(rune('a' + i)), Symbol: "Dial", Exports: []string{"WithSOCKS5Proxy"}})
	}
	if len(Hotspots(touches, HotspotK)) != 0 {
		t.Fatal("convergent feature flagged as a hotspot")
	}
}

func TestOneForkTwoHeadsIsNotK(t *testing.T) {
	got := Hotspots([]Touch{
		{ForkID: "only", HeadSHA: "a", Symbol: "NewStore", Exports: []string{"disk"}},
		{ForkID: "only", HeadSHA: "b", Symbol: "NewStore", Exports: []string{"s3"}},
		{ForkID: "only", HeadSHA: "c", Symbol: "NewStore", Exports: []string{"redis"}},
	}, HotspotK)
	if len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestBelowKEmitsNothing(t *testing.T) {
	touches := []Touch{
		{ForkID: "a", Symbol: "NewStore", Exports: []string{"disk"}},
		{ForkID: "b", Symbol: "NewStore", Exports: []string{"s3"}},
	}
	if len(Hotspots(touches, HotspotK)) != 0 {
		t.Fatal("K-1 emitted a hotspot")
	}
}
