// Package identity provides random opaque AuthIDs and a credential-material
// scanner for the Spoon performance/accuracy program.
//
// AuthID format: 16 bytes of crypto/rand encoded as 32 lowercase hex
// characters. The ID carries no semantic content and cannot be derived
// from any token, login, or configuration fingerprint.
//
// W0.1 deliberately does NOT define any persisted identity registry or
// slot-derived ID generation; those belong to W1.2 (opaque backend
// identities). This file provides only what W0.1 needs:
//
//   - NewAuthID(): a fresh random 32-char hex value.
//   - ScanForCredentialMaterial(): catches GitHub PAT prefixes,
//     Bearer/Basic auth schemes, and login-as-suffix patterns.
package identity

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"
)

// OpaqueIDLength is the canonical opaque ID length in bytes (16).
const OpaqueIDLength = 16

// CredentialHit describes one piece of leaked credential material
// detected by ScanForCredentialMaterial.
type CredentialHit struct {
	Field   string
	Pattern string
	Offset  int
}

// NewAuthID returns a fresh random 32-character hex AuthID.
func NewAuthID() (string, error) {
	buf := make([]byte, OpaqueIDLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

var schemeRe = regexp.MustCompile(`(?i)Bearer |Basic `)
var loginRe = regexp.MustCompile(`(?:^|[-_/])([a-z][a-z0-9]{4,20})[-_/](?:stable|slot|token|cred)`)

// ScanForCredentialMaterial scans the input for known GitHub credential
// patterns. Returns a non-nil CredentialHit on the first match; nil if
// the input is clean.
func ScanForCredentialMaterial(b []byte) (*CredentialHit, error) {
	s := string(b)
	for _, prefix := range []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"} {
		if idx := strings.Index(s, prefix); idx >= 0 {
			return &CredentialHit{Field: "input", Pattern: prefix, Offset: idx}, nil
		}
	}
	if loc := schemeRe.FindIndex(b); loc != nil {
		scheme := "Basic"
		if strings.EqualFold(s[loc[0]:loc[1]], "Bearer ") {
			scheme = "Bearer"
		}
		return &CredentialHit{Field: "input", Pattern: scheme, Offset: loc[0]}, nil
	}
	// Login-as-suffix pattern: matches login-name segments followed
	// by a separator that suggests structured metadata. The regex
	// deliberately excludes common word fragments.
	if m := loginRe.FindStringSubmatch(s); m != nil {
		return &CredentialHit{Field: "input", Pattern: "login:" + m[1], Offset: strings.Index(s, m[0])}, nil
	}
	return nil, nil
}

// MustNotContainAuthMaterial is a convenience wrapper for callers
// passing a single string field.
func MustNotContainAuthMaterial(field, value string) error {
	hit, err := ScanForCredentialMaterial([]byte(value))
	if err != nil {
		return err
	}
	if hit != nil {
		return &fieldError{Field: field, Hit: hit}
	}
	return nil
}

type fieldError struct {
	Field string
	Hit   *CredentialHit
}

func (e *fieldError) Error() string {
	return e.Field + ": contains credential material (" + e.Hit.Pattern + ")"
}
