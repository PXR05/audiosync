//go:build windows

package syncer

import (
	"os/exec"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestHideCommandWindow(t *testing.T) {
	hideCommandWindow(nil)

	cmd := exec.Command("ffmpeg", "-version")
	hideCommandWindow(cmd)

	if cmd.SysProcAttr == nil {
		t.Fatal("expected SysProcAttr to be initialized")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("expected HideWindow to be true")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW flag to be set, got %#x", cmd.SysProcAttr.CreationFlags)
	}

	const existingFlag = windows.CREATE_NEW_PROCESS_GROUP
	cmdWithFlags := exec.Command("ffmpeg", "-version")
	cmdWithFlags.SysProcAttr = &syscall.SysProcAttr{CreationFlags: existingFlag}
	hideCommandWindow(cmdWithFlags)

	if !cmdWithFlags.SysProcAttr.HideWindow {
		t.Fatal("expected HideWindow to be true when SysProcAttr already exists")
	}
	if cmdWithFlags.SysProcAttr.CreationFlags&existingFlag == 0 {
		t.Fatalf("expected existing CreationFlags %#x to be preserved, got %#x", existingFlag, cmdWithFlags.SysProcAttr.CreationFlags)
	}
	if cmdWithFlags.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW flag to be set, got %#x", cmdWithFlags.SysProcAttr.CreationFlags)
	}
}
