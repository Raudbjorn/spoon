package atlas

import (
	"strings"
	"testing"
)

func TestTextEquiv(t *testing.T) {
	body := `{"type":"unit","unit_id":"a","patch_preview":"same"}
{"type":"unit","unit_id":"b","patch_preview":"same"}
{"type":"unit","unit_id":"c","patch_preview":"other"}
`
	same, err := TextEquiv(strings.NewReader(body), "a", "b")
	if err != nil || same != "text_identical" {
		t.Fatal(same, err)
	}
	diff, err := TextEquiv(strings.NewReader(body), "a", "c")
	if err != nil || diff != "text_divergent" {
		t.Fatal(diff, err)
	}
}
