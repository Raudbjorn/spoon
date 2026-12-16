package embed

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	tok "github.com/sugarme/tokenizer"
	"github.com/sugarme/tokenizer/processor"
)

// TestTruncateEncodingsNilPairSafe: regression for the panic in
// vendored github.com/sugarme/tokenizer. The vendored TruncateEncodings,
// when handed a single-sequence encoding (pairEncoding == nil) under
// strategy LongestFirst, used to dereference pairEncoding at util.go:108
// AND unconditionally decremented nSecond, driving it negative. The
// crash reached the TUI goroutine because the upstream EncodeBatch
// panic happens in a child goroutine that the embedder never recovers.
//
// The patched util.go now treats nil pairEncoding as a degenerate
// LongestFirst over nFirst alone, and guards the effective budget. This test
// drives the public TruncateEncodings API directly with the parameters
// that triggered the user crash (encoding of length 600, MaxLength 512,
// LongestFirst, pairEncoding == nil).
func TestTruncateEncodingsNilPairSafe(t *testing.T) {
	enc := tok.NewEncodingWithCapacity(600)
	// NewEncodingWithCapacity allocates 600 slots. Fill Ids with unique
	// values so the encoding is non-trivial.
	for i := range enc.Ids {
		enc.Ids[i] = i + 1
	}
	if got := len(enc.GetIds()); got != 600 {
		t.Fatalf("setup: encoding has %d ids, want 600", got)
	}

	// TruncateEncodings returns (tEncoding, tPairEncoding); with a nil
	// pair we expect a 512-length encoding and a nil pairEncoding.
	// There is no error return.
	got, pair := tok.TruncateEncodings(enc, nil, &tok.TruncationParams{
		MaxLength: 512,
		Strategy:  tok.LongestFirst,
	})
	if pair != nil {
		t.Errorf("pairEncoding = %v, want nil", pair)
	}
	if length := len(got.GetIds()); length != 512 {
		t.Errorf("after truncation: ids = %d, want 512", length)
	}
	// The kept 512 ids should be the first 512 of the original 600
	// (Truncate keeps the prefix).
	if got.GetIds()[0] != 1 {
		t.Errorf("ids[0] = %d, want 1 (prefix preserved)", got.GetIds()[0])
	}
	if got.GetIds()[511] != 512 {
		t.Errorf("ids[511] = %d, want 512 (prefix preserved)", got.GetIds()[511])
	}
}

// TestTruncateEncodingsNilPairUnderMaxLen: a single-sequence encoding
// that fits within MaxLength must pass through unchanged. This is the
// happy-path case that the panic-prone path exploited.
func TestTruncateEncodingsNilPairUnderMaxLen(t *testing.T) {
	enc := tok.NewEncodingWithCapacity(100)
	for i := range enc.Ids {
		enc.Ids[i] = i + 1
	}
	got, pair := tok.TruncateEncodings(enc, nil, &tok.TruncationParams{
		MaxLength: 512,
		Strategy:  tok.LongestFirst,
	})
	if pair != nil {
		t.Errorf("pairEncoding = %v, want nil", pair)
	}
	if length := len(got.GetIds()); length != 100 {
		t.Errorf("under-max pass-through: ids = %d, want 100", length)
	}
}

// TestTruncateEncodingsNilPairExactMaxLen: encoding length == MaxLength
// is the boundary -- totalLength is NOT < MaxLength, so the truncation
// branch runs. With nil pairEncoding, the original code panicked; the
// patch should leave the encoding untouched (no truncation needed).
func TestTruncateEncodingsNilPairExactMaxLen(t *testing.T) {
	enc := tok.NewEncodingWithCapacity(512)
	for i := range enc.Ids {
		enc.Ids[i] = i + 1
	}
	got, pair := tok.TruncateEncodings(enc, nil, &tok.TruncationParams{
		MaxLength: 512,
		Strategy:  tok.LongestFirst,
	})
	if pair != nil {
		t.Errorf("pairEncoding = %v, want nil", pair)
	}
	if length := len(got.GetIds()); length != 512 {
		t.Errorf("at-max pass-through: ids = %d, want 512", length)
	}
}

// TestTruncateEncodingsUnderMaxLenLongerThanStride: encoding shorter
// than MaxLength must NOT enter the LongestFirst loop at all (the
// early-return at util.go:99 short-circuits). With a nil pairEncoding
// the original code still panicked because the early-return-guarded
// branch was reached before the nil guard.
func TestTruncateEncodingsNilPairShortest(t *testing.T) {
	enc := tok.NewEncodingWithCapacity(0)
	enc.Ids = []int{1, 2, 3}
	got, pair := tok.TruncateEncodings(enc, nil, &tok.TruncationParams{
		MaxLength: 512,
		Strategy:  tok.LongestFirst,
	})
	if pair != nil {
		t.Errorf("pairEncoding = %v, want nil", pair)
	}
	if length := len(got.GetIds()); length != 3 {
		t.Errorf("trivial encoding: ids = %d, want 3", length)
	}
}

