// opaque_test.go verifies random opaque AuthID creation and the
// credential-material scanner.
package identity

import (
	"regexp"
	"strings"
	"testing"
)

func TestNewAuthID_HasExpectedLength(t *testing.T) {
	id, err := NewAuthID()
	if err != nil {
		t.Fatalf("NewAuthID: %v", err)
	}
	if got := len(id); got != 32 {
		t.Fatalf("len(id)=%d, want 32", got)
	}
}

func TestNewAuthID_LooksRandom(t *testing.T) {
	seen := make(map[string]bool, 1024)
	for range 1024 {
		id, err := NewAuthID()
		if err != nil {
			t.Fatalf("NewAuthID: %v", err)
		}
		if seen[id] {
			t.Fatalf("collision: %s", id)
		}
		seen[id] = true
	}
	if len(seen) != 1024 {
		t.Fatalf("expected 1024 unique IDs, got %d", len(seen))
	}
}

func TestNewAuthID_ContainsNoTokenPrefix(t *testing.T) {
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

func TestNewAuthID_TwoDrawsDiffer(t *testing.T) {
	a, err := NewAuthID()
	if err != nil {
		t.Fatalf("NewAuthID a: %v", err)
	}
	b, err := NewAuthID()
	if err != nil {
		t.Fatalf("NewAuthID b: %v", err)
	}
	if a == b {
		t.Fatalf("two NewAuthID calls returned the same value: %s", a)
	}
}

func TestScanForCredentialMaterial_CatchesCommonLeaks(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantSub string
	}{
		// Realistic-looking PAT examples (32-char hex after the prefix).
		{"ghp_pat", "header X-Auth: ghp_" + "abcdef0123456789abcdef0123456789abcdef01", "ghp_"},
		{"github_pat_v2", "x-github-token: github_pat_" + "11ABCDEFG0_abcdef0123456789abcdef0123456789", "github_pat_"},
		{"login_in_opaque", "opaque=01HXYZ-svnbjrn-stable-slot-1", "svnbjrn"},
		{"bearer_token", "Authorization: Bearer abc.def.ghi", "Bearer"},
		{"basic_token", "Authorization: Basic dXNlcjpwYXNz", "Basic"},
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

func TestRejectMixedCaseAuthSchemes(t *testing.T) {
	const prefix = "á "
	for _, scheme := range []string{"bAsiC", "bearer"} {
		hit, err := ScanForCredentialMaterial([]byte(prefix + scheme + " fixture"))
		if err != nil || hit == nil || hit.Offset != len(prefix) {
			t.Errorf("missed %s at byte %d, error %v", scheme, len(prefix), err)
		}
	}
}
