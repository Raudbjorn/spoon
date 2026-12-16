package unidiff

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseHunks(t *testing.T) {
	for _, tc := range []struct {
		name, patch string
		want        []Hunk
	}{
		{
			"two hunks with shifted cursors",
			"@@ -4,3 +4,4 @@ func f() {\n keep\n---old\n+++new\n+\n tail\n@@ -10 +11 @@\n-x\n+y",
			[]Hunk{
				{OldStart: 4, OldCount: 3, NewStart: 4, NewCount: 4, Context: "func f() {", Lines: []Line{
					{Kind: ' ', Text: "keep", OldLine: 4, NewLine: 4},
					{Kind: '-', Text: "--old", OldLine: 5},
					{Kind: '+', Text: "++new", NewLine: 5},
					{Kind: '+', NewLine: 6},
					{Kind: ' ', Text: "tail", OldLine: 6, NewLine: 7},
				}},
				{OldStart: 10, OldCount: 1, NewStart: 11, NewCount: 1, Lines: []Line{
					{Kind: '-', Text: "x", OldLine: 10},
					{Kind: '+', Text: "y", NewLine: 11},
				}},
			},
		},
		{
			"adjacent insertion and deletion",
			"@@ -0,0 +1 @@\n+new\n@@ -1 +1,0 @@\n-old\n",
			[]Hunk{
				{OldStart: 0, NewStart: 1, NewCount: 1, Lines: []Line{{Kind: '+', Text: "new", NewLine: 1}}},
				{OldStart: 1, OldCount: 1, NewStart: 1, Lines: []Line{{Kind: '-', Text: "old", OldLine: 1}}},
			},
		},
		{
			"carriage return in content",
			"@@ -1 +1 @@\n-old\r\n+old\n",
			[]Hunk{{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: []Line{
				{Kind: '-', Text: "old\r", OldLine: 1},
				{Kind: '+', Text: "old", NewLine: 1},
			}}},
		},
		{
			"newline markers on both sides",
			"@@ -1 +1 @@ free text @@\n-old\n\\ No newline at end of file\n+new\n\\ No newline at end of file\n",
			[]Hunk{{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Context: "free text @@", Lines: []Line{
				{Kind: '-', Text: "old", OldLine: 1, NoNewline: true},
				{Kind: '+', Text: "new", NewLine: 1, NoNewline: true},
			}}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseHunks(tc.patch, len(tc.patch))
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseHunks = %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}

func TestParseHunksRejectsIncompleteEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, patch string
		want        error
	}{
		{"missing", "", ErrMissingPatch},
		{"oversize", strings.Repeat("x", 129), ErrOversizePatch},
		{"header missing", "-old\n+new", ErrMalformedPatch},
		{"bad header", "@@ -0 +1 @@\n-old\n+new", ErrMalformedPatch},
		{"range overflow", "@@ -9223372036854775807 +1 @@\n-old\n+new", ErrMalformedPatch},
		{"extra line", "@@ -1 +1 @@\n keep\n+extra", ErrMalformedPatch},
		{"bad marker", "@@ -1 +1 @@\n\\ No newline at end of file\n unchanged", ErrMalformedPatch},
		{"wrong offset", "@@ -0,0 +1 @@\n+new\n@@ -9 +9 @@\n keep", ErrMalformedPatch},
		{"middle truncated", "@@ -1,2 +1,2 @@\n keep\n@@ -9 +9 @@\n keep", ErrTruncatedPatch},
		{"last truncated", "@@ -1 +1 @@\n keep\n@@ -9 +9 @@\n-old", ErrTruncatedPatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseHunks(tc.patch, 128)
			if got != nil || !errors.Is(err, tc.want) {
				t.Fatalf("ParseHunks = %+v, %v, want nil, %v", got, err, tc.want)
			}
		})
	}
}

func TestHunkEndOfFile(t *testing.T) {
	const marker = "\\ No newline at end of file\n"
	for _, tc := range []struct {
		name, patch string
		want        error
	}{
		{"old side continued", "@@ -1,2 +1,2 @@\n-old\n" + marker + "+new\n tail", ErrMalformedPatch},
		{"new side continued", "@@ -1 +1,2 @@\n-old\n+new\n" + marker + "+tail", ErrMalformedPatch},
		{"context ends both", "@@ -1 +1 @@\n keep\n" + marker + "@@ -1,0 +2 @@\n+tail", ErrMalformedPatch},
		{"another hunk", "@@ -1 +1 @@\n-old\n" + marker + "+new\n@@ -2 +2 @@\n tail", ErrMalformedPatch},
		{"unchanged gap", "@@ -1 +1 @@\n-old\n" + marker + "+new\n@@ -2,0 +3 @@\n+tail", ErrMalformedPatch},
		{"other side only", "@@ -1 +1 @@\n-old\n" + marker + "+new\n@@ -1,0 +2 @@\n+tail", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseHunks(tc.patch, len(tc.patch))
			if !errors.Is(err, tc.want) || (err != nil && got != nil) {
				t.Fatalf("ParseHunks = %+v, %v, want error %v", got, err, tc.want)
			}
			if err := ValidatePatch(tc.patch); !errors.Is(err, tc.want) {
				t.Fatalf("ValidatePatch = %v, want %v", err, tc.want)
			}
		})
	}
}
