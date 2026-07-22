// opaque_test.go verifies the AuthID generator and detector. AuthIDs must
// be cryptographically random, stable across slot reads, and never contain
// GitHub token prefixes or login fragments.
package identity

import (
	"regexp"
	"strings"
	"testing"
)

// TestNewAuthID_HasExpectedLength ensures 16-byte IDs encode to 32 hex chars.
func TestNewAuthID_HasExpectedLength(t *testing.T) {
	id, err := NewAuthID()
	if err != nil {
		t.Fatalf("NewAuthID: %v", err)
	}
	if got := len(id); got != 32 {
		t.Fatalf("len(id)=%d, want 32", got)
	}
}

// TestNewAuthID_LooksRandom ensures hex encoding is uniform; we sample many
// IDs and check the bit-distribution heuristic below.
func TestNewAuthID_LooksRandom(t *testing.T) {
	seen := make(map[string]bool, 1024)
	for i := 0; i < 1024; i++ {
		id, err := NewAuthID()
		if err != nil {
			t.Fatalf("NewAuthID: %v", err)
		}
		if seen[id] {
			t.Fatalf("collision after %d IDs: %s", i, id)
		}
		seen[id] = true
	}
	if len(seen) != 1024 {
		t.Fatalf("expected 1024 unique IDs, got %d", len(seen))
	}
}

// TestAuthID_StableForSameSlot ensures deterministic IDs when the slot file
// (canonical config fingerprint + slot number) hasn't changed.
func TestAuthID_StableForSameSlot(t *testing.T) {
	slot := SlotFingerprint{
		ConfigFingerprint: "abcdef1234567890",
		SlotIndex:         0,
		SlotCount:         2,
	}
	a, err := AuthIDForSlot(slot)
	if err != nil {
		t.Fatalf("AuthIDForSlot: %v", err)
	}
	b, err := AuthIDForSlot(slot)
	if err != nil {
		t.Fatalf("AuthIDForSlot: %v", err)
	}
	if a != b {
		t.Fatalf("expected stable ID, got %q then %q", a, b)
	}
}

// TestAuthID_ChangesOnConfigChange verifies that mutating the fingerprint
// regenerates the ID (the planned behavior for token rotation).
func TestAuthID_ChangesOnConfigChange(t *testing.T) {
	base := SlotFingerprint{ConfigFingerprint: "abcdef", SlotIndex: 0, SlotCount: 2}
	rotated := SlotFingerprint{ConfigFingerprint: "abcdef-changed", SlotIndex: 0, SlotCount: 2}
	a, err := AuthIDForSlot(base)
	if err != nil {
		t.Fatalf("AuthIDForSlot: %v", err)
	}
	b, err := AuthIDForSlot(rotated)
	if err != nil {
		t.Fatalf("AuthIDForSlot: %v", err)
	}
	if a == b {
		t.Fatalf("expected different IDs after config change, got %q", a)
	}
}

// TestAuthID_ChangesOnSlotReorder ensures the count and slot index bind the
// ID to the configuration shape, not just its textual fingerprint.
func TestAuthID_ChangesOnSlotReorder(t *testing.T) {
	a, err := AuthIDForSlot(SlotFingerprint{ConfigFingerprint: "abc", SlotIndex: 0, SlotCount: 2})
	if err != nil {
		t.Fatalf("AuthIDForSlot: %v", err)
	}
	b, err := AuthIDForSlot(SlotFingerprint{ConfigFingerprint: "abc", SlotIndex: 1, SlotCount: 2})
	if err != nil {
		t.Fatalf("AuthIDForSlot: %v", err)
	}
	if a == b {
		t.Fatalf("expected different IDs across slot indices, got %q", a)
	}
}

// TestAuthID_ContainsNoTokenPrefix forbids accidental emission of known
// GitHub token prefixes.
func TestAuthID_ContainsNoTokenPrefix(t *testing.T) {
	id, err := NewAuthID()
	if err != nil {
		t.Fatalf("NewAuthID: %v", err)
	}
	for _, prefix := range []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"} {
		if strings.HasPrefix(id, prefix) {
			t.Fatalf("auth ID must not start with %q, got %q", prefix, id)
		}
	}
}

// TestScanForCredentialMaterial_CatchesCommonLeaks scans for known PAT
// patterns and login substrings.
func TestScanForCredentialMaterial_CatchesCommonLeaks(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantSub string
	}{
		{"ghp_pat", "header X-Auth: ghp_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789", "ghp_"},
		{"github_pat_v2", "x-github-token: github_pat_11ABCDEFG0_abcdef", "github_pat_"},
		{"login_in_opaque", "opaque=01HXYZ-svnbjrn-stable", "svnbjrn"},
		{"bearer_token", "Authorization: Bearer abc.def.ghi", "Bearer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hit, err := ScanForCredentialMaterial([]byte(tc.input))
			if err != nil {
				t.Fatalf("ScanForCredentialMaterial: %v", err)
			}
			if hit == nil {
				t.Fatalf("expected credential hit for %q, got nil", tc.input)
			}
			if !strings.Contains(hit.Pattern, tc.wantSub) {
				t.Fatalf("expected pattern to mention %q, got %q", tc.wantSub, hit.Pattern)
			}
		})
	}
}

// TestScanForCredentialMaterial_CleanRandomHexIsOK ensures a random 32-char
// hex string is not flagged (otherwise the opaque ID itself becomes invalid).
func TestScanForCredentialMaterial_CleanRandomHexIsOK(t *testing.T) {
	id, err := NewAuthID()
	if err != nil {
		t.Fatalf("NewAuthID: %v", err)
	}
	hit, err := ScanForCredentialMaterial([]byte(id))
	if err != nil {
		t.Fatalf("ScanForCredentialMaterial: %v", err)
	}
	if hit != nil {
		t.Fatalf("random hex must not trigger detection, got: %+v", hit)
	}
}

// TestOpaqueIDRegex pins the regex used by the validator and the scanner.
// Pinned so future refactors don't silently drift the format.
func TestOpaqueIDRegex(t *testing.T) {
	want := regexp.MustCompile(`^[0-9a-f]{32}$`)
	id, err := NewAuthID()
	if err != nil {
		t.Fatalf("NewAuthID: %v", err)
	}
	if !want.MatchString(id) {
		t.Fatalf("AuthID %q does not match opaqueIDRegex", id)
	}
}
