package embed

import (
	"go/build"
	"testing"
)

func TestNativeTestsRequireExplicitTag(t *testing.T) {
	// An earlier embedder can set ONNX_PATH even when the test process started without it.
	t.Setenv(ONNXPathEnv, "discovered-runtime.so")
	for dir, file := range map[string]string{
		".":             "fastembed_integration_test.go",
		"../tui":        "embedrun_integration_test.go",
		"../../cmd/spn": "search_integration_test.go",
	} {
		for _, enabled := range []bool{false, true} {
			ctx := build.Default
			ctx.BuildTags = nil
			if enabled {
				ctx.BuildTags = []string{"fastembed_integration"}
			}
			matched, err := ctx.MatchFile(dir, file)
			if err != nil || matched != enabled {
				t.Errorf("%s with native tag %v: matched %v, err %v", file, enabled, matched, err)
			}
		}
	}
}
