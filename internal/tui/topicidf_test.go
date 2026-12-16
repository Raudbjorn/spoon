package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/heat"
)

func TestTopicIDFRescore(t *testing.T) {
	for _, tc := range []struct {
		corpus heat.TopicIDF
		want   bool
	}{
		{nil, false}, {heat.TopicIDF{"fork-fixture": 4}, true},
	} {
		now := time.Now().UTC()
		m := Model{parent: &forge.ParentData{PushedAt: now.Add(-time.Hour), Topics: []string{"parent-fixture"}}}.WithTopicIDF(tc.corpus)
		for range 2 {
			m.scoreForks([]forge.T1Data{{ID: "fork/r", PushedAt: now, Topics: []string{"fork-fixture"}}})
			if slices.Contains(m.forks[0].Heat.Penalties, "topic_tag") {
				t.Fatal("topic penalty without evidence of ahead work")
			}
			m.forks[0].T2 = &forge.T2Data{Performed: true, AheadCount: 1}
			m.recomputeT2Score(0)
			if got := slices.Contains(m.forks[0].Heat.Penalties, "topic_tag"); got != tc.want {
				t.Fatalf("topic penalty present=%t, want %t", got, tc.want)
			}
		}
	}
}
