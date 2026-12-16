package atlas

// Compose emits a composite only when the probe reports a clean merge.
// A nil probe is unavailable and emits nothing. Path overlap is not a status.
func Compose(ids []string, module, adjacency string, probe func(a, b string) ReplayStatus) []CompositeFeature {
	if probe == nil || len(ids) < 2 {
		return nil
	}
	for i := range ids {
		for j := i + 1; j < len(ids); j++ {
			if probe(ids[i], ids[j]) != ReplayClean {
				return nil
			}
		}
	}
	coupled := adjacency == "import" || adjacency == "package"
	return []CompositeFeature{{
		ID: ids[0] + "+" + ids[1], MemberIDs: ids, Module: module, Adjacency: adjacency,
		ReplayStatus: ReplayClean, MDGCoupled: &coupled,
	}}
}
