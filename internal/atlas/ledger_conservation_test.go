package atlas

import (
	"bytes"
	"strings"
	"testing"
)

// A cluster that produced no units must still account for every fork it
// represents, so fork conservation holds in the emitted ledger.
func TestLedgerAccountsUnitlessClusters(t *testing.T) {
	sliceOnly := Cluster{
		HeadSHA: "1111111111111111111111111111111111111111",
		Forks:   []string{"o/a", "o/b"},
		Gaps: []Gap{
			{SourceFork: "o/a", HeadSHA: "1111111111111111111111111111111111111111", Stage: "slice", Reason: "missing patch"},
			{SourceFork: "o/b", HeadSHA: "1111111111111111111111111111111111111111", Stage: "slice", Reason: "missing patch"},
		},
	}
	var buf bytes.Buffer
	if err := WriteLedger(&buf, LedgerMeta{TargetRepo: "up/r"}, []Cluster{sliceOnly}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `"type":"fork_disposition"`) {
		t.Fatalf("no disposition emitted:\n%s", out)
	}
	problems, err := ValidateLedger(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("conservation violated: %v", problems)
	}
}
