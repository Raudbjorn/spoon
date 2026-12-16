package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	gh "github.com/svnbjrn/spoon/internal/github"
	"github.com/svnbjrn/spoon/internal/threadsops"
)

func TestRateLimitTrailer(t *testing.T) {
	reset := time.Date(2035, 1, 1, 13, 0, 0, 0, time.FixedZone("fixture", 3600))
	observed := map[string]gh.RateLimit{"search": {Limit: 30, Remaining: 9, Reset: reset}, "core": {Limit: 60, Remaining: 0, Reset: reset}}
	var errOut bytes.Buffer
	emitRateLimitTrailer(&errOut, 1, observed)
	emitRateLimitTrailer(&errOut, 0, nil)
	if errOut.Len() != 0 {
		t.Fatalf("unexpected trailer: %s", errOut.String())
	}
	emitRateLimitTrailer(&errOut, 0, observed)
	want := `{"rate_limit":{"limit":60,"remaining":0,"reset":"2035-01-01T12:00:00Z","resource":"core"}}
{"rate_limit":{"limit":30,"remaining":9,"reset":"2035-01-01T12:00:00Z","resource":"search"}}
`
	if errOut.String() != want {
		t.Fatalf("trailer %q, want %q", errOut.String(), want)
	}
}

func TestRateLimitTrailerOnSuccessfulGitHubCommand(t *testing.T) {
	isolateSpoonRun(t)
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/repos/o/r/pulls" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		w.Header().Set("X-RateLimit-Resource", "core")
		w.Header().Set("X-RateLimit-Limit", "60")
		w.Header().Set("X-RateLimit-Remaining", "59")
		w.Header().Set("X-RateLimit-Reset", "2051222400")
		if requests.Add(1) == 1 {
			_, _ = w.Write([]byte("[]"))
			return
		}
		_, _ = w.Write([]byte("invalid"))
	}))
	defer server.Close()
	host := server.Listener.Addr().String()
	t.Setenv("GH_HOST", host)
	t.Setenv("GH_ENTERPRISE_TOKEN", "fixture")
	// The client clones the transport at construction. Trust only the loopback fixture.
	prior := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	client, err := gh.NewClient()
	http.DefaultTransport = prior
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if client.Host() != host {
		t.Fatalf("expected fixture host, got %q", client.Host())
	}
	previous := apiFactory
	defer func() { apiFactory = previous }()
	apiFactory = func() (threadsops.API, *agentio.Error) { return client, nil }
	for _, success := range []bool{true, false} {
		var out, diag bytes.Buffer
		code := runThreadsWith([]string{"list-prs", "o/r"}, &out, &diag)
		if (code == 0) != success || strings.Contains(diag.String(), `"rate_limit":`) != success || (success && out.String() != "[]\n") {
			t.Fatalf("success=%t, exit=%d, stdout=%q, stderr=%q", success, code, out.String(), diag.String())
		}
	}
	if requests.Load() != 2 {
		t.Fatalf("expected one request per command, got %d", requests.Load())
	}
}
