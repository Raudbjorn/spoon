package cluster

import (
	"bytes"
	"context"
	"os"
	"testing"
)

func TestPipelineDisableCachePreservesNativeCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	inputs := PipelineInputs{Provider: "github", UpstreamOwner: "up", UpstreamRepo: "stream", Upstream: parentDataFixture(), Forks: []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go"}, 10), makePipelineFork("o/a2", 3, []string{"Alpha/y.go"}, 10),
	}}
	opts := PipelineOptions{Enabled: true, MinimumCandidates: 1, TopN: 10, Epsilon: 0.6, MinClusterSize: 2, Embedder: pipelineStubEmbedder{}}
	var log bytes.Buffer
	if skip, err := RunPipeline(context.Background(), opts, inputs, &log); err != nil || skip != nil {
		t.Fatalf("seed: %v %v", skip, err)
	}
	path := CachePath("github", "up", "stream")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	opts.DisableCache = true
	log.Reset()
	if skip, err := RunPipeline(context.Background(), opts, inputs, &log); err != nil || skip != nil {
		t.Fatalf("uncached: %v %v", skip, err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("related run replaced native cluster cache")
	}
	if bytes.Contains(log.Bytes(), []byte("cache hit")) {
		t.Fatalf("related run reused native cache: %s", log.String())
	}
}
