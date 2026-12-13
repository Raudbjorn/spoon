package embed

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeOVMS is a minimal stand-in for OVMS's /v2/health/ready and
// /v3/embeddings endpoints. dim controls the returned vector width; if
// shuffleIndex is set, vectors come back out of order with index fields so
// the reorder path is exercised.
type fakeOVMS struct {
	dim          int
	ready        bool
	shuffleIndex bool
	failOnce     bool
	failCode     int
	failBody     string
	lastInput    []string
	calls        int
}

func (f *fakeOVMS) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if f.ready {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	mux.HandleFunc("/v3/embeddings", func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		if f.failOnce {
			f.failOnce = false
			code := f.failCode
			if code == 0 {
				code = http.StatusBadRequest
			}
			w.WriteHeader(code)
			_, _ = w.Write([]byte(f.failBody))
			return
		}
		var req ovmsEmbeddingsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.lastInput = req.Input
		type item struct {
			Object    string `json:"object"`
			Embedding Vector `json:"embedding"`
			Index     int    `json:"index"`
		}
		data := make([]item, len(req.Input))
		for i := range req.Input {
			v := make(Vector, f.dim)
			// Deterministic, input-position-dependent values so an ordering
			// mistake in the backend shows up as a wrong vector.
			for d := 0; d < f.dim; d++ {
				v[d] = float32(i*100 + d)
			}
			// The index field always reports the true input position; only
			// the array slot is shuffled, exercising the reorder path.
			slot := i
			if f.shuffleIndex {
				slot = len(req.Input) - 1 - i
			}
			data[slot] = item{Object: "embedding", Embedding: v, Index: i}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
	})
	return mux
}

func newFakeOVMS(t *testing.T, f *fakeOVMS) (*httptest.Server, OVMSConfig) {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	return srv, OVMSConfig{BaseURL: srv.URL, Model: "test-model", HTTPClient: srv.Client()}
}

func TestDetectOVMS(t *testing.T) {
	_, cfg := newFakeOVMS(t, &fakeOVMS{dim: 4, ready: true})
	if !DetectOVMS(cfg) {
		t.Fatalf("DetectOVMS = false for a ready server")
	}

	_, cfgDown := newFakeOVMS(t, &fakeOVMS{dim: 4, ready: false})
	if DetectOVMS(cfgDown) {
		t.Fatalf("DetectOVMS = true for an unready server")
	}

	// A refused connection must be a fast false, not a hang or panic.
	if DetectOVMS(OVMSConfig{BaseURL: "http://127.0.0.1:1"}) {
		t.Fatalf("DetectOVMS = true for an unreachable server")
	}
}

func TestNewOVMSEmbedderLearnsDim(t *testing.T) {
	_, cfg := newFakeOVMS(t, &fakeOVMS{dim: 7, ready: true})
	e, err := NewOVMSEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if e.Dim() != 7 {
		t.Fatalf("Dim() = %d, want 7", e.Dim())
	}
}

func TestNewOVMSEmbedderNotReady(t *testing.T) {
	_, cfg := newFakeOVMS(t, &fakeOVMS{dim: 7, ready: false})
	if _, err := NewOVMSEmbedder(cfg); err == nil {
		t.Fatalf("expected error for unready server")
	}
}

