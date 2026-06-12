// Package pattern derives a pattern-language profile for a fork's divergence:
// which force-pair its work pulls on, where the change lands (seams, with
// upstream centrality), at what scale, and whether the misfit-correction loop
// settled. The vocabulary follows Christopher Alexander as adapted for
// software: a fork's commit record is read as an unselfconscious
// misfit-correction process — a region that goes quiet after change is a
// configuration whose forces resolved (LIVING); fixes that keep re-erupting in
// the same place mark forces still in conflict (DEAD).
//
// Honesty rules, in order of precedence:
//   - Evidence or silence: every misfit and every verdict cites the commits or
//     paths that decide it. Insufficient evidence is a first-class verdict.
//   - Absence is not zero: a signal that could not be computed is listed in
//     Unavailable with a reason; it never contributes a zero-valued claim.
package pattern

// Verdict values for Aliveness. Lowercase for stable JSON.
const (
	VerdictLiving       = "living"
	VerdictDead         = "dead"
	VerdictInsufficient = "insufficient-evidence"
)

// Scale values for Profile.Scale.
const (
	ScaleStructural = "structure-defining"
	ScaleSubsystem  = "subsystem"
	ScaleLocal      = "local"
)

// Force-pair classification methods.
const (
	MethodKeyword   = "keyword"
	MethodEmbedding = "embedding"
)

// Profile is the pattern-language reading of one fork's divergence.
type Profile struct {
	// ForcePairs are the recurring tensions the fork's work appears to pull
	// on, best match first. Empty when no pair cleared the floor.
	ForcePairs []ForcePairScore `json:"forcePairs,omitempty"`
	// ForcePairMethod records how ForcePairs was computed ("keyword" for the
	// deterministic lexicon, "embedding" for zero-shot anchors). Empty when
	// classification did not run.
	ForcePairMethod string `json:"forcePairMethod,omitempty"`

	// Seams are where the change lands, largest share of the diff first.
	Seams []Seam `json:"seams,omitempty"`
	// SeamConcentration is the share of the total change landing on the top
	// seam (0..1). High values mean the work compresses onto one boundary —
	// pattern-like; low values mean it smears across the tree.
	SeamConcentration float64 `json:"seamConcentration"`
	// Scale places the change in the language's gradient of scales.
	Scale string `json:"scale,omitempty"`
	// ScaleBasis says what evidence Scale rests on ("centrality" or
	// "breadth-only" when upstream centrality was unavailable).
	ScaleBasis string `json:"scaleBasis,omitempty"`

	// Aliveness is the misfit-correction-loop verdict for the fork's own
	// change process.
	Aliveness Aliveness `json:"aliveness"`

	// Misfits are the falsifiable trouble signals found in the fork's record,
	// each with the evidence that decides it.
	Misfits []Misfit `json:"misfits,omitempty"`

	// Unavailable lists signals that could not be computed and why, so a
	// consumer can distinguish "no signal found" from "signal not observable"
	// (absence is not zero).
	Unavailable []string `json:"unavailable,omitempty"`
}

// ForcePairScore is one matched force-pair with its score (0..1).
type ForcePairScore struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

// Seam is one directory-level boundary the change lands on.
type Seam struct {
	Dir   string  `json:"dir"`
	Share float64 `json:"share"` // fraction of total adds+dels in this dir
	// Centrality is the upstream centrality-weighted impact of this seam's
	// touched files (0..1). Only meaningful when CentralityKnown.
	Centrality      float64 `json:"centrality"`
	CentralityKnown bool    `json:"centralityKnown"`
}

// Aliveness is the verdict on whether the fork's correction loop settled.
type Aliveness struct {
	// Verdict is "living" (corrections stopped and stayed stopped), "dead"
	// (fixes re-erupt, reverts, or the record ends mid-conflict), or
	// "insufficient-evidence".
	Verdict string `json:"verdict"`
	// Signals are the evidence lines that decided the verdict.
	Signals []string `json:"signals,omitempty"`
	// FixTailRatio is the fraction of the last commits that are fix-shaped.
	FixTailRatio float64 `json:"fixTailRatio"`
	// ReeruptionCount is the number of paths (or, without per-commit files,
	// normalized fix subjects) corrected more than once.
	ReeruptionCount int `json:"reeruptionCount"`
	// RevertCount is the number of revert commits in the ahead set.
	RevertCount int `json:"revertCount"`
	// QuietDays is the time from the last ahead-commit to now; -1 when commit
	// timestamps were unavailable.
	QuietDays int `json:"quietDays"`
}

// Misfit is one falsifiable trouble signal with its evidence.
type Misfit struct {
	// Kind is "re-eruption" (same path fixed repeatedly), "recurring-fix-subject"
	// (same fix message shape recurring; the path-level signal was unavailable),
	// or "revert".
	Kind     string `json:"kind"`
	Evidence string `json:"evidence"`
	Count    int    `json:"count"`
}
