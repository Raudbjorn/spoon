package atlas

import (
	"path"
	"strconv"

	"github.com/svnbjrn/spoon/internal/forge"
)

// ChangeUnits wraps Slice. It does not replace the v0 grouping. A unit with no
// header anchor on an unsupported language is file_fallback, never ast_symbol.
// Shared go.mod or import hunks mark every unit in the commit entangled.
func ChangeUnits(files []forge.FileDiff) (units []ChangeUnit, unknown []Gap) {
	sliced := Slice(files)
	unknown = sliced.Unknown
	var glue []string
	for _, u := range sliced.Units {
		for _, h := range u.Hunks {
			if gluePath(h.Path) {
				glue = append(glue, h.Path+":"+strconv.Itoa(h.Hunk))
			}
		}
	}
	entangled := len(glue) > 0 && len(sliced.Units) > 1
	for _, u := range sliced.Units {
		id, err := UnitID(idInput(u))
		if err != nil {
			p := ""
			if len(u.Hunks) > 0 {
				p = u.Hunks[0].Path
			}
			unknown = append(unknown, Gap{Path: p, Reason: err.Error()})
			continue
		}
		cu := ChangeUnit{
			UnitID:      id,
			SourceFork:  "",
			Granularity: granularity(u),
		}
		if entangled {
			cu.SliceContainment = ContainmentEntangled
			cu.SharedGlueHunks = append([]string(nil), glue...)
		} else if cu.Granularity == GranularityFile {
			cu.SliceContainment = ContainmentClean
		} else {
			cu.SliceContainment = ContainmentExact
		}
		units = append(units, cu)
	}
	return units, unknown
}

func granularity(u Unit) string {
	for _, h := range u.Hunks {
		if h.Anchor != "" {
			return GranularityHeader
		}
		ext := path.Ext(h.Path)
		if ext == ".go" || ext == ".py" {
			return GranularityHeader
		}
	}
	return GranularityFile
}

func gluePath(p string) bool {
	base := path.Base(p)
	return base == "go.mod" || base == "go.sum" || base == "requirements.txt" || base == "package.json"
}

func idInput(u Unit) IDInput {
	var ops []FileOp
	seen := map[string]bool{}
	for _, h := range u.Hunks {
		if seen[h.Path] {
			continue
		}
		seen[h.Path] = true
		op := FileOp{Op: OpModify, HeadPath: h.Path, BasePath: h.Path}
		if h.OldStart == 0 {
			op.Op = OpAdd
			op.BasePath = ""
			op.BaseBlobSHA = AbsentBlob()
		} else if h.NewStart == 0 {
			op.Op = OpDelete
			op.HeadPath = ""
			op.HeadBlobSHA = AbsentBlob()
		}
		ops = append(ops, op)
	}
	return IDInput{SlicerVersion: "atlas.slicer.v0", FileOps: ops}
}
