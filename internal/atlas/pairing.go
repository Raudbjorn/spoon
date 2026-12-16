package atlas

// PairInput is one implementation and one candidate test slice.
// Apply is precomputed so tests do not need private clones.
type PairInput struct {
	ImplID      string
	TestID      string
	ImplExports []string
	TestTokens  []string
	TestKind    string
	ApplyOK     *bool
	HasTrees    bool
}

// PairResult never concatenates patches.
type PairResult struct {
	ImplID  string   `json:"impl_id"`
	TestID  string   `json:"test_id"`
	Outcome string   `json:"outcome"`
	Missing []string `json:"missing_tokens,omitempty"`
}

// Pair matches an untested implementation to a test slice.
// A workflow is never the test side. A clean apply with missing contract
// tokens is applies_incompatible, not paired.
func Pair(in PairInput) PairResult {
	out := PairResult{ImplID: in.ImplID, TestID: in.TestID}
	if in.TestKind == "ci" || in.TestKind == "workflow" {
		out.Outcome = "not_a_test"
		return out
	}
	if !in.HasTrees || in.ApplyOK == nil {
		out.Outcome = "unavailable"
		return out
	}
	if !*in.ApplyOK {
		out.Outcome = "apply_failed"
		return out
	}
	have := map[string]bool{}
	for _, e := range in.ImplExports {
		have[e] = true
	}
	for _, tok := range in.TestTokens {
		if !have[tok] {
			out.Missing = append(out.Missing, tok)
		}
	}
	if len(out.Missing) > 0 {
		out.Outcome = "applies_incompatible"
		return out
	}
	out.Outcome = "paired"
	return out
}
