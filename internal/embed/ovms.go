package embed

// HTTP embedding backend for a local OpenVINO Model Server (OVMS) instance.
// Unlike the in-process openvino backend this needs no build tag and no
// model files on disk: it POSTs to OVMS's OpenAI-compatible /v3/embeddings
// endpoint and lets the server own tokenization, pooling, and normalization.
// Deployment facts (ports, endpoints, failure modes) are recorded in
// docs/ovms-backend.md and were verified against the live service.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Defaults matching the local OVMS deployment (systemd service `ovms`,
// REST on 8978; see docs/ovms-backend.md).
const (
	DefaultOVMSBaseURL = "http://127.0.0.1:8978"
	DefaultOVMSModel   = "nomic-ai/nomic-embed-text-v1.5"

	defaultOVMSMaxBatch = 32
	// Covers GPU kernel JIT on a model's first inference after a service
	// restart (60-180 s on Intel Arc); warm requests return in milliseconds.
	defaultOVMSTimeout = 180 * time.Second
	ovmsProbeTimeout   = 2 * time.Second
	ovmsErrBodyLimit   = 4096
)

// OVMSConfig configures the ovms backend. Zero values mean "use the default".
type OVMSConfig struct {
	// BaseURL is the OVMS REST root, e.g. "http://127.0.0.1:8978".
	BaseURL string
	// Model is the served model name as registered in the OVMS config,
	// e.g. "nomic-ai/nomic-embed-text-v1.5".
	Model string
	// MaxBatch caps the texts sent per /v3/embeddings request.
	MaxBatch int
	// Timeout bounds each HTTP request.
	Timeout time.Duration
	// HTTPClient overrides the HTTP client (tests). Timeout is applied per
	// request via context, not on the client.
	HTTPClient *http.Client
}

func (c OVMSConfig) withDefaults() OVMSConfig {
	if c.BaseURL == "" {
		c.BaseURL = DefaultOVMSBaseURL
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	if c.Model == "" {
		c.Model = DefaultOVMSModel
	}
	if c.MaxBatch <= 0 {
		c.MaxBatch = defaultOVMSMaxBatch
	}
	if c.Timeout <= 0 {
		c.Timeout = defaultOVMSTimeout
	}
	return c
}

// EmbedderID is the cache-identity string for cluster caches. Vectors depend
// on the served model (pooling/normalization are server-side properties of
// that deployment), so the model name keys the cache.
func (c OVMSConfig) EmbedderID() string {
	return "ovms:" + c.withDefaults().Model
}

// OVMSEmbedder implements Embedder against an OVMS /v3/embeddings endpoint.
// Safe for concurrent use; requests from concurrent callers are independent
// HTTP calls and OVMS queues them server-side.
type OVMSEmbedder struct {
	cfg    OVMSConfig
	client *http.Client
	dim    int
}

// DetectOVMS reports whether an OVMS instance answers ready at the
// configured base URL. Used to auto-select the ovms backend when no embedder
// is configured anywhere; kept cheap (2 s ceiling, instant on
// connection-refused) so the no-server path stays effectively zero-cost.
func DetectOVMS(cfg OVMSConfig) bool {
	cfg = cfg.withDefaults()
	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	ctx, cancel := context.WithTimeout(context.Background(), ovmsProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.BaseURL+"/v2/health/ready", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// NewOVMSEmbedder probes the server and embeds one short text to learn the
// vector width and prove the model actually serves. Fail-fast like the
// openvino backend: an ovms backend that cannot embed must abort the run
// rather than silently fall back to lexical clustering.
func NewOVMSEmbedder(cfg OVMSConfig) (*OVMSEmbedder, error) {
	cfg = cfg.withDefaults()
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{}
	}
	e := &OVMSEmbedder{cfg: cfg, client: client}
	if !DetectOVMS(cfg) {
		return nil, fmt.Errorf("ovms not ready at %s (GET /v2/health/ready); is the ovms service running? (systemctl status ovms)", cfg.BaseURL)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()
	probe, err := e.request(ctx, []string{"spoon ovms backend probe"})
	if err != nil {
		return nil, fmt.Errorf("ovms probe embedding via %s model %q: %w", cfg.BaseURL, cfg.Model, err)
	}
	if len(probe) != 1 || len(probe[0]) == 0 {
		return nil, fmt.Errorf("ovms probe embedding via %s model %q: empty response", cfg.BaseURL, cfg.Model)
	}
	e.dim = len(probe[0])
	return e, nil
}

// Dim implements Embedder.
func (e *OVMSEmbedder) Dim() int { return e.dim }

// Embed implements Embedder. Blank texts become zero vectors locally
// (matching LocalEmbedder semantics) and are never sent to the server.
func (e *OVMSEmbedder) Embed(ctx context.Context, texts []string) ([]Vector, error) {
	out := make([]Vector, len(texts))
	pending := make([]string, 0, len(texts))
	slots := make([]int, 0, len(texts))
	for i, t := range texts {
		if strings.TrimSpace(t) == "" {
			out[i] = make(Vector, e.dim)
			continue
		}
		pending = append(pending, t)
		slots = append(slots, i)
	}
	for start := 0; start < len(pending); start += e.cfg.MaxBatch {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := start + e.cfg.MaxBatch
		if end > len(pending) {
			end = len(pending)
		}
		reqCtx, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
		vecs, err := e.request(reqCtx, pending[start:end])
		cancel()
		if err != nil {
			return nil, err
		}
		for j, v := range vecs {
			if len(v) != e.dim {
				return nil, fmt.Errorf("ovms model %q returned a %d-dim vector, expected %d", e.cfg.Model, len(v), e.dim)
			}
			out[slots[start+j]] = v
		}
	}
	return out, nil
}

type ovmsEmbeddingsRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type ovmsEmbeddingsResponse struct {
	Data []struct {
		Embedding Vector `json:"embedding"`
		Index     int    `json:"index"`
	} `json:"data"`
}

// request POSTs one batch and returns the vectors in input order.
func (e *OVMSEmbedder) request(ctx context.Context, texts []string) ([]Vector, error) {
	body, err := json.Marshal(ovmsEmbeddingsRequest{Model: e.cfg.Model, Input: texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.cfg.BaseURL+"/v3/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ovms embeddings request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, ovmsErrBodyLimit))
		msg := strings.TrimSpace(string(raw))
		// Known deployment failure mode: a GPU exec-queue reset wedges the
		// server's GPU context — /v2/health/ready stays 200 while
		// /v3/embeddings returns 400 RET_CHECK. The ovms watchdog timer
		// restarts the service within ~2 minutes.
		if resp.StatusCode == http.StatusBadRequest && strings.Contains(msg, "RET_CHECK") {
			return nil, fmt.Errorf("ovms embeddings HTTP 400 (%s): likely a wedged GPU context; wait for the ovms watchdog or run 'systemctl restart ovms'", msg)
		}
		return nil, fmt.Errorf("ovms embeddings HTTP %d: %s", resp.StatusCode, msg)
	}
	var parsed ovmsEmbeddingsResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("ovms embeddings response: %w", err)
	}
	if len(parsed.Data) != len(texts) {
		return nil, fmt.Errorf("ovms embeddings returned %d vectors for %d inputs", len(parsed.Data), len(texts))
	}
	sort.Slice(parsed.Data, func(i, j int) bool { return parsed.Data[i].Index < parsed.Data[j].Index })
	out := make([]Vector, len(parsed.Data))
	for i, d := range parsed.Data {
		out[i] = d.Embedding
	}
	return out, nil
}
