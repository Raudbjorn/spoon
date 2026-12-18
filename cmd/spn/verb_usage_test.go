package main

import (
	"bytes"
	"strings"
	"testing"
)

// Aliases must name the verb the user typed in their usage errors.
func TestAliasUsageNamesTypedVerb(t *testing.T) {
	for _, verb := range []string{"search", "explore", "watch-diff", "watch", "arena", "arena-check"} {
		var out, errOut bytes.Buffer
		if code := runForksWith([]string{verb}, &out, &errOut); code != 2 {
			t.Fatalf("%s: code %d", verb, code)
		}
		if !strings.Contains(errOut.String(), "usage: forks "+verb+" ") {
			t.Fatalf("%s: %s", verb, errOut.String())
		}
	}
}
