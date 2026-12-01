//go:build !windows

package syncer

import "os/exec"

func HideCommandWindow(_ *exec.Cmd) {}
