// Package identity provides stable random opaque authentication IDs and
// a credential-material scanner for the Spoon performance/accuracy
// program.
//
// The AuthID format is 16 bytes of crypto/rand encoded as 32 lowercase
// hex characters. AuthIDs are bound to a SlotFingerprint so that
// rotating the credential configuration regenerates the ID.
//
// AuthIDs MUST NOT carry any credential material: no token prefixes,
// no login substrings, no PAT fingerprints. The scanner in this file
// enforces that policy at the point of capture.
package identity

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// OpaqueIDLength is the canonical opaque ID length in bytes (16).
const OpaqueIDLength = 16

// SlotFingerprint binds an opaque ID to a credential configuration slot.
// The fingerprint MUST change when:
//
//   - the underlying token rotates (ConfigFingerprint changes);
//   - the slot's position changes (SlotIndex or SlotCount changes).
//
// This is the load-bearing invariant: same fingerprint => same ID,
// different fingerprint => different ID.
type SlotFingerprint struct {
	ConfigFingerprint string
	SlotIndex         int
	SlotCount         int
}

// CredentialHit describes one piece of leaked credential material
// detected by ScanForCredentialMaterial.
type CredentialHit struct {
	Field   string
	Pattern string
	Offset  int
}

// NewAuthID returns a fresh random 32-character hex AuthID. The output
// is uniformly random and carries no semantic content.
func NewAuthID() (string, error) {
	buf := make([]byte, OpaqueIDLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("rand.Read: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// AuthIDForSlot returns the stable AuthID for the given slot. Same slot
// => same ID; rotated or reordered slot => new ID.
//
// We derive the ID via HMAC-SHA256(domain, fingerprint || slotIndex) so
// that:
//
//   - the ID is deterministic for a given slot;
//   - the ID cannot be inverted to recover the fingerprint;
//   - rotating any input byte produces an unrelated ID.
func AuthIDForSlot(slot SlotFingerprint) (string, error) {
	if slot.SlotCount <= 0 {
		return "", errors.New("slot.SlotCount: must be > 0")
	}
	if slot.SlotIndex < 0 || slot.SlotIndex >= slot.SlotCount {
		return "", fmt.Errorf("slot.SlotIndex: must be in [0, %d), got %d", slot.SlotCount, slot.SlotIndex)
	}
	if slot.ConfigFingerprint == "" {
		return "", errors.New("slot.ConfigFingerprint: required")
	}
	// Domain-separated HMAC so that two callers can't collide.
	mac := hmac.New(sha256.New, []byte("spoon-perf-acc/v1"))
	mac.Write([]byte(slot.ConfigFingerprint))
	mac.Write([]byte{0})
	mac.Write([]byte(fmt.Sprintf("%d/%d", slot.SlotIndex, slot.SlotCount)))
	sum := mac.Sum(nil)
	return hex.EncodeToString(sum[:OpaqueIDLength]), nil
}

// ScanForCredentialMaterial scans the input for known GitHub credential
// patterns. Returns a non-nil CredentialHit on the first match; nil if
// the input is clean. Callers should fail closed on a hit.
func ScanForCredentialMaterial(b []byte) (*CredentialHit, error) {
	s := string(b)
	for _, prefix := range []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"} {
		if idx := strings.Index(s, prefix); idx >= 0 {
			return &CredentialHit{Field: "input", Pattern: prefix, Offset: idx}, nil
		}
	}
	if idx := strings.Index(s, "Bearer "); idx >= 0 {
		return &CredentialHit{Field: "input", Pattern: "Bearer", Offset: idx}, nil
	}
	if idx := strings.Index(s, "Basic "); idx >= 0 {
		return &CredentialHit{Field: "input", Pattern: "Basic", Offset: idx}, nil
	}
	// GitHub login sniff: matches `loginname` segments inside otherwise
	// opaque IDs. The login-name regex deliberately excludes common
	// word-fragments ("dev", "data") and only catches plausible logins
	// followed by a separator that suggests structured metadata.
	loginRe := regexp.MustCompile(`(?:^|[-_/])([a-z][a-z0-9]{4,20})[-_/](?:stable|slot|token|cred)`)
	if m := loginRe.FindStringSubmatch(s); m != nil {
		return &CredentialHit{Field: "input", Pattern: "login:" + m[1], Offset: strings.Index(s, m[0])}, nil
	}
	return nil, nil
}

// MustNotContainAuthMaterial is a convenience wrapper for callers that
// pass a single string field.
func MustNotContainAuthMaterial(field, value string) error {
	hit, err := ScanForCredentialMaterial([]byte(value))
	if err != nil {
		return err
	}
	if hit != nil {
		return fmt.Errorf("%s: contains credential material (%s)", field, hit.Pattern)
	}
	return nil
}
