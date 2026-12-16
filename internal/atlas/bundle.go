package atlas

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// MergeBundle is a synthetic fork-tip pair. It is not a mrgr CorpusRecordV2.
type MergeBundle struct {
	SchemaVersion    string       `json:"schema_version"`
	Source           string       `json:"source"`
	UpstreamHead     string       `json:"upstream_head"`
	ForkHead         string       `json:"fork_head"`
	MergeBases       []string     `json:"merge_bases"`
	BaseTopology     string       `json:"base_topology"`
	ReplayStatus     ReplayStatus `json:"replay_status"`
	ConflictStyle    string       `json:"conflict_style,omitempty"`
	FileOps          []FileOp     `json:"file_ops,omitempty"`
	SliceContainment string       `json:"slice_containment,omitempty"`
}

// WriteBundle returns canonical JSON and its sha256. Same inputs, same digest.
// Source text is not stored.
func WriteBundle(b MergeBundle) ([]byte, string, error) {
	if b.SchemaVersion == "" {
		b.SchemaVersion = BundleSchemaVersion
	}
	if b.Source == "" {
		b.Source = "spoon"
	}
	if b.MergeBases == nil {
		b.MergeBases = []string{}
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}
