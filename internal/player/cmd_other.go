//go:build !windows

package player

import "os/exec"

func hideWindow(_ *exec.Cmd) {}
