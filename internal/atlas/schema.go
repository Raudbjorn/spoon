package atlas

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
)

const (
	SchemaVersion       = "atlas.v1"
	BundleSchemaVersion = "spoon-merge-bundle.v1"
	// DefaultSurvivorCap is the Stage 0 handoff size. Ranking is not part of that handoff.
	DefaultSurvivorCap = 50
	// PreviewLineCap bounds patch_preview only. The canonical patch object is uncapped.
	PreviewLineCap = 80
)

const (
	GranularityHeader = "header_anchor"
	GranularityAST    = "ast_symbol"
	GranularityFile   = "file_fallback"

	ContainmentExact     = "exact_commit_scoped"
	ContainmentClean     = "ast_sliced_clean"
	ContainmentEntangled = "entangled_shared_glue"

	OpAdd    = "add"
	OpModify = "modify"
	OpDelete = "delete"
	OpRename = "rename"
)

// ReplayStatus is mrgr's replay enum plus unavailable. unavailable means spoon
// did not run merge-tree. It is not clean and not error. hunk_disjoint is not a status.
type ReplayStatus string

const (
	ReplayClean             ReplayStatus = "clean"
	ReplayConflicted        ReplayStatus = "conflicted"
	ReplayUnrelated         ReplayStatus = "unrelated"
	ReplayUnsupportedDriver ReplayStatus = "unsupported-custom-driver"
	ReplayError             ReplayStatus = "error"
	ReplayUnavailable       ReplayStatus = "unavailable"
)

// BlobSHA is tri-state. A nil pointer means the blob was not recorded and is
// omitted. AbsentBlob means the path is not on that side. Those are different
// facts: an add has no base blob, and a missing fetch is not an add.
type BlobSHA struct {
	Null bool
	SHA  string
}

func AbsentBlob() *BlobSHA { return &BlobSHA{Null: true} }

func RecordedBlob(sha string) *BlobSHA { return &BlobSHA{SHA: sha} }

func (b BlobSHA) MarshalJSON() ([]byte, error) {
	if b.Null {
		if b.SHA != "" {
			return nil, errors.New("atlas: blob sha is both absent and recorded")
		}
		return []byte("null"), nil
	}
	if b.SHA == "" {
		return nil, errors.New("atlas: recorded blob sha is empty")
	}
	return json.Marshal(b.SHA)
}

func (b *BlobSHA) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*b = BlobSHA{Null: true}
		return nil
	}
	var sha string
	if err := json.Unmarshal(raw, &sha); err != nil {
		return err
	}
	*b = BlobSHA{SHA: sha}
	return nil
}

type FileOp struct {
	Op          string   `json:"op"`
	BasePath    string   `json:"base_path,omitempty"`
	HeadPath    string   `json:"head_path,omitempty"`
	BaseBlobSHA *BlobSHA `json:"base_blob_sha,omitempty"`
	HeadBlobSHA *BlobSHA `json:"head_blob_sha,omitempty"`
	FileMode    *string  `json:"file_mode,omitempty"`
}

type FileSpan struct {
	Path      string `json:"path"`
	BaseStart *int   `json:"base_start,omitempty"`
	BaseEnd   *int   `json:"base_end,omitempty"`
	HeadStart *int   `json:"head_start,omitempty"`
	HeadEnd   *int   `json:"head_end,omitempty"`
}

// Anchor is a Git hunk header unless Kind is a symbol kind. A header is not a symbol.
type Anchor struct {
	Path          string   `json:"path"`
	Symbol        string   `json:"symbol,omitempty"`
	Kind          string   `json:"kind"`
	MDGCentrality *float64 `json:"mdg_centrality,omitempty"`
}

type ChangeUnit struct {
	UnitID            string       `json:"unit_id"`
	SourceFork        string       `json:"source_fork"`
	LineageRoot       string       `json:"lineage_root,omitempty"`
	Branch            string       `json:"branch,omitempty"`
	MergeBaseSHA      string       `json:"merge_base_sha,omitempty"`
	HeadSHA           string       `json:"head_sha,omitempty"`
	CommitSHAs        []string     `json:"commit_shas,omitempty"`
	Classification    string       `json:"classification,omitempty"`
	Granularity       string       `json:"granularity,omitempty"`
	SliceContainment  string       `json:"slice_containment,omitempty"`
	SharedGlueHunks   []string     `json:"shared_glue_hunks,omitempty"`
	UpstreamAnchors   []Anchor     `json:"upstream_anchors,omitempty"`
	NewExportsOrFlags []string     `json:"new_exports_or_flags,omitempty"`
	FileSpans         []FileSpan   `json:"file_spans,omitempty"`
	FileOps           []FileOp     `json:"file_ops,omitempty"`
	HasTests          *bool        `json:"has_tests,omitempty"`
	DepDelta          []string     `json:"dep_delta,omitempty"`
	PatchPayload      string       `json:"-"`
	PatchPreview      string       `json:"patch_preview,omitempty"`
	PatchLines        *int         `json:"patch_lines,omitempty"`
	PatchTruncated    *bool        `json:"patch_truncated,omitempty"`
	PatchOID          string       `json:"patch_oid,omitempty"`
	ReplayStatus      ReplayStatus `json:"replay_status,omitempty"`
}

