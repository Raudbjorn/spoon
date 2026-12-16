//go:build !unix

package github

import "os/exec"

// shortcut: decline local Git until this platform has reliable process-tree cancellation.
const relatedGitSupported = false

func prepareRelatedGitProcess(_ *exec.Cmd) func() error {
	return func() error { return nil }
}
