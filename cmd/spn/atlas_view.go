package main

import (
	"encoding/json"
	"io"

	"github.com/svnbjrn/spoon/internal/atlas"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func writeAtlasView(w io.Writer, rows []forksops.Result) error {
	var unknown []atlas.Gap
	var units []atlas.ChangeUnit
	if len(rows) == 0 {
		unknown = append(unknown, atlas.Gap{Reason: "no survivors"})
	}
	for _, r := range rows {
		if r.T2 == nil || len(r.T2.Diffs) == 0 {
			unknown = append(unknown, atlas.Gap{Reason: "comparison unavailable"})
			continue
		}
		sliced := atlas.Slice(r.T2.Diffs)
		unknown = append(unknown, sliced.Unknown...)
		for _, u := range sliced.Units {
			if len(u.Hunks) == 0 {
				continue
			}
			units = append(units, atlas.ChangeUnit{
				UnitID: atlas.UnitID(atlas.IDInput{
					SlicerVersion: "atlas.slicer.v0",
					ForkID:        r.Fork.ID,
					HeadSHA:       r.T2.HeadSHA,
					FileOps:       []atlas.FileOp{{Op: atlas.OpModify, HeadPath: u.Hunks[0].Path}},
				}),
				SourceFork:  r.Fork.ID,
				HeadSHA:     r.T2.HeadSHA,
				Granularity: atlas.GranularityHeader,
			})
		}
	}
	doc := atlas.NewDocument(unknown)
	if len(units) > 0 {
		doc.Units = &units
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(doc)
}
