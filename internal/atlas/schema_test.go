package atlas

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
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
	if mustUnitID(t, a) != mustUnitID(t, b) {
		t.Fatal("file-op order changed the id")
	}
	if mustUnitID(t, a) == mustUnitID(t, base) {
		t.Fatal("an add and an empty manifest hashed the same; empty anchors would collide")
	}
	unset := base
	unset.FileOps = []FileOp{{Op: OpAdd, HeadPath: "a.go", HeadBlobSHA: RecordedBlob("aaaa")}}
	absent := base
	absent.FileOps = []FileOp{{Op: OpAdd, HeadPath: "a.go", BaseBlobSHA: AbsentBlob(), HeadBlobSHA: RecordedBlob("aaaa")}}
	if mustUnitID(t, unset) == mustUnitID(t, absent) {
		t.Fatal("unrecorded base blob hashed the same as an absent base blob")
	}
	bumped := a
	bumped.SlicerVersion = "atlas.slicer.v1"
	if mustUnitID(t, a) == mustUnitID(t, bumped) {
		t.Fatal("slicer version did not change the id")
	}
}

func TestUnitIDSplitBySpansOnly(t *testing.T) {
	base := IDInput{
		SlicerVersion: "atlas.slicer.v2",
		ForkID:        "owner/fork",
		MergeBaseSHA:  "abc",
		HeadSHA:       "def",
		FileOps:       []FileOp{{Op: OpAdd, HeadPath: "a.go", BaseBlobSHA: AbsentBlob()}},
	}
	first := base
	first.Spans = []FileSpan{{Path: "a.go", HeadStart: intPtr(1), HeadEnd: intPtr(10)}}
	second := base
	second.Spans = []FileSpan{{Path: "a.go", HeadStart: intPtr(20), HeadEnd: intPtr(30)}}
	if mustUnitID(t, first) == mustUnitID(t, second) {
		t.Fatal("two slices of the same added file with different head spans hashed the same")
	}
	pairA := base
	pairA.Spans = []FileSpan{
		{Path: "a.go", HeadStart: intPtr(20), HeadEnd: intPtr(30)},
		{Path: "a.go", HeadStart: intPtr(1), HeadEnd: intPtr(10)},
	}
	pairB := base
	pairB.Spans = []FileSpan{
		{Path: "a.go", HeadStart: intPtr(1), HeadEnd: intPtr(10)},
		{Path: "a.go", HeadStart: intPtr(20), HeadEnd: intPtr(30)},
	}
	if mustUnitID(t, pairA) != mustUnitID(t, pairB) {
		t.Fatal("file-span order changed the id")
	}
}

func TestUnitIDCanonicalBytesAndHTMLChars(t *testing.T) {
	// "a<b&c>d.go" sorts before "aZ.go" in raw UTF-8 ('<' 0x3c < 'Z' 0x5a),
	// whereas HTML-escaped "a\u003cb..." ('\' 0x5c) would sort after "aZ.go".
	in := IDInput{
		SlicerVersion: "atlas.slicer.v2",
		ForkID:        "owner/fork",
		MergeBaseSHA:  "base",
		HeadSHA:       "head",
		FileOps: []FileOp{
			{Op: OpAdd, HeadPath: "aZ.go", BaseBlobSHA: AbsentBlob()},
			{Op: OpAdd, HeadPath: "a<b&c>d.go", BaseBlobSHA: AbsentBlob()},
		},
		Spans: []FileSpan{
			{Path: "aZ.go", HeadStart: intPtr(1), HeadEnd: intPtr(2)},
			{Path: "a<b&c>d.go", HeadStart: intPtr(1), HeadEnd: intPtr(2)},
		},
	}
	wantLine := `{"slicer_version":"atlas.slicer.v2","fork_id":"owner/fork","merge_base_sha":"base","head_sha":"head",` +
		`"file_ops":[{"op":"add","head_path":"a<b&c>d.go","base_blob_sha":null},{"op":"add","head_path":"aZ.go","base_blob_sha":null}],` +
		`"file_spans":[{"path":"a<b&c>d.go","head_start":1,"head_end":2},{"path":"aZ.go","head_start":1,"head_end":2}]}` + "\n"
	wantSum := sha256.Sum256([]byte(wantLine))
	want := hex.EncodeToString(wantSum[:])
	if got := mustUnitID(t, in); got != want {
		t.Fatalf("UnitID canonical bytes drifted:\ngot  %s\nwant %s", got, want)
	}
}

