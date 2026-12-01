//go:build !windows

package syncer

import "os/exec"

func hideCommandWindow(_ *exec.Cmd) {}
