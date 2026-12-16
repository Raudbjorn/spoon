package atlas

import (
	"strings"
	"testing"
)

func TestSearchFindsPath(t *testing.T) {
	body := `{"type":"meta","schema_version":"atlas.v2"}
{"type":"unit","unit_id":"u1","source_fork":"o/f","file_ops":[{"path":"ggml/src/ggml-sycl/turbo-quant.hpp","op":"add"}],"touched_symbols":["fwht_inplace_sg16"]}
{"type":"unit","unit_id":"u2","source_fork":"o/g","file_ops":[{"path":"src/llama-kv-cache.cpp","op":"modify"}]}
`
	got, err := Search(strings.NewReader(body), "sycl")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].UnitID != "u1" || got[0].Symbol != "fwht_inplace_sg16" {
		t.Fatalf("%+v", got)
	}
}