type CandidateFeature struct {
	ID                     string   `json:"id"`
	UnitIDs                []string `json:"unit_ids"`
	Anchor                 string   `json:"anchor,omitempty"`
	Join                   string   `json:"join,omitempty"`
	IndependentSourceCount *int     `json:"independent_source_count,omitempty"`
	NeedsReview            bool     `json:"needs_review,omitempty"`
}

type CompositeFeature struct {
	ID           string       `json:"id"`
	MemberIDs    []string     `json:"member_ids"`
	Module       string       `json:"module,omitempty"`
	Adjacency    string       `json:"adjacency,omitempty"`
	ReplayStatus ReplayStatus `json:"replay_status,omitempty"`
	MDGCoupled   *bool        `json:"mdg_coupled,omitempty"`
}

type MissingExtensionPoint struct {
	Path            string       `json:"path"`
	Symbol          string       `json:"symbol"`
	UnitIDs         []string     `json:"unit_ids"`
	DivergentIntent *bool        `json:"divergent_intent,omitempty"`
	ReplayStatus    ReplayStatus `json:"replay_status,omitempty"`
}

// Document is the opt-in atlas.v1 payload. Nil slices are not computed.
// An empty non-nil slice was computed and found nothing. Gap field names stay
// camelCase because v0 already emits atlas.Gap.
type Document struct {
	SchemaVersion string                   `json:"schema_version"`
	Complete      bool                     `json:"complete"`
	Unknown       []Gap                    `json:"unknown,omitempty"`
	Units         *[]ChangeUnit            `json:"units,omitempty"`
	Candidates    *[]CandidateFeature      `json:"candidates,omitempty"`
	Composites    *[]CompositeFeature      `json:"composites,omitempty"`
	Hotspots      *[]MissingExtensionPoint `json:"missing_extension_points,omitempty"`
}

func NewDocument(unknown []Gap) Document {
	return Document{SchemaVersion: SchemaVersion, Complete: len(unknown) == 0, Unknown: unknown}
}

// IDInput is the unit_id manifest. Anchors are not part of it: two slices with
// empty anchors and different file ops must not collide. A slicer change bumps
// SlicerVersion and therefore the id.
type IDInput struct {
	SlicerVersion string
	ForkID        string
	MergeBaseSHA  string
	HeadSHA       string
	FileOps       []FileOp
	Spans         []FileSpan
}

// UnitID is the lowercase hex SHA-256 of one canonical JSON line: slicer
// version, fork, merge base, head, then file ops and spans sorted by their
// own JSON. Nil and empty slices hash the same.
func UnitID(in IDInput) string {
	ops := slices.Clone(in.FileOps)
	spans := slices.Clone(in.Spans)
	slices.SortFunc(ops, func(a, b FileOp) int { return bytes.Compare(mustOpJSON(a), mustOpJSON(b)) })
	slices.SortFunc(spans, func(a, b FileSpan) int { return bytes.Compare(mustSpanJSON(a), mustSpanJSON(b)) })
	if ops == nil {
		ops = []FileOp{}
	}
	if spans == nil {
		spans = []FileSpan{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(idBody{in.SlicerVersion, in.ForkID, in.MergeBaseSHA, in.HeadSHA, ops, spans}); err != nil {
		panic(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return hex.EncodeToString(sum[:])
}

type idBody struct {
	SlicerVersion string     `json:"slicer_version"`
	ForkID        string     `json:"fork_id"`
	MergeBaseSHA  string     `json:"merge_base_sha"`
	HeadSHA       string     `json:"head_sha"`
	FileOps       []FileOp   `json:"file_ops"`
	FileSpans     []FileSpan `json:"file_spans"`
}

func mustOpJSON(op FileOp) []byte {
	raw, err := json.Marshal(op)
	if err != nil {
		panic(err)
	}
	return raw
}

func mustSpanJSON(sp FileSpan) []byte {
	raw, err := json.Marshal(sp)
	if err != nil {
		panic(err)
	}
	return raw
}