// TestTruncateEncodingsPairedLongestFirst: a paired encoding whose
// total length exceeds MaxLength must shrink both sides under
// LongestFirst. The original code's decrement-nSecond-unconditionally
// bug drove nSecond negative here, producing a Truncate(negative, stride)
// panic. The patch lowers nSecond only when pairEncoding is non-nil AND
// nFirst is not greater than nSecond, so the LongestFirst loop
// converges to totals that sum to MaxLength.
func TestTruncateEncodingsPairedLongestFirst(t *testing.T) {
	enc := tok.NewEncodingWithCapacity(400)
	for i := range enc.Ids {
		enc.Ids[i] = i + 1
	}
	pair := tok.NewEncodingWithCapacity(300)
	for i := range pair.Ids {
		pair.Ids[i] = i + 1001
	}
	got, gotPair := tok.TruncateEncodings(enc, pair, &tok.TruncationParams{
		MaxLength: 512,
		Strategy:  tok.LongestFirst,
	})
	if got == nil {
		t.Fatal("tEncoding is nil")
	}
	if gotPair == nil {
		t.Fatal("tPairEncoding is nil")
	}
	if len(got.GetIds())+len(gotPair.GetIds()) != 512 {
		t.Errorf("total kept ids = %d, want 512",
			len(got.GetIds())+len(gotPair.GetIds()))
	}
	// LongestFirst drains the longer side until both sides match, then
	// alternates: when nFirst == nSecond, the if-branch is false and
	// the else-if branch picks nSecond, so the next iteration sees
	// nFirst > nSecond and decrements nFirst instead. With
	// 400 + 300 = 700 to shrink to 512, we remove 188. The first 100
	// iterations take nFirst 400 -> 300; the remaining 88 iterations
	// alternate (44 nSecond, 44 nFirst), finishing at nFirst=256,
	// nSecond=256; totals = 512.
	if len(got.GetIds()) != 256 {
		t.Errorf("encoding ids = %d, want 256", len(got.GetIds()))
	}
	if len(gotPair.GetIds()) != 256 {
		t.Errorf("pair ids = %d, want 256", len(gotPair.GetIds()))
	}
}

func TestTruncateEncodingsSpecialTokenBudget(t *testing.T) {
	tokenizer := tok.NewTokenizer(nil)
	bert := processor.NewBertProcessing(processor.PostToken{Value: "[SEP]", Id: 102}, processor.PostToken{Value: "[CLS]", Id: 101})
	tokenizer.WithPostProcessor(bert)
	for _, maxLength := range []int{1, 2, 3, 4} {
		tokenizer.WithTruncation(&tok.TruncationParams{MaxLength: maxLength, Strategy: tok.LongestFirst})
		for _, pair := range []*tok.Encoding{nil, tok.NewEncodingWithCapacity(3)} {
			// Special tokens are mandatory even when there is no room for content.
			got := tokenizer.PostProcess(tok.NewEncodingWithCapacity(3), pair, true)
			if len(got.GetIds()) != max(bert.AddedTokens(pair != nil), maxLength) {
				t.Errorf("limit %d, paired %v: got %d tokens", maxLength, pair != nil, len(got.GetIds()))
			}
		}
	}
	// The protected sequence survives even if it makes the limit impossible.
	for strategy, want := range map[tok.TruncationStrategy][]int{
		tok.OnlyFirst:  {101, 102, 42, 102},
		tok.OnlySecond: {101, 41, 102, 102},
	} {
		tokenizer.WithTruncation(&tok.TruncationParams{MaxLength: 3, Strategy: strategy})
		first, second := tok.NewEncodingWithCapacity(1), tok.NewEncodingWithCapacity(1)
		first.Ids[0], second.Ids[0] = 41, 42
		first.Offsets[0], second.Offsets[0] = []int{0, 1}, []int{0, 1}
		got := tokenizer.PostProcess(first, second, true)
		if !slices.Equal(got.GetIds(), want) {
			t.Errorf("strategy %d: got %v, want %v", strategy, got.GetIds(), want)
		}
	}
}

func TestTruncateEncodingsLeftPadExhaustedBudget(t *testing.T) {
	tokenizer := tok.NewTokenizer(nil)
	tokenizer.WithPostProcessor(processor.NewBertProcessing(processor.PostToken{Value: "[SEP]", Id: 102}, processor.PostToken{Value: "[CLS]", Id: 101}))
	tokenizer.WithTruncation(&tok.TruncationParams{MaxLength: 2, Strategy: tok.LongestFirst})
	tokenizer.WithPadding(&tok.PaddingParams{Strategy: *tok.NewPaddingStrategy(tok.WithFixed(5)), Direction: tok.Left, PadTypeId: 7})
	got := tokenizer.PostProcess(tok.NewEncodingWithCapacity(8), nil, true)
	if !slices.Equal(got.Ids, []int{0, 0, 0, 101, 102}) || !slices.Equal(got.TypeIds, []int{7, 7, 7, 0, 0}) || len(got.Offsets) != 5 {
		t.Fatalf("inconsistent padded encoding: ids=%v types=%v offsets=%v", got.Ids, got.TypeIds, got.Offsets)
	}
}

func TestTokenizerImportDoesNotCreateCache(t *testing.T) {
	if os.Getenv("SPOON_TOKENIZER_CHILD") == "1" {
		if tok.CachedDir != os.Getenv("GO_TOKENIZER") {
			t.Fatal("ignored cache override")
		}
		return
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "cache")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTokenizerImportDoesNotCreateCache$")
	cmd.Env = append(os.Environ(), "SPOON_TOKENIZER_CHILD=1", "GO_TOKENIZER="+path, "TMPDIR="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil || bytes.Contains(out, []byte("CachedDir=")) {
		t.Fatalf("tokenizer import: %v: %s", err, out)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("tokenizer import created cache entries %v, err=%v", files, err)
	}
}

func TestTokenizerCacheCreationError(t *testing.T) {
	// A local source keeps the regression offline even if the cache guard regresses.
	dir := t.TempDir()
	file := filepath.Join(dir, "tokenizer.json")
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	previous := tok.CachedDir
	defer func() { tok.CachedDir = previous }()
	tok.CachedDir = file
	_, err := tok.CachedPath(dir, "tokenizer.json")
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Op != "mkdir" {
		t.Fatalf("expected cache directory error, got %v", err)
	}
}