func TestOVMSEmbedReordersByIndex(t *testing.T) {
	_, cfg := newFakeOVMS(t, &fakeOVMS{dim: 3, ready: true, shuffleIndex: true})
	e, err := NewOVMSEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	vecs, err := e.Embed(context.Background(), []string{"a", "b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	// Server encodes value = inputPos*100 + d; correct reordering restores
	// input position regardless of the shuffled index field.
	for pos, v := range vecs {
		if v[0] != float32(pos*100) {
			t.Fatalf("vec[%d][0] = %v, want %v (reorder by index failed)", pos, v[0], float32(pos*100))
		}
	}
}

func TestOVMSEmbedBlankTextsAreZeroVectors(t *testing.T) {
	f := &fakeOVMS{dim: 5, ready: true}
	_, cfg := newFakeOVMS(t, f)
	e, err := NewOVMSEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	f.lastInput = nil
	vecs, err := e.Embed(context.Background(), []string{"real", "", "   ", "also real"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 4 {
		t.Fatalf("got %d vecs, want 4", len(vecs))
	}
	// Blank inputs never reach the server.
	for _, in := range f.lastInput {
		if strings.TrimSpace(in) == "" {
			t.Fatalf("blank input %q was sent to the server", in)
		}
	}
	if len(f.lastInput) != 2 {
		t.Fatalf("server saw %d inputs, want 2 (blanks filtered)", len(f.lastInput))
	}
	// Blank slots are zero vectors of the right width.
	for _, i := range []int{1, 2} {
		if len(vecs[i]) != 5 {
			t.Fatalf("blank vec[%d] dim = %d, want 5", i, len(vecs[i]))
		}
		for _, x := range vecs[i] {
			if x != 0 {
				t.Fatalf("blank vec[%d] not zero: %v", i, vecs[i])
			}
		}
	}
}

func TestOVMSEmbedBatches(t *testing.T) {
	f := &fakeOVMS{dim: 2, ready: true}
	_, cfg := newFakeOVMS(t, f)
	cfg.MaxBatch = 2
	e, err := NewOVMSEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	callsBefore := f.calls
	texts := []string{"a", "b", "c", "d", "e"}
	vecs, err := e.Embed(context.Background(), texts)
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 5 {
		t.Fatalf("got %d vecs, want 5", len(vecs))
	}
	// 5 texts at MaxBatch 2 → 3 requests.
	if got := f.calls - callsBefore; got != 3 {
		t.Fatalf("made %d embedding requests, want 3", got)
	}
}

func TestOVMSWedgedGPUErrorIsActionable(t *testing.T) {
	f := &fakeOVMS{dim: 2, ready: true}
	_, cfg := newFakeOVMS(t, f)
	e, err := NewOVMSEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	f.failOnce = true
	f.failCode = http.StatusBadRequest
	f.failBody = "RET_CHECK failure at embeddings_calculator_ov.cc:384"
	_, err = e.Embed(context.Background(), []string{"x"})
	if err == nil {
		t.Fatalf("expected error on RET_CHECK 400")
	}
	if !strings.Contains(err.Error(), "restart ovms") {
		t.Fatalf("error not actionable for a wedged GPU context: %v", err)
	}
}

func TestOVMSConfigDefaults(t *testing.T) {
	c := OVMSConfig{}.withDefaults()
	if c.BaseURL != DefaultOVMSBaseURL {
		t.Fatalf("BaseURL default = %q", c.BaseURL)
	}
	if c.Model != DefaultOVMSModel {
		t.Fatalf("Model default = %q", c.Model)
	}
	if c.MaxBatch <= 0 || c.Timeout <= 0 {
		t.Fatalf("MaxBatch/Timeout not defaulted: %+v", c)
	}
	if got := (OVMSConfig{}).EmbedderID(); got != "ovms:"+DefaultOVMSModel {
		t.Fatalf("EmbedderID = %q", got)
	}
}

func TestIsSemantic(t *testing.T) {
	for _, b := range []string{BackendOpenVINO, BackendOVMS, "OVMS"} {
		if !IsSemantic(b) {
			t.Fatalf("IsSemantic(%q) = false, want true", b)
		}
	}
	for _, b := range []string{"", BackendBuiltin, "lexical", "nonsense"} {
		if IsSemantic(b) {
			t.Fatalf("IsSemantic(%q) = true, want false", b)
		}
	}
}

func TestSelectBackendOVMS(t *testing.T) {
	_, cfg := newFakeOVMS(t, &fakeOVMS{dim: 6, ready: true})
	e, id, closeFn, err := SelectBackend(BackendOVMS, OpenVINOConfig{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	if e.Dim() != 6 {
		t.Fatalf("Dim() = %d, want 6", e.Dim())
	}
	if id != "ovms:test-model" {
		t.Fatalf("EmbedderID = %q", id)
	}
}
