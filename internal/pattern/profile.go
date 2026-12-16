// Package pattern derives advisory change profiles from fork comparisons.
// Missing evidence is recorded separately from measured zeroes.
package pattern

const (
	VerdictLiving       = "living"
	VerdictDead         = "dead"
	VerdictInsufficient = "insufficient-evidence"

	ScaleStructural = "structure-defining"
	ScaleSubsystem  = "subsystem"
	ScaleLocal      = "local"

	MethodKeyword   = "keyword"
	MethodEmbedding = "embedding"
)

type Profile struct {
	ForcePairs        []ForcePairScore `json:"forcePairs,omitempty"`
	ForcePairMethod   string           `json:"forcePairMethod,omitempty"`
	Seams             []Seam           `json:"seams,omitempty"`
	SeamConcentration float64          `json:"seamConcentration,omitempty"`
	Scale             string           `json:"scale,omitempty"`
	ScaleBasis        string           `json:"scaleBasis,omitempty"`
	Aliveness         Aliveness        `json:"aliveness"`
	Misfits           []Misfit         `json:"misfits,omitempty"`
	Unavailable       []string         `json:"unavailable,omitempty"`
}

// Score is a keyword fraction or a cosine margin, depending on ForcePairMethod.
type ForcePairScore struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

type Seam struct {
	Dir             string  `json:"dir"`
	Share           float64 `json:"share"`
	Centrality      float64 `json:"centrality,omitempty"`
	CentralityKnown bool    `json:"centralityKnown"`
}

type Aliveness struct {
	Verdict string   `json:"verdict"`
	Signals []string `json:"signals,omitempty"`
	*CommitSignals
}

// CommitSignals is absent when the ahead history is incomplete.
type CommitSignals struct {
	FixTailRatio    float64 `json:"fixTailRatio"`
	ReeruptionCount int     `json:"reeruptionCount"`
	RevertCount     int     `json:"revertCount"`
	QuietDays       int     `json:"quietDays"`
}

type Misfit struct {
	Kind     string `json:"kind"`
	Evidence string `json:"evidence"`
	Count    int    `json:"count"`
}
