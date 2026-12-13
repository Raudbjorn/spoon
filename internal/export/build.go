package export

import (
	"fmt"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/heat"
)

// BuildExportFork assembles an ExportFork from the raw per-fork data shared by
// both the TUI (tui.ScoredFork) and the spn CLI (forksops.Result). Both carry
// the same Fork/T2/Heat triple, so this is the single source of truth for the
// per-fork export JSON shape. Callers MUST route through it rather than
// hand-rolling field population, which is how the two export paths drift.
//
// compareURL is provider-specific (built via forge.CompareURL by the caller,
// which knows the provider + host); parent may be nil (why_distinct degrades
// gracefully).
func BuildExportFork(fork forge.T1Data, t2 *forge.T2Data, h heat.HeatResult, enriched bool, compareURL string, parent *forge.ParentData) ExportFork {
	efHeat := ExportHeat{
		Score:      h.Score,
		Tier:       h.Tier,
		Confidence: h.Confidence,
		Trust:      h.Trust,
		Penalties:  h.Penalties,
	}
	if h.TierScores != [3]float64{} {
		ts := h.TierScores
		efHeat.TierScores = ts[:]
	}

	ef := ExportFork{
		FullName:   fork.ID,
		URL:        fork.URL,
		CompareURL: compareURL,
		Owner:      fork.Owner,
		Stars:      fork.Stars,
		Forks:      fork.SubForkCount,
		OpenIssues: fork.OpenIssues,
		Language:   fork.Language,
		PushedAt:   fork.PushedAt.Format(time.RFC3339),
		CreatedAt:  fork.CreatedAt.Format(time.RFC3339),
		Enriched:   enriched,
		Heat:       efHeat,
	}

	ef.Divergence = T2ToExportDiv(t2)

	// Components (v2 point budget breakdown).
	if len(h.Components) > 0 {
		ef.Components = make([]ExportComponent, 0, len(h.Components))
		for _, c := range h.Components {
			ef.Components = append(ef.Components, ExportComponent{
				Name:   c.Name,
				Points: c.Points,
				Max:    c.Max,
				Raw:    c.Raw,
			})
		}
	}

	// Cluster + novelty fields (populated only if the cluster pipeline
	// produced results for this fork).
	ef.ClusterID = h.ClusterID
	ef.ClusterLabel = h.ClusterLabel
	ef.NoveltyScore = h.NoveltyScore
	ef.ClusterMemberCount = h.ClusterMemberCount
	ef.ChangeImpact = h.ChangeImpact

	// Lone wolf (v2)
	if h.LoneWolfV2 != nil && h.LoneWolfV2.Detected {
		lw := h.LoneWolfV2
		ef.LoneWolf = &ExportLoneWolf{
			Detected:          true,
			Strength:          lw.Strength,
			Archetype:         lw.Archetype.String(),
			Label:             lw.Label,
			EffectiveContribs: lw.EffectiveContribs,
			MeaningfulCommits: lw.MeaningfulCommits,
			MNA:               lw.MNA,
			CommitSpanDays:    lw.CommitSpanDays,
			FileSpread:        lw.FileSpread,
			RevertCount:       lw.RevertCount,
			IsSquash:          lw.IsSquash,
			MsgQualityScore:   lw.MsgQualityScore,
		}
	}

	ef.WhyDistinct = GenerateWhyDistinct(fork, t2, h, parent)
	return ef
}

// T2ToExportDiv converts forge T2Data to an ExportDiv, or nil if no T2 data.
func T2ToExportDiv(t2 *forge.T2Data) *ExportDiv {
	if t2 == nil {
		return nil
	}
	totalAdds, totalDels := 0, 0
	for _, d := range t2.Diffs {
		totalAdds += d.Additions
		totalDels += d.Deletions
	}
	return &ExportDiv{
		Ahead:        t2.AheadCount,
		Behind:       t2.BehindCount,
		FilesChanged: len(t2.Diffs),
		Additions:    totalAdds,
		Deletions:    totalDels,
	}
}

// GenerateWhyDistinct produces human-readable reasons why a fork is distinct.
// Shared by the TUI export and the spn CLI export so both surface the same
// rationale strings.
func GenerateWhyDistinct(fork forge.T1Data, t2 *forge.T2Data, h heat.HeatResult, parent *forge.ParentData) []string {
	var reasons []string

	// From compare data
	if t2 != nil {
		if t2.AheadCount > 0 {
			reasons = append(reasons, fmt.Sprintf("+%d commits ahead of upstream", t2.AheadCount))
		}
		if len(t2.Diffs) > 0 {
			reasons = append(reasons, fmt.Sprintf("%d files changed", len(t2.Diffs)))
		}
		totalAdds := 0
		for _, d := range t2.Diffs {
			totalAdds += d.Additions
		}
		if totalAdds > 100 {
			reasons = append(reasons, fmt.Sprintf("+%d lines added", totalAdds))
		}
		authors := forge.UniqueAuthors(t2.Commits)
		if len(authors) == 1 {
			reasons = append(reasons, "Single contributor")
		} else if len(authors) > 1 {
			reasons = append(reasons, fmt.Sprintf("%d contributors", len(authors)))
		}
	}

	// Lone wolf (v2)
	if h.LoneWolfV2 != nil && h.LoneWolfV2.Detected {
		lw := h.LoneWolfV2
		archetype := lw.Label
		if lw.Archetype.String() != "" {
			archetype = lw.Archetype.String()
		}
		reasons = append(reasons, fmt.Sprintf("%s: strength %.0f%%", archetype, lw.Strength*100))
	}

	// From fork metadata
	if fork.Stars > 0 {
		reasons = append(reasons, fmt.Sprintf("%d stars", fork.Stars))
	}
	if fork.Description != "" && parent != nil && fork.Description != parent.Description {
		reasons = append(reasons, fmt.Sprintf("Custom description: %q", truncate(fork.Description, 60)))
	}

	reasons = append(reasons, "Last pushed "+relativeTimeSince(fork.PushedAt))

	// Limit to 5 reasons
	if len(reasons) > 5 {
		reasons = reasons[:5]
	}

	return reasons
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func relativeTimeSince(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/(24*30)))
	default:
		return fmt.Sprintf("%dy ago", int(d.Hours()/(24*365)))
	}
}