func TestUnitIDRejectsInvalidBlobSHAAndInvalidUTF8(t *testing.T) {
	if got := RecordedBlob(""); got != nil {
		t.Fatalf("RecordedBlob(\"\") = %#v, want nil", got)
	}
	cases := []struct {
		name string
		in   IDInput
	}{
		{
			name: "empty recorded blob sha",
			in: IDInput{
				SlicerVersion: "v2",
				FileOps:       []FileOp{{Op: OpAdd, HeadPath: "a.go", HeadBlobSHA: &BlobSHA{}}},
			},
		},
		{
			name: "blob sha both null and recorded",
			in: IDInput{
				SlicerVersion: "v2",
				FileOps:       []FileOp{{Op: OpAdd, HeadPath: "a.go", BaseBlobSHA: &BlobSHA{Null: true, SHA: "x"}}},
			},
		},
		{
			name: "invalid utf-8 head path A",
			in: IDInput{
				SlicerVersion: "v2",
				FileOps:       []FileOp{{Op: OpAdd, HeadPath: "bad/\x80.go"}},
			},
		},
		{
			name: "invalid utf-8 head path B",
			in: IDInput{
				SlicerVersion: "v2",
				FileOps:       []FileOp{{Op: OpAdd, HeadPath: "bad/\xff.go"}},
			},
		},
		{
			name: "invalid utf-8 span path",
			in: IDInput{
				SlicerVersion: "v2",
				Spans:         []FileSpan{{Path: "bad/\xfe.go"}},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := UnitID(tc.in); err == nil {
				t.Fatalf("UnitID(%s) succeeded, want error", tc.name)
			}
		})
	}
}

func TestBlobSHADecode(t *testing.T) {
	var absent BlobSHA
	if err := json.Unmarshal([]byte("null"), &absent); err != nil {
		t.Fatalf("unmarshal null: %v", err)
	}
	if !absent.Null || absent.SHA != "" {
		t.Fatalf("null decoded as %+v", absent)
	}

	var padded BlobSHA
	if err := padded.UnmarshalJSON([]byte("  null \n")); err != nil {
		t.Fatalf("unmarshal padded null: %v", err)
	}
	if !padded.Null || padded.SHA != "" {
		t.Fatalf("padded null decoded as %+v", padded)
	}

	var recorded BlobSHA
	if err := json.Unmarshal([]byte(`"aaaa"`), &recorded); err != nil {
		t.Fatalf("unmarshal string: %v", err)
	}
	if recorded.Null || recorded.SHA != "aaaa" {
		t.Fatalf("string decoded as %+v", recorded)
	}

	for _, raw := range []string{`""`, `123`, `{}`} {
		var bad BlobSHA
		if err := json.Unmarshal([]byte(raw), &bad); err == nil {
			t.Fatalf("unmarshal %s succeeded (%+v), want error", raw, bad)
		}
	}
}

