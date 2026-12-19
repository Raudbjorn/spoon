package atlas

import (
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestFileUnitUsesSourceStatus(t *testing.T) {
	deleted, err := fileUnit(ForkView{ForkID: "o/f", HeadSHA: "h"}, forge.FileDiff{Path: "old.c", Status: "deleted"}, GranularityFile)
	if err != nil {
		t.Fatalf("deleted fileUnit: %v", err)
	}
	if len(deleted.FileOps) != 1 || deleted.FileOps[0].Op != OpDelete || deleted.FileOps[0].BasePath != "old.c" || deleted.FileOps[0].HeadPath != "" {
		t.Fatalf("deleted op: %+v", deleted.FileOps)
	}
	if deleted.FileOps[0].HeadBlobSHA == nil || !deleted.FileOps[0].HeadBlobSHA.Null || deleted.FileOps[0].BaseBlobSHA != nil {
		t.Fatalf("deleted blob SHAs: %+v", deleted.FileOps[0])
	}
	added, err := fileUnit(ForkView{ForkID: "o/f", HeadSHA: "h"}, forge.FileDiff{Path: "new.c", Status: "added"}, GranularityFile)
	if err != nil {
		t.Fatalf("added fileUnit: %v", err)
	}
	if len(added.FileOps) != 1 || added.FileOps[0].Op != OpAdd || added.FileOps[0].BaseBlobSHA == nil || !added.FileOps[0].BaseBlobSHA.Null || added.FileOps[0].HeadBlobSHA != nil {
		t.Fatalf("added op: %+v", added.FileOps)
	}
	rename, err := fileUnit(ForkView{ForkID: "o/f", HeadSHA: "h"}, forge.FileDiff{Path: "new.c", PreviousPath: "old.c", Status: "renamed"}, GranularityFile)
	if err != nil {
		t.Fatalf("rename fileUnit: %v", err)
	}
	if len(rename.FileOps) != 1 || rename.FileOps[0].Op != OpRename || rename.FileOps[0].BasePath != "old.c" || rename.FileOps[0].HeadPath != "new.c" {
		t.Fatalf("rename op: %+v", rename.FileOps)
	}
}
