package atlas

import (
	"strings"
	"testing"
)

func TestValidateLedger(t *testing.T) {
	good := `{"type":"meta","census":{"forks_discovered":3}}
{"type":"fork_disposition","source_fork":"o/a","reason":"behind_only"}
{"type":"fork_cluster","cluster_id":"cl_1","fork_count":1}
{"type":"unit","unit_id":"u1","cluster_id":"cl_1","head_sha":"0123456789012345678901234567890123456789","file_ops":[{"path":"a","op":"modify"}],"file_spans":[{"path":"a"}],"patch_oid":"sha256:x"}
{"type":"gap","source_fork":"o/b","stage":"discover","reason":"fork_inaccessible"}
`
	problems, err := ValidateLedger(strings.NewReader(good))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("clean stream reported %v", problems)
	}

	bad := `{"type":"meta","census":{"forks_discovered":5}}
{"type":"unit","unit_id":"u1","cluster_id":"cl_missing","head_sha":"short","file_ops":[],"file_spans":[]}
{"type":"gap","source_fork":"","stage":"","reason":"comparison unavailable"}
`
	problems, err = ValidateLedger(strings.NewReader(bad))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) < 4 {
		t.Fatalf("expected several violations, got %v", problems)
	}
}
