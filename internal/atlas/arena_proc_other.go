//go:build !unix

package atlas

import "os/exec"

// killProcessGroupOnCancel keeps exec's default: only the direct child is
// killed. WaitDelay still bounds how long Wait blocks on its pipes.
func killProcessGroupOnCancel(*exec.Cmd) {}
