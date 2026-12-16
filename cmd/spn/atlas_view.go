package main

import (
	"encoding/json"
	"io"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func writeAtlasView(w io.Writer, rows []forksops.Result, format string) error {
	clusters := projectRows(rows)
	if format == "digest" {
		_, err := io.WriteString(w, atlas.Digest(clusters))
		return err
	}
	if format == "html" {
		_, err := io.WriteString(w, atlas.HTMLPage(clusters))
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if format == "json" {
		return enc.Encode(documentFrom(clusters))
	}
	if err := enc.Encode(map[string]any{"type": "meta", "schema_version": "atlas.v1", "heads": len(clusters)}); err != nil {
		return err
	}
	var all []atlas.ChangeUnit
	for _, c := range clusters {
		if err := enc.Encode(map[string]any{"type": "fork_cluster", "head_sha": c.HeadSHA, "forks": c.Forks, "filtered": c.Filtered}); err != nil {
			return err
		}
		for _, u := range c.Units {
			all = append(all, u)
			if err := enc.Encode(map[string]any{"type": "unit", "unit": u}); err != nil {
				return err
			}
		}
		for _, g := range c.Gaps {
			if err := enc.Encode(map[string]any{"type": "gap", "gap": g}); err != nil {
				return err
			}
		}
	}
	syn := atlas.Synthesize(all)
	for _, c := range syn.Candidates {
		if err := enc.Encode(map[string]any{"type": "candidate", "candidate": c}); err != nil {
			return err
		}
	}
	for _, h := range syn.Hotspots {
		if err := enc.Encode(map[string]any{"type": "hotspot", "hotspot": h}); err != nil {
			return err
		}
	}
	return nil
}

func projectRows(rows []forksops.Result) []atlas.Cluster {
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
			view := atlas.ForkView{ForkID: r.Fork.ID, HeadSHA: head, Branch: r.Fork.DefaultBranch}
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
			c.Filtered = len(proj.Filtered)
			continue
		}
		c.Forks = append(c.Forks, r.Fork.ID)
	}
	out := make([]atlas.Cluster, 0, len(order))
	for _, key := range order {
		out = append(out, *byHead[key])
	}
	return out
}

func documentFrom(clusters []atlas.Cluster) atlas.Document {
	var unknown []atlas.Gap
	var units []atlas.ChangeUnit
	for _, c := range clusters {
		unknown = append(unknown, c.Gaps...)
		units = append(units, c.Units...)
	}
	doc := atlas.NewDocument(unknown)
	if len(units) > 0 {
		doc.Units = &units
		syn := atlas.Synthesize(units)
		if len(syn.Candidates) > 0 {
			doc.Candidates = &syn.Candidates
		}
		if len(syn.Composites) > 0 {
			doc.Composites = &syn.Composites
		}
		if len(syn.Hotspots) > 0 {
			doc.Hotspots = &syn.Hotspots
		}
	}
	return doc
}
