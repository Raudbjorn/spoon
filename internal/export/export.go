// Package export defines the JSON export schema types for spoon.
// These types are shared between the TUI (internal/tui) and the CLI (cmd/spn).
package export

// ExportData is the top-level JSON export structure.
type ExportData struct {
	Parent     ExportParent `json:"parent"`
	ExportedAt string       `json:"exported_at"`

	// Degraded is true when one or more forks could not be enriched (compare)
	// because the rate-limit reserve was reached — so their divergence is
	// absent, not zero. EnrichedCount/TotalCount quantify it. Consumers should
	// treat a degraded export as partial and re-run after the rate window
	// resets (cached compares resume) for complete data.
	Degraded      bool `json:"degraded"`
	EnrichedCount int  `json:"enriched_count"`
	TotalCount    int  `json:"total_count"`

	Forks []ExportFork `json:"forks"`
}

// ExportParent describes the parent repository.
type ExportParent struct {
	FullName      string `json:"full_name"`
	URL           string `json:"url"`
	Stars         int    `json:"stars"`
	DefaultBranch string `json:"default_branch"`
}

// ExportFork is the per-fork export data.
type ExportFork struct {
	FullName   string `json:"full_name"`
	URL        string `json:"url"`
	CompareURL string `json:"compare_url"`
	Owner      string `json:"owner"`
	Stars      int    `json:"stars"`
	Forks      int    `json:"forks"`
	OpenIssues int    `json:"open_issues"`
	Language   string `json:"language,omitempty"`
	PushedAt   string `json:"pushed_at"`
	CreatedAt  string `json:"created_at"`

	// Enriched is true when this fork's compare (divergence) actually ran. When
	// false, Divergence is absent (omitted) rather than reported as zero — the
	// fork was skipped at the rate-limit reserve, not found inert.
	Enriched bool `json:"enriched"`

	Heat        ExportHeat        `json:"heat"`
	Components  []ExportComponent `json:"components,omitempty"`
	Divergence  *ExportDiv        `json:"divergence,omitempty"`
	LoneWolf    *ExportLoneWolf   `json:"lone_wolf,omitempty"`
	WhyDistinct []string          `json:"why_distinct"`

	// Cluster + novelty fields (T9). Cluster fields use omitempty +
	// clusterId-presence gating: a fork without a clusterId has NO cluster
	// fields in JSON; a clustered fork with zero novelty has noveltyScore: 0.
	// NoveltyScore omits omitempty so all forks always carry the field (0
	// when clustering didn't run or the fork wasn't a candidate), letting
	// consumers distinguish "not computed" from "computed and non-zero".
	ClusterID          string  `json:"cluster_id,omitempty"`
	ClusterLabel       string  `json:"cluster_label,omitempty"`
	NoveltyScore       float64 `json:"novelty_score"`
	ClusterMemberCount int     `json:"cluster_member_count,omitempty"`
	ChangeImpact       float64 `json:"change_impact,omitempty"`
}

// ExportLoneWolf is the lone wolf signal export (v2 shape).
type ExportLoneWolf struct {
	Detected          bool    `json:"detected"`
	Strength          float64 `json:"strength"`
	Archetype         string  `json:"archetype"`
	Label             string  `json:"label"`
	EffectiveContribs int     `json:"effectiveContribs"`
	MeaningfulCommits int     `json:"meaningfulCommits"`
	MNA               int     `json:"mna"`
	CommitSpanDays    float64 `json:"commitSpanDays"`
	FileSpread        float64 `json:"fileSpread"`
	RevertCount       int     `json:"revertCount"`
	IsSquash          bool    `json:"isSquash"`
	MsgQualityScore   float64 `json:"msgQualityScore"`
}

// ExportHeat is the heat score section.
type ExportHeat struct {
	Score      float64   `json:"score"`
	Tier       int       `json:"tier"`
	Confidence float64   `json:"confidence"`
	Trust      float64   `json:"trust,omitempty"`
	TierScores []float64 `json:"tier_scores,omitempty"`
	Penalties  []string  `json:"penalties,omitempty"`
}

// ExportComponent is one entry in the per-fork component breakdown.
type ExportComponent struct {
	Name   string  `json:"name"`
	Points float64 `json:"points"`
	Max    float64 `json:"max"`
	Raw    float64 `json:"raw"`
}

// ExportDiv is the divergence data from compare.
type ExportDiv struct {
	Ahead        int `json:"ahead"`
	Behind       int `json:"behind"`
	FilesChanged int `json:"files_changed"`
	Additions    int `json:"additions"`
	Deletions    int `json:"deletions"`
}
