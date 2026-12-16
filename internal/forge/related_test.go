package forge

import (
	"encoding/json"
	"testing"
	"time"
)

func TestRelatedImportedBranchDatesAndJSON(t *testing.T) {
	now := time.Now()
	row := T1Data{CreatedAt: now, Branches: []BranchRef{{Name: "old-work", CommittedDate: now.Add(-365 * 24 * time.Hour)}}, Relationship: &RelationshipEvidence{Kind: "shared_ancestry", CommonAncestorSHA: "abc", UpstreamRepo: "up/root", CandidateRepo: "other/import"}}
	if got := PostForkBranches(row); len(got) != 1 {
		t.Fatal("imported work removed")
	}
	data, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	var restored T1Data
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if !restored.IsRelated() || restored.Relationship.CommonAncestorSHA != "abc" {
		t.Fatalf("lost evidence: %+v", restored)
	}
	row.Relationship = nil
	if len(PostForkBranches(row)) != 0 {
		t.Fatal("native branch policy changed")
	}
}
