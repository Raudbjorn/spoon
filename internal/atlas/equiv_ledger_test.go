package atlas

import (
	"strings"
	"testing"
)

func TestEquivLedger(t *testing.T) {
	body := `{"type":"unit","unit_id":"a","numeric_outputs":[1,2]}
{"type":"unit","unit_id":"b","numeric_outputs":[1.0001,2]}
`
	got, err := EquivLedger(strings.NewReader(body), "a", "b", .001, 0)
	if err != nil || got != "fp_epsilon_equivalent" {
		t.Fatal(got, err)
	}
}
