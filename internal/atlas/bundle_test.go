package atlas

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestBundleRoundTripIsStable(t *testing.T) {
	b := MergeBundle{
		UpstreamHead: "aaa", ForkHead: "bbb", MergeBases: []string{"ccc"}, BaseTopology: "single",
		ReplayStatus: ReplayConflicted, ConflictStyle: "unset",
		FileOps:          []FileOp{{Op: OpAdd, HeadPath: "new.go", BaseBlobSHA: AbsentBlob(), HeadBlobSHA: RecordedBlob("dddd")}},
		SliceContainment: ContainmentExact,
	}
	raw1, dig1, err := WriteBundle(b)
	if err != nil {
		t.Fatal(err)
	}
	_, dig2, err := WriteBundle(b)
	if err != nil || dig1 != dig2 {
		t.Fatal(dig1, dig2, err)
	}
	var back MergeBundle
	if err := json.Unmarshal(raw1, &back); err != nil {
		t.Fatal(err)
	}
	if back.SchemaVersion != BundleSchemaVersion || back.Source != "spoon" {
		t.Fatalf("%+v", back)
	}
	if !bytes.Contains(raw1, []byte(`"base_blob_sha":null`)) {
		t.Fatalf("%s", raw1)
	}
	if bytes.Contains(raw1, []byte("hunk_disjoint")) || bytes.Contains(raw1, []byte("func Ours")) {
		t.Fatal("bundle stored a status name or source text")
	}
}
