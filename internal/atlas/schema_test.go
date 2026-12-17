package atlas

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestUnitIDStableAndSplitByFileOps(t *testing.T) {
	base := IDInput{
		SlicerVersion: "atlas.slicer.v0",
		ForkID:        "owner/fork",
		MergeBaseSHA:  "abc",
		HeadSHA:       "def",
	}
	add := func(path string, blob *BlobSHA) FileOp {
		return FileOp{Op: OpAdd, HeadPath: path, BaseBlobSHA: AbsentBlob(), HeadBlobSHA: blob}
	}
	a := base
	a.FileOps = []FileOp{add("b.go", RecordedBlob("bbbb")), add("a.go", RecordedBlob("aaaa"))}
	b := base
	b.FileOps = []FileOp{add("a.go", RecordedBlob("aaaa")), add("b.go", RecordedBlob("bbbb"))}
	if UnitID(a) != UnitID(b) {
		t.Fatal("file-op order changed the id")
	}
	if UnitID(a) == UnitID(base) {
		t.Fatal("an add and an empty manifest hashed the same; empty anchors would collide")
	}
	unset := base
	unset.FileOps = []FileOp{{Op: OpAdd, HeadPath: "a.go", HeadBlobSHA: RecordedBlob("aaaa")}}
	absent := base
	absent.FileOps = []FileOp{{Op: OpAdd, HeadPath: "a.go", BaseBlobSHA: AbsentBlob(), HeadBlobSHA: RecordedBlob("aaaa")}}
	if UnitID(unset) == UnitID(absent) {
		t.Fatal("unrecorded base blob hashed the same as an absent base blob")
	}
	bumped := a
	bumped.SlicerVersion = "atlas.slicer.v1"
	if UnitID(a) == UnitID(bumped) {
		t.Fatal("slicer version did not change the id")
	}
}

func TestUnknownIsOmittedNotZero(t *testing.T) {
	doc := NewDocument(nil)
	doc.Units = &[]ChangeUnit{{
		UnitID:     "u",
		SourceFork: "o/f",
		FileOps:    []FileOp{{Op: OpAdd, HeadPath: "new.go", BaseBlobSHA: AbsentBlob()}},
	}}
	raw := mustJSON(t, doc)
	for _, forbidden := range []string{`"has_tests"`, `"mdg_centrality"`, `"patch_lines"`, `"replay_status"`, `"hunk_disjoint"`} {
		if bytes.Contains(raw, []byte(forbidden)) {
			t.Fatalf("zero or unset field emitted: %s\n%s", forbidden, raw)
		}
	}
	if !bytes.Contains(raw, []byte(`"base_blob_sha":null`)) {
		t.Fatalf("absent base blob was not null: %s", raw)
	}
	if bytes.Contains(raw, []byte(`"head_blob_sha"`)) {
		t.Fatalf("unrecorded head blob was emitted: %s", raw)
	}
}

func TestPartialDocumentIsNotComplete(t *testing.T) {
	if SchemaVersion != "atlas.v1" || BundleSchemaVersion != "spoon-merge-bundle.v1" || DefaultSurvivorCap != 50 || PreviewLineCap != 80 {
		t.Fatalf("schema constants drifted: %s %s %d %d", SchemaVersion, BundleSchemaVersion, DefaultSurvivorCap, PreviewLineCap)
	}
	doc := NewDocument([]Gap{{Reason: "stage 1 trees unavailable"}})
	if doc.Complete {
		t.Fatal("gaps marked the atlas complete")
	}
	raw := mustJSON(t, doc)
	if bytes.Contains(raw, []byte(`"units"`)) {
		t.Fatalf("uncomputed units emitted: %s", raw)
	}
}

func TestAtlasV1Snapshot(t *testing.T) {
	coupled := true
	sources := 1
	doc := NewDocument(nil)
	doc.Units = &[]ChangeUnit{{
		UnitID:           "u1",
		SourceFork:       "o/f",
		LineageRoot:      "o/upstream",
		MergeBaseSHA:     "base",
		HeadSHA:          "head",
		Branch:           "feat",
		CommitSHAs:       []string{"c1"},
		Classification:   "source",
		Granularity:      GranularityFile,
		SliceContainment: ContainmentEntangled,
		SharedGlueHunks:  []string{"go.mod:1"},
		FileOps:          []FileOp{{Op: OpAdd, HeadPath: "pkg/a.go", BaseBlobSHA: AbsentBlob(), HeadBlobSHA: RecordedBlob("aaaa")}},
		ReplayStatus:     ReplayUnavailable,
	}}
	doc.Candidates = &[]CandidateFeature{{
		ID: "c1", UnitIDs: []string{"u1"}, Join: "new_file", IndependentSourceCount: &sources,
	}}
	doc.Composites = &[]CompositeFeature{{
		ID: "k1", MemberIDs: []string{"c1"}, Adjacency: "path", ReplayStatus: ReplayClean, MDGCoupled: &coupled,
	}}
	doc.Hotspots = &[]MissingExtensionPoint{{
		Path: "pkg/store.go", Symbol: "NewStore", UnitIDs: []string{"u1"},
	}}
	got := mustIndent(t, doc)
	want, err := os.ReadFile("testdata/atlas.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("snapshot drift:\n%s", got)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mustIndent(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}
