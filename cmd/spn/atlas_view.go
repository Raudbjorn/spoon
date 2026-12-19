package main

import (
	"encoding/json"
	"io"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func writeAtlasView(w io.Writer, rows []forksops.Result, format, target, gitRepo string, opts ...atlas.LedgerMeta) error {
	clusters := projectRows(rows, gitRepo)
	meta := atlas.LedgerMeta{TargetRepo: target, SocialDisabled: true}
	if len(opts) > 0 {
		meta = opts[0]
		meta.TargetRepo = target
		meta.SocialDisabled = true
	}
	if format == "digest" {
		_, err := io.WriteString(w, atlas.Digest(clusters))
		return err
	}
	if format == "html" {
		_, err := io.WriteString(w, atlas.HTMLPage(clusters))
		return err
	}
	if format == "json" {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		return enc.Encode(documentFrom(clusters))
	}
	return atlas.WriteLedger(w, meta, clusters)
}

func projectRows(rows []forksops.Result, gitRepo string) []atlas.Cluster {
	order := []string{}
	byHead := map[string]*atlas.Cluster{}
	for _, r := range rows {
		head := ""
		if r.T2 != nil && r.T2.HeadSHA != "" {
			head = r.T2.HeadSHA
		} else if r.Fork.DefaultTipSHA != "" {
			head = r.Fork.DefaultTipSHA
		}
		key := head
		if key == "" {
			key = "fork:" + r.Fork.ID
		}
		c := byHead[key]
		if c == nil {
			c = &atlas.Cluster{HeadSHA: head, Forks: []string{r.Fork.ID}}
			byHead[key] = c
			order = append(order, key)
			view := atlas.ForkView{ForkID: r.Fork.ID, HeadSHA: head, Branch: r.Fork.DefaultBranch, GitDir: gitRepo, Remote: r.Fork.URL}
			if r.T2 != nil {
				view.MergeBaseSHA = r.T2.BaseSHA
				view.Ahead = r.T2.AheadCount
				view.Behind = r.T2.BehindCount
				view.Unavailable = r.T2.UnavailableReason
				view.Diffs = r.T2.Diffs
				if r.T2.ComparedBranch != "" {
					view.Branch = r.T2.ComparedBranch
				}
				if view.HeadSHA == "" {
					view.HeadSHA = r.Fork.DefaultTipSHA
				}
			} else {
				view.Unavailable = "not_compared"
			}
			proj := atlas.Project(view)
			c.Units = proj.Units
			c.Gaps = proj.Gaps
			c.DiffSource = proj.DiffSource
			c.Filtered = len(proj.Filtered)
			c.FilteredPaths = proj.Filtered
			c.Branch = view.Branch
			c.MergeBase = view.MergeBaseSHA
			c.Ahead = view.Ahead
			c.Behind = view.Behind
			if len(proj.Units) == 0 && len(proj.Gaps) > 0 {
				c.Reason = proj.Gaps[0].Reason
			}
			continue
		}
		c.Forks = append(c.Forks, r.Fork.ID)
		if shouldReplaceProjection(*c, r, gitRepo) {
			view := atlas.ForkView{ForkID: r.Fork.ID, HeadSHA: head, Branch: r.Fork.DefaultBranch, GitDir: gitRepo, Remote: r.Fork.URL}
			if r.T2 != nil {
				view.MergeBaseSHA = r.T2.BaseSHA
				view.Ahead = r.T2.AheadCount
				view.Behind = r.T2.BehindCount
				view.Unavailable = r.T2.UnavailableReason
				view.Diffs = r.T2.Diffs
				if r.T2.ComparedBranch != "" {
					view.Branch = r.T2.ComparedBranch
				}
			}
			proj := atlas.Project(view)
			c.Units, c.Gaps = proj.Units, proj.Gaps
			c.DiffSource = proj.DiffSource
			c.Filtered, c.FilteredPaths = len(proj.Filtered), proj.Filtered
			c.Branch, c.MergeBase, c.Ahead, c.Behind = view.Branch, view.MergeBaseSHA, view.Ahead, view.Behind
		}
	}
	out := make([]atlas.Cluster, 0, len(order))
	for _, key := range order {
		out = append(out, *byHead[key])
	}
	return out
}

func shouldReplaceProjection(c atlas.Cluster, r forksops.Result, gitRepo string) bool {
	if r.T2 == nil || len(r.T2.Diffs) == 0 {
		return false
	}
	currentPatches := 0
	for _, u := range c.Units {
		if u.PatchPreview != "" {
			currentPatches++
		}
	}
	candidatePatches := 0
	for _, f := range r.T2.Diffs {
		if f.Patch != "" {
			candidatePatches++
		}
	}
	return candidatePatches > currentPatches
}

func documentFrom(clusters []atlas.Cluster) atlas.Document {
	unknown := []atlas.Gap{}
	units := []atlas.ChangeUnit{}
	for _, c := range clusters {
		unknown = append(unknown, c.Gaps...)
		units = append(units, c.Units...)
	}
	doc := atlas.NewDocument(unknown)
	doc.Units = &units
	syn := atlas.Synthesize(units)
	cands := syn.Candidates
	if cands == nil {
		cands = []atlas.CandidateFeature{}
	}
	hot := syn.Hotspots
	if hot == nil {
		hot = []atlas.MissingExtensionPoint{}
	}
	doc.Candidates = &cands
	// Synthesize passes a nil merge-tree probe, so leave Composites nil
	// (uncomputed) until a probe runs rather than emitting a fake [].
	if syn.Composites != nil {
		comps := syn.Composites
		doc.Composites = &comps
	}
	doc.Hotspots = &hot
	doc.Complete = doc.IsComplete()
	return doc
}
