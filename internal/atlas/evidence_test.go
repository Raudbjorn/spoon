package atlas

import "testing"

func TestScanEvidence(t *testing.T) {
	got := ScanEvidence([]string{
		"tests/test-turbo-quant.c",
		"docs/TURBOQUANT_SYCL.md",
		"bench-sycl-a770.txt",
	})
	if !got.HasTests || !got.HasDocs || !got.HasBench {
		t.Fatalf("%+v", got)
	}
}
