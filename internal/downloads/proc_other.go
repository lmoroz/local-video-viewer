//go:build !windows

package downloads

import "os/exec"

func hideWindow(*exec.Cmd) {}
