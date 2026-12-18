package atlas

import "testing"

func TestCleanProbeComposes(t *testing.T) {
	got := Compose([]string{"a", "b", "c"}, "transport", "path", func(string, string) ReplayStatus {
		return ReplayClean
	})
	if len(got) != 1 || got[0].ReplayStatus != ReplayClean || got[0].MDGCoupled == nil || *got[0].MDGCoupled {
		t.Fatalf("%+v", got)
	}
}

func TestConflictProbeDoesNotCompose(t *testing.T) {
	got := Compose([]string{"a", "b"}, "transport", "path", func(string, string) ReplayStatus {
		return ReplayConflicted
	})
	if len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestNoProbeIsUnavailable(t *testing.T) {
	if len(Compose([]string{"a", "b"}, "transport", "path", nil)) != 0 {
		t.Fatal("missing trees produced a composite")
	}
}

func TestImportOverlapCanStillCompose(t *testing.T) {
	got := Compose([]string{"a", "b"}, "transport", "import", func(string, string) ReplayStatus {
		return ReplayClean
	})
	if len(got) != 1 || got[0].MDGCoupled == nil || !*got[0].MDGCoupled {
		t.Fatalf("%+v", got)
	}
}
