package embed

import (
	"fmt"
	"strings"
)

// Backend names accepted by SelectBackend (and the --embedder-backend flag).
const (
	BackendBuiltin  = "builtin"
	BackendOpenVINO = "openvino"
	BackendOVMS     = "ovms"
)

// IsSemantic reports whether the named backend produces dense semantic
// embeddings (as opposed to the lexical builtin). Semantic backends unlock
// zero-shot categories and use the tighter default cluster epsilon.
func IsSemantic(backend string) bool {
	switch strings.ToLower(backend) {
	case BackendOpenVINO, BackendOVMS:
		return true
	}
	return false
}

// SelectBackend constructs the embedder for the named backend.
//
//	"" / "builtin" / "lexical" → the zero-setup lexical embedder
//	"openvino"                 → in-process OpenVINO encoder (cfg required)
//	"ovms"                     → HTTP client for a local OpenVINO Model Server
//
// It returns the embedder, its cache-identity string (used to key cluster
// caches), and a close func (no-op for the builtin and ovms backends).
// Errors are fail-fast: an openvino backend that cannot load its model, or
// an ovms backend whose server is unreachable, must abort the run rather
// than silently fall back, so a misconfigured setup is never mistaken for
// lexical clustering. (Auto-detection of a running OVMS happens earlier, in
// config resolution — by the time a name reaches here it is a commitment.)
func SelectBackend(backend string, cfg OpenVINOConfig, ovmsCfg OVMSConfig) (Embedder, string, func(), error) {
	switch strings.ToLower(backend) {
	case "", BackendBuiltin, "lexical":
		return LocalEmbedder{}, BuiltinModelName, func() {}, nil
	case BackendOpenVINO:
		e, err := NewOpenVINOEmbedder(cfg)
		if err != nil {
			return nil, "", nil, err
		}
		return e, cfg.EmbedderID(), e.Close, nil
	case BackendOVMS:
		e, err := NewOVMSEmbedder(ovmsCfg)
		if err != nil {
			return nil, "", nil, err
		}
		return e, ovmsCfg.EmbedderID(), func() {}, nil
	default:
		return nil, "", nil, fmt.Errorf("unknown embedder backend %q (want %q, %q, or %q)", backend, BackendBuiltin, BackendOpenVINO, BackendOVMS)
	}
}
