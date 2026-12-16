package atlas

import "testing"

func TestAppliesIncompatibleIsNotAPair(t *testing.T) {
	ok := true
	got := Pair(PairInput{
		ImplID: "010", TestID: "004", ImplExports: []string{"concat"},
		TestTokens: []string{"typedArrayRequests", "nullSentinel"}, TestKind: "test",
		ApplyOK: &ok, HasTrees: true,
	})
	if got.Outcome != "applies_incompatible" || len(got.Missing) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestApplyFailed(t *testing.T) {
	ok := false
	got := Pair(PairInput{ImplID: "204", TestID: "210", TestKind: "test", ApplyOK: &ok, HasTrees: true})
	if got.Outcome != "apply_failed" {
		t.Fatal(got.Outcome)
	}
}

func TestPairedWhenTokensMatch(t *testing.T) {
	ok := true
	got := Pair(PairInput{
		ImplID: "impl", TestID: "test", ImplExports: []string{"Dial"},
		TestTokens: []string{"Dial"}, TestKind: "test", ApplyOK: &ok, HasTrees: true,
	})
	if got.Outcome != "paired" {
		t.Fatal(got.Outcome)
	}
}

func TestWorkflowIsNotATest(t *testing.T) {
	ok := true
	got := Pair(PairInput{ImplID: "411", TestID: "406", TestKind: "ci", ApplyOK: &ok, HasTrees: true})
	if got.Outcome != "not_a_test" {
		t.Fatal(got.Outcome)
	}
}

func TestNoTreesIsUnavailable(t *testing.T) {
	got := Pair(PairInput{ImplID: "a", TestID: "b", TestKind: "test"})
	if got.Outcome != "unavailable" {
		t.Fatal(got.Outcome)
	}
}
