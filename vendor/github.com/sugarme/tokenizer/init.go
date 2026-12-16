package tokenizer

import (
	"fmt"
	"os"
)

var (
	CachedDir       string = "NOT_SETTING"
	tokenizerEnvKey string = "GO_TOKENIZER"
)

// Spoon loads the model from its own cache. Importing the tokenizer must
// not create a second cache, redirect to shared temp storage or write logs.
func init() {
	CachedDir = os.Getenv(tokenizerEnvKey)
	if CachedDir == "" {
		CachedDir = fmt.Sprintf("%s/.cache/tokenizer", os.Getenv("HOME"))
	}
}
