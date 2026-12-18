package atlas

import (
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestFileUnitUsesSourceStatus(t *testing.T) {
	deleted := fileUnit(ForkView{ForkID: "o/f", HeadSHA: "h"}, forge.FileDiff{Path: "old.c", Status: "deleted"}, GranularityFile)
	if len(deleted.FileOps) != 1 || deleted.FileOps[0].Op != OpDelete || deleted.FileOps[0].BasePath != "old.c" || deleted.FileOps[0].HeadPath != "" {
		t.Fatalf("deleted op: %+v", deleted.FileOps)
	}
	rename := fileUnit(ForkView{ForkID: "o/f", HeadSHA: "h"}, forge.FileDiff{Path: "new.c", PreviousPath: "old.c", Status: "renamed"}, GranularityFile)
	if len(rename.FileOps) != 1 || rename.FileOps[0].Op != OpRename || rename.FileOps[0].BasePath != "old.c" || rename.FileOps[0].HeadPath != "new.c" {
		t.Fatalf("rename op: %+v", rename.FileOps)
	}
}
