package atlas

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"unicode/utf8"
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

// RecordedBlob returns a recorded blob SHA, or nil ("not recorded") when sha is empty.
func RecordedBlob(sha string) *BlobSHA {
	if sha == "" {
		return nil
	}
	return &BlobSHA{SHA: sha}
}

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
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		*b = BlobSHA{Null: true}
		return nil
	}
	var sha string
	if err := json.Unmarshal(trimmed, &sha); err != nil {
		return err
	}
	if sha == "" {
		return errors.New("atlas: recorded blob sha is empty")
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

// UnmarshalJSON preserves the tri-state semantics of *BlobSHA fields: an
// omitted key decodes to nil ("not recorded"), whereas an explicit JSON null
// decodes to AbsentBlob() ("absent on that side").
func (f *FileOp) UnmarshalJSON(raw []byte) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	var wire struct {
		Op          string          `json:"op"`
		BasePath    string          `json:"base_path,omitempty"`
		HeadPath    string          `json:"head_path,omitempty"`
		BaseBlobSHA json.RawMessage `json:"base_blob_sha,omitempty"`
		HeadBlobSHA json.RawMessage `json:"head_blob_sha,omitempty"`
		FileMode    *string         `json:"file_mode,omitempty"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return err
	}
	baseBlob, err := decodeOptionalBlobSHA(wire.BaseBlobSHA)
	if err != nil {
		return err
	}
	headBlob, err := decodeOptionalBlobSHA(wire.HeadBlobSHA)
	if err != nil {
		return err
	}
	*f = FileOp{
		Op:          wire.Op,
		BasePath:    wire.BasePath,
		HeadPath:    wire.HeadPath,
		BaseBlobSHA: baseBlob,
		HeadBlobSHA: headBlob,
		FileMode:    wire.FileMode,
	}
	return nil
}

func decodeOptionalBlobSHA(raw json.RawMessage) (*BlobSHA, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var b BlobSHA
	if err := b.UnmarshalJSON(raw); err != nil {
		return nil, err
	}
	return &b, nil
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
	CommitSHAs        []string     `json:"commit_shas,omitzero"`
	Classification    string       `json:"classification,omitempty"`
	Granularity       string       `json:"granularity,omitempty"`
	SliceContainment  string       `json:"slice_containment,omitempty"`
	SharedGlueHunks   []string     `json:"shared_glue_hunks,omitzero"`
	UpstreamAnchors   []Anchor     `json:"upstream_anchors,omitzero"`
	NewExportsOrFlags []string     `json:"new_exports_or_flags,omitzero"`
	FileSpans         []FileSpan   `json:"file_spans,omitzero"`
	FileOps           []FileOp     `json:"file_ops,omitzero"`
	HasTests          *bool        `json:"has_tests,omitempty"`
	DepDelta          []string     `json:"dep_delta,omitzero"`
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
	NeedsReview            *bool    `json:"needs_review,omitempty"`
}

func (c CandidateFeature) MarshalJSON() ([]byte, error) {
	type alias CandidateFeature
	a := alias(c)
	if a.UnitIDs == nil {
		a.UnitIDs = []string{}
	}
	return encodeCanonicalJSON(a)
}

type CompositeFeature struct {
	ID           string       `json:"id"`
	MemberIDs    []string     `json:"member_ids"`
	Module       string       `json:"module,omitempty"`
	Adjacency    string       `json:"adjacency,omitempty"`
	ReplayStatus ReplayStatus `json:"replay_status,omitempty"`
	MDGCoupled   *bool        `json:"mdg_coupled,omitempty"`
}

func (c CompositeFeature) MarshalJSON() ([]byte, error) {
	type alias CompositeFeature
	a := alias(c)
	if a.MemberIDs == nil {
		a.MemberIDs = []string{}
	}
	return encodeCanonicalJSON(a)
}

type MissingExtensionPoint struct {
	Path            string       `json:"path"`
	Symbol          string       `json:"symbol"`
	UnitIDs         []string     `json:"unit_ids"`
	DivergentIntent *bool        `json:"divergent_intent,omitempty"`
	ReplayStatus    ReplayStatus `json:"replay_status,omitempty"`
}

func (m MissingExtensionPoint) MarshalJSON() ([]byte, error) {
	type alias MissingExtensionPoint
	a := alias(m)
	if a.UnitIDs == nil {
		a.UnitIDs = []string{}
	}
	return encodeCanonicalJSON(a)
}

// Document is the opt-in atlas.v1 payload. Nil slices are not computed.
// An empty non-nil slice was computed and found nothing. Gap field names stay
// camelCase because v0 already emits atlas.Gap.
type Document struct {
	SchemaVersion string                   `json:"schema_version"`
	Complete      bool                     `json:"complete"`
	Unknown       []Gap                    `json:"unknown,omitzero"`
	Units         *[]ChangeUnit            `json:"units,omitempty"`
	Candidates    *[]CandidateFeature      `json:"candidates,omitempty"`
	Composites    *[]CompositeFeature      `json:"composites,omitempty"`
	Hotspots      *[]MissingExtensionPoint `json:"missing_extension_points,omitempty"`
}

// NewDocument constructs an atlas.v1 document. Complete starts false because
// no sections have been populated yet; MarshalJSON derives complete from
// IsComplete.
func NewDocument(unknown []Gap) Document {
	return Document{SchemaVersion: SchemaVersion, Unknown: unknown}
}

// IsComplete reports whether every required atlas.v1 section has been computed
// and no gaps were recorded in Unknown.
func (d Document) IsComplete() bool {
	return len(d.Unknown) == 0 &&
		d.Units != nil &&
		d.Candidates != nil &&
		d.Composites != nil &&
		d.Hotspots != nil
}

// AddGap records a coverage gap and marks the document incomplete.
func (d *Document) AddGap(g Gap) {
	d.Unknown = append(d.Unknown, g)
	d.Complete = false
}

// MarshalJSON derives complete from IsComplete and normalizes non-nil pointers
// to nil slices so computed-empty sections serialize as [] rather than null.
func (d Document) MarshalJSON() ([]byte, error) {
	type alias Document
	a := alias(d)
	a.Complete = d.IsComplete()
	a.Units = nonNilSlicePtr(d.Units)
	a.Candidates = nonNilSlicePtr(d.Candidates)
	a.Composites = nonNilSlicePtr(d.Composites)
	a.Hotspots = nonNilSlicePtr(d.Hotspots)
	return encodeCanonicalJSON(a)
}

func nonNilSlicePtr[T any](p *[]T) *[]T {
	if p == nil || *p != nil {
		return p
	}
	empty := []T{}
	return &empty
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

// UnitID is the lowercase hex SHA-256 of one canonical JSON line encoded with
// SetEscapeHTML(false) and a trailing newline: slicer_version, fork_id,
// merge_base_sha, head_sha, then file_ops and file_spans each marshaled once
// with SetEscapeHTML(false) and sorted by raw UTF-8 byte order. Nil and empty
// slices hash the same. Invalid UTF-8 or invalid BlobSHA returns an error.
func UnitID(in IDInput) (string, error) {
	if err := validateIDInputUTF8(in); err != nil {
		return "", err
	}
	opKeys := make([]json.RawMessage, len(in.FileOps))
	for i, op := range in.FileOps {
		raw, err := encodeCanonicalJSON(op)
		if err != nil {
			return "", err
		}
		opKeys[i] = raw
	}
	slices.SortFunc(opKeys, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })

	spanKeys := make([]json.RawMessage, len(in.Spans))
	for i, sp := range in.Spans {
		raw, err := encodeCanonicalJSON(sp)
		if err != nil {
			return "", err
		}
		spanKeys[i] = raw
	}
	slices.SortFunc(spanKeys, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(idBody{in.SlicerVersion, in.ForkID, in.MergeBaseSHA, in.HeadSHA, opKeys, spanKeys}); err != nil {
		return "", err
	}
	sum := sha256.Sum256(buf.Bytes())
	return hex.EncodeToString(sum[:]), nil
}

type idBody struct {
	SlicerVersion string            `json:"slicer_version"`
	ForkID        string            `json:"fork_id"`
	MergeBaseSHA  string            `json:"merge_base_sha"`
	HeadSHA       string            `json:"head_sha"`
	FileOps       []json.RawMessage `json:"file_ops"`
	FileSpans     []json.RawMessage `json:"file_spans"`
}

func encodeCanonicalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func validateIDInputUTF8(in IDInput) error {
	for _, s := range []string{in.SlicerVersion, in.ForkID, in.MergeBaseSHA, in.HeadSHA} {
		if !utf8.ValidString(s) {
			return errors.New("atlas: unit_id input contains invalid UTF-8")
		}
	}
	for _, op := range in.FileOps {
		for _, s := range []string{op.Op, op.BasePath, op.HeadPath} {
			if !utf8.ValidString(s) {
				return errors.New("atlas: unit_id input contains invalid UTF-8")
			}
		}
		if op.BaseBlobSHA != nil && !utf8.ValidString(op.BaseBlobSHA.SHA) {
			return errors.New("atlas: unit_id input contains invalid UTF-8")
		}
		if op.HeadBlobSHA != nil && !utf8.ValidString(op.HeadBlobSHA.SHA) {
			return errors.New("atlas: unit_id input contains invalid UTF-8")
		}
		if op.FileMode != nil && !utf8.ValidString(*op.FileMode) {
			return errors.New("atlas: unit_id input contains invalid UTF-8")
		}
	}
	for _, sp := range in.Spans {
		if !utf8.ValidString(sp.Path) {
			return errors.New("atlas: unit_id input contains invalid UTF-8")
		}
	}
	return nil
}