func TestFileOpBlobSHATriStateDecode(t *testing.T) {
	var op FileOp
	if err := json.Unmarshal([]byte(`{"op":"add","head_path":"a.go","base_blob_sha":null}`), &op); err != nil {
		t.Fatalf("unmarshal add with null base: %v", err)
	}
	if op.BaseBlobSHA == nil || !op.BaseBlobSHA.Null || op.BaseBlobSHA.SHA != "" {
		t.Fatalf("base_blob_sha = %#v, want AbsentBlob()", op.BaseBlobSHA)
	}
	if op.HeadBlobSHA != nil {
		t.Fatalf("omitted head_blob_sha = %#v, want nil", op.HeadBlobSHA)
	}

	// Reusing op across another unmarshal must not leak stale BaseBlobSHA.
	if err := json.Unmarshal([]byte(`{"op":"modify","base_path":"a.go","head_path":"a.go","head_blob_sha":"deadbeef"}`), &op); err != nil {
		t.Fatalf("unmarshal modify: %v", err)
	}
	if op.BaseBlobSHA != nil {
		t.Fatalf("omitted base_blob_sha = %#v, want nil", op.BaseBlobSHA)
	}
	if op.HeadBlobSHA == nil || op.HeadBlobSHA.Null || op.HeadBlobSHA.SHA != "deadbeef" {
		t.Fatalf("head_blob_sha = %#v, want RecordedBlob(deadbeef)", op.HeadBlobSHA)
	}

	for _, bad := range []string{
		`{"op":"add","head_path":"a.go","base_blob_sha":""}`,
		`{"op":"add","head_path":"a.go","head_blob_sha":42}`,
	} {
		var out FileOp
		if err := json.Unmarshal([]byte(bad), &out); err == nil {
			t.Fatalf("unmarshal %s succeeded (%+v), want error", bad, out)
		}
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
	for _, forbidden := range []string{
		`"has_tests"`, `"mdg_centrality"`, `"patch_lines"`, `"replay_status"`, `"hunk_disjoint"`,
		`"commit_shas"`, `"shared_glue_hunks"`, `"upstream_anchors"`, `"new_exports_or_flags"`, `"dep_delta"`, `"unknown"`,
	} {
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

func TestComputedEmptyValuesPreservedAndIDSlicesNeverNull(t *testing.T) {
	noReview := false
	doc := NewDocument([]Gap{})
	doc.Units = &[]ChangeUnit{{
		UnitID:            "u1",
		SourceFork:        "o/f",
		CommitSHAs:        []string{},
		SharedGlueHunks:   []string{},
		UpstreamAnchors:   []Anchor{},
		NewExportsOrFlags: []string{},
		FileSpans:         []FileSpan{},
		FileOps:           []FileOp{},
		DepDelta:          []string{},
	}}
	doc.Candidates = &[]CandidateFeature{{ID: "c1", NeedsReview: &noReview}}
	doc.Composites = &[]CompositeFeature{{ID: "k1"}}
	doc.Hotspots = &[]MissingExtensionPoint{{Path: "p.go", Symbol: "S"}}

	raw := mustJSON(t, doc)
	for _, required := range []string{
		`"unknown":[]`,
		`"commit_shas":[]`,
		`"shared_glue_hunks":[]`,
		`"upstream_anchors":[]`,
		`"new_exports_or_flags":[]`,
		`"file_spans":[]`,
		`"file_ops":[]`,
		`"dep_delta":[]`,
		`"needs_review":false`,
		`"unit_ids":[]`,
		`"member_ids":[]`,
		`"complete":true`,
	} {
		if !bytes.Contains(raw, []byte(required)) {
			t.Fatalf("missing computed-empty field %s in %s", required, raw)
		}
	}
	if bytes.Contains(raw, []byte(":null")) {
		t.Fatalf("unexpected null array emitted: %s", raw)
	}

	var decoded Document
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("round-trip decode: %v", err)
	}
	u := (*decoded.Units)[0]
	if u.DepDelta == nil || len(u.DepDelta) != 0 {
		t.Fatalf("dep_delta did not round-trip as computed empty: %#v", u.DepDelta)
	}
	c := (*decoded.Candidates)[0]
	if c.NeedsReview == nil || *c.NeedsReview {
		t.Fatalf("needs_review did not round-trip as false: %#v", c.NeedsReview)
	}
}

func TestPartialDocumentIsNotComplete(t *testing.T) {
	if SchemaVersion != "atlas.v1" || BundleSchemaVersion != "spoon-merge-bundle.v1" || DefaultSurvivorCap != 50 || PreviewLineCap != 80 {
		t.Fatalf("schema constants drifted: %s %s %d %d", SchemaVersion, BundleSchemaVersion, DefaultSurvivorCap, PreviewLineCap)
	}
	// Empty NewDocument(nil) has all sections nil, so it must not claim complete.
	empty := NewDocument(nil)
	if empty.Complete || empty.IsComplete() {
		t.Fatal("document with nil sections reported complete")
	}
	if !bytes.Contains(mustJSON(t, empty), []byte(`"complete":false`)) {
		t.Fatalf("document with nil sections marshaled complete=true: %s", mustJSON(t, empty))
	}

	doc := NewDocument([]Gap{{Reason: "stage 1 trees unavailable"}})
	if doc.Complete || doc.IsComplete() {
		t.Fatal("gaps marked the atlas complete")
	}
	raw := mustJSON(t, doc)
	if bytes.Contains(raw, []byte(`"units"`)) {
		t.Fatalf("uncomputed units emitted: %s", raw)
	}

	// Appending a gap after populating all sections must flip complete to false on marshal.
	full := NewDocument(nil)
	var nilUnits []ChangeUnit
	full.Units = &nilUnits // pointer to nil slice must serialize as [], not null
	full.Candidates = &[]CandidateFeature{}
	full.Composites = &[]CompositeFeature{}
	full.Hotspots = &[]MissingExtensionPoint{}
	fullRaw := mustJSON(t, full)
	if !bytes.Contains(fullRaw, []byte(`"complete":true`)) || !bytes.Contains(fullRaw, []byte(`"units":[]`)) {
		t.Fatalf("populated document failed: %s", fullRaw)
	}
	full.AddGap(Gap{Path: "x.go", Reason: "truncated"})
	if full.Complete || full.IsComplete() {
		t.Fatal("AddGap left document complete")
	}
	if !bytes.Contains(mustJSON(t, full), []byte(`"complete":false`)) {
		t.Fatalf("document with appended gap marshaled complete=true: %s", mustJSON(t, full))
	}
	// Direct append to Unknown must also flip marshaled complete to false.
	direct := NewDocument(nil)
	direct.Complete = true
	direct.Units = &[]ChangeUnit{}
	direct.Candidates = &[]CandidateFeature{}
	direct.Composites = &[]CompositeFeature{}
	direct.Hotspots = &[]MissingExtensionPoint{}
	direct.Unknown = append(direct.Unknown, Gap{Reason: "late gap"})
	if !bytes.Contains(mustJSON(t, direct), []byte(`"complete":false`)) {
		t.Fatalf("direct Unknown append marshaled complete=true: %s", mustJSON(t, direct))
	}
}

func TestDocumentMarshalPreservesUnescapedHTML(t *testing.T) {
	doc := NewDocument(nil)
	doc.Units = &[]ChangeUnit{{UnitID: "u1", SourceFork: "o/f", PatchPreview: "+a->b && c < d\n"}}
	doc.Candidates = &[]CandidateFeature{}
	doc.Composites = &[]CompositeFeature{}
	doc.Hotspots = &[]MissingExtensionPoint{}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `a->b && c < d`) {
		t.Fatalf("HTML chars were escaped despite SetEscapeHTML(false): %s", buf.String())
	}
}

func TestAtlasV1Snapshot(t *testing.T) {
	coupled := true
	sources := 1
	headStart, headEnd := 1, 12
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
		UpstreamAnchors:  []Anchor{{Path: "pkg/store.go", Symbol: "NewStore", Kind: "header"}},
		FileSpans:        []FileSpan{{Path: "pkg/a.go", HeadStart: &headStart, HeadEnd: &headEnd}},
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

	// Verify round-trip decode preserves BlobSHA tri-state and all fields.
	var decoded Document
	if err := json.Unmarshal(want, &decoded); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if decoded.Units == nil || len(*decoded.Units) != 1 || len((*decoded.Units)[0].FileOps) != 1 {
		t.Fatalf("decoded units missing FileOps: %+v", decoded.Units)
	}
	op := (*decoded.Units)[0].FileOps[0]
	if op.BaseBlobSHA == nil || !op.BaseBlobSHA.Null {
		t.Fatalf("decoded BaseBlobSHA = %#v, want AbsentBlob()", op.BaseBlobSHA)
	}
	if op.HeadBlobSHA == nil || op.HeadBlobSHA.Null || op.HeadBlobSHA.SHA != "aaaa" {
		t.Fatalf("decoded HeadBlobSHA = %#v, want RecordedBlob(aaaa)", op.HeadBlobSHA)
	}
	if roundTrip := mustIndent(t, decoded); !bytes.Equal(roundTrip, want) {
		t.Fatalf("snapshot round-trip drift:\n%s", roundTrip)
	}
}

func mustUnitID(t *testing.T, in IDInput) string {
	t.Helper()
	id, err := UnitID(in)
	if err != nil {
		t.Fatalf("UnitID failed: %v", err)
	}
	return id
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
