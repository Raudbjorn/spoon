package unidiff

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

var (
	ErrMissingPatch   = errors.New("missing patch")
	ErrOversizePatch  = errors.New("patch exceeds byte limit")
	ErrMalformedPatch = errors.New("malformed patch")
	ErrTruncatedPatch = errors.New("incomplete hunk rows")
)

// Hunk retains the declared ranges and optional context following the closing @@.
type Hunk struct {
	OldStart, OldCount int
	NewStart, NewCount int
	Context            string
	Lines              []Line
}

// Line uses one-based coordinates, with zero on the side absent from the patch.
type Line struct {
	Kind             byte // ' ' context, '-' deletion, '+' addition
	Text             string
	OldLine, NewLine int
	NoNewline        bool // followed by the no-final-newline marker
}

// ParseHunks reads a single file's patch starting at its first @@ header.
// It returns no partial results. Complete rows cannot prove that the provider
// included every hunk, so callers must also check upstream coverage evidence.
func ParseHunks(patch string, maxPatchBytes int) ([]Hunk, error) {
	if len(patch) > maxPatchBytes {
		return nil, ErrOversizePatch
	}
	return scanHunks(patch, true)
}

// ValidatePatch checks the same ranges and rows without retaining line records.
func ValidatePatch(patch string) error {
	_, err := scanHunks(patch, false)
	return err
}

func scanHunks(patch string, collect bool) ([]Hunk, error) {
	if patch == "" {
		return nil, ErrMissingPatch
	}
	var hunks []Hunk
	var oldLeft, newLeft, oldEnd, newEnd int
	var haveHunk, oldEOF, newEOF bool
	var previous byte
	for row := range strings.Lines(patch) {
		row = strings.TrimSuffix(row, "\n")
		if strings.HasPrefix(row, "@@") {
			if oldLeft != 0 || newLeft != 0 {
				return nil, ErrTruncatedPatch
			}
			h, err := ParseHunkHeader(row)
			if err != nil {
				return nil, err
			}
			// Empty ranges name the preceding line. Normalize to zero-based
			// boundaries before checking the unchanged gap on each side.
			oldStart, newStart := h.OldStart, h.NewStart
			if h.OldCount > 0 {
				oldStart--
			}
			if h.NewCount > 0 {
				newStart--
			}
			if haveHunk && (oldStart < oldEnd || newStart < newEnd) {
				return nil, fmt.Errorf("%w: overlapping or reordered hunks", ErrMalformedPatch)
			}
			if haveHunk && oldStart-oldEnd != newStart-newEnd {
				return nil, fmt.Errorf("%w: inconsistent unchanged gaps between hunks", ErrMalformedPatch)
			}
			if (oldEOF && (oldStart != oldEnd || h.OldCount != 0)) || (newEOF && (newStart != newEnd || h.NewCount != 0)) {
				return nil, fmt.Errorf("%w: hunk after end of file", ErrMalformedPatch)
			}
			oldEnd, newEnd = oldStart+h.OldCount, newStart+h.NewCount
			oldLeft, newLeft = h.OldCount, h.NewCount
			haveHunk, previous = true, 0
			if collect {
				hunks = append(hunks, h)
			}
			continue
		}
		if !haveHunk || row == "" {
			return nil, fmt.Errorf("%w: missing hunk header or row prefix", ErrMalformedPatch)
		}
		if strings.TrimSuffix(row, "\r") == `\ No newline at end of file` && previous != 0 {
			oldEOF = oldEOF || previous != '+'
			newEOF = newEOF || previous != '-'
			if (oldEOF && oldLeft != 0) || (newEOF && newLeft != 0) {
				return nil, fmt.Errorf("%w: rows after end of file", ErrMalformedPatch)
			}
			if collect {
				lines := hunks[len(hunks)-1].Lines
				lines[len(lines)-1].NoNewline = true
			}
			previous = 0
			continue
		}
		line := Line{Kind: row[0], Text: row[1:]}
		if line.Kind != '+' && line.Kind != '-' && line.Kind != ' ' {
			return nil, fmt.Errorf("%w: unrecognized hunk row", ErrMalformedPatch)
		}
		if (line.Kind != '+' && oldLeft == 0) || (line.Kind != '-' && newLeft == 0) {
			return nil, fmt.Errorf("%w: more rows than declared", ErrMalformedPatch)
		}
		if line.Kind != '+' {
			oldLeft--
			line.OldLine = oldEnd - oldLeft
		}
		if line.Kind != '-' {
			newLeft--
			line.NewLine = newEnd - newLeft
		}
		if collect {
			h := &hunks[len(hunks)-1]
			h.Lines = append(h.Lines, line)
		}
		previous = line.Kind
	}
	if oldLeft != 0 || newLeft != 0 {
		return nil, ErrTruncatedPatch
	}
	return hunks, nil
}

// ParseHunkHeader reads the ranges without requiring a body, for paginated diffs.
func ParseHunkHeader(row string) (Hunk, error) {
	var fields [4]string
	i := 0
	for field := range strings.FieldsSeq(row) {
		fields[i] = field
		i++
		if i == len(fields) {
			break
		}
	}
	if fields[0] != "@@" || fields[3] != "@@" || strings.ContainsRune(row, '\n') {
		return Hunk{}, fmt.Errorf("%w: invalid hunk header", ErrMalformedPatch)
	}
	oldStart, oldCount, oldOK := parseHunkRange(fields[1], '-')
	newStart, newCount, newOK := parseHunkRange(fields[2], '+')
	if !oldOK || !newOK || (oldCount == 0 && newCount == 0) {
		return Hunk{}, fmt.Errorf("%w: invalid hunk ranges", ErrMalformedPatch)
	}
	_, context, _ := strings.Cut(strings.TrimSpace(row)[2:], "@@")
	return Hunk{
		OldStart: oldStart, OldCount: oldCount,
		NewStart: newStart, NewCount: newCount,
		Context: strings.TrimSpace(context),
	}, nil
}

func parseHunkRange(field string, sign byte) (start, count int, ok bool) {
	if len(field) < 2 || field[0] != sign {
		return 0, 0, false
	}
	startText, countText, hasCount := strings.Cut(field[1:], ",")
	if !hasCount {
		countText = "1"
	}
	// Unsigned decimal rejects nested signs and the high bit is reserved for int.
	first, startErr := strconv.ParseUint(startText, 10, strconv.IntSize-1)
	size, countErr := strconv.ParseUint(countText, 10, strconv.IntSize-1)
	start, count = int(first), int(size)
	return start, count, startErr == nil && countErr == nil && count <= math.MaxInt-start && (start != 0 || count == 0)
}
