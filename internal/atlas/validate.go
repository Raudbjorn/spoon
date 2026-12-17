package atlas

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

// ValidateLedger checks the machine-checkable contract invariants of an
// atlas.v2 stream. It returns sorted human-readable violations.
func ValidateLedger(r io.Reader) ([]string, error) {
	var problems []string
	clusters := map[string]bool{}
	units := map[string]map[string]any{}
	candidates := map[string]bool{}
	discovered := -1
	dispositions := 0
	forkSum := 0
	acquireGaps := 0
	acquireForks := map[string]bool{}
	seenUnit := map[string]bool{}

	type pending struct {
		kind string
		id   string
		rec  map[string]any
	}
	var compositeChecks []pending
	var candidateChecks []pending
	var unitChecks []pending

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			return nil, err
		}
		switch rec["type"] {
		case "meta":
			if census, ok := rec["census"].(map[string]any); ok {
				field := "forks_discovered"
				if _, ok := census["forks_acquired"]; ok {
					field = "forks_acquired"
				}
				if v, ok := census[field].(float64); ok {
					discovered = int(v)
				}
			}
		case "fork_disposition":
			dispositions++
		case "fork_cluster":
			id, _ := rec["cluster_id"].(string)
			clusters[id] = true
			if n, ok := rec["fork_count"].(float64); ok {
				forkSum += int(n)
			}
		case "unit":
			id, _ := rec["unit_id"].(string)
			cluster, _ := rec["cluster_id"].(string)
			key := cluster + "\x00" + id
			if seenUnit[key] {
				problems = append(problems, fmt.Sprintf("duplicate (cluster_id, unit_id): %s %s", cluster, id))
			}
			seenUnit[key] = true
			units[id] = rec
			unitChecks = append(unitChecks, pending{kind: "unit", id: id, rec: rec})
		case "candidate":
			id, _ := rec["candidate_id"].(string)
			candidates[id] = true
			candidateChecks = append(candidateChecks, pending{kind: "candidate", id: id, rec: rec})
		case "composite":
			id, _ := rec["composite_id"].(string)
			compositeChecks = append(compositeChecks, pending{kind: "composite", id: id, rec: rec})
		case "gap":
			stage, _ := rec["stage"].(string)
			switch stage {
			case "discover", "git_fetch", "git_merge_base":
				if src, _ := rec["source_fork"].(string); src != "" && !acquireForks[src] {
					acquireForks[src] = true
					acquireGaps++
				}
			}
			source, _ := rec["source_fork"].(string)
			reason, _ := rec["reason"].(string)
			if source == "" || stage == "" {
				problems = append(problems, fmt.Sprintf("gap missing source_fork or stage: %v", rec))
			}
			if reason == "" || reason == "comparison unavailable" {
				problems = append(problems, fmt.Sprintf("gap has untyped reason %q", reason))
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	for _, p := range unitChecks {
		rec := p.rec
		cluster, _ := rec["cluster_id"].(string)
		if cluster != "" && !clusters[cluster] {
			problems = append(problems, fmt.Sprintf("unit %s references unknown cluster %s", p.id, cluster))
		}
		ops, _ := rec["file_ops"].([]any)
		spans, _ := rec["file_spans"].([]any)
		head, _ := rec["head_sha"].(string)
		oid, _ := rec["patch_oid"].(string)
		if len(ops) == 0 {
			problems = append(problems, fmt.Sprintf("unit %s has no file_ops", p.id))
		}
		if len(spans) == 0 {
			problems = append(problems, fmt.Sprintf("unit %s has no file_spans", p.id))
		}
		if len(head) != 40 {
			problems = append(problems, fmt.Sprintf("unit %s head_sha is not a 40-char sha", p.id))
		}
		if oid == "" {
			problems = append(problems, fmt.Sprintf("unit %s has no patch_oid", p.id))
		}
	}
	for _, p := range candidateChecks {
		for _, raw := range asStrings(p.rec["unit_ids"]) {
			if _, ok := units[raw]; !ok {
				problems = append(problems, fmt.Sprintf("candidate %s references unknown unit %s", p.id, raw))
			}
		}
	}
	for _, p := range compositeChecks {
		for _, raw := range asStrings(p.rec["unit_ids"]) {
			if _, ok := units[raw]; !ok {
				problems = append(problems, fmt.Sprintf("composite %s references unknown unit %s", p.id, raw))
			}
		}
		for _, raw := range asStrings(p.rec["candidate_ids"]) {
			if !candidates[raw] {
				problems = append(problems, fmt.Sprintf("composite %s references unknown candidate %s", p.id, raw))
			}
		}
	}
	if discovered >= 0 {
		accounted := dispositions + forkSum + acquireGaps
		if accounted != discovered {
			problems = append(problems, fmt.Sprintf("fork conservation broken: discovered %d accounted %d", discovered, accounted))
		}
	}
	sort.Strings(problems)
	return problems, nil
}

func asStrings(v any) []string {
	raw, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
