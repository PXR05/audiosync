package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func (r *Runner) runStart(rest []string) int {
	minimized := false
	for _, a := range rest {
		switch strings.ToLower(a) {
		case "-m", "--minimized", "minimized":
			minimized = true
		default:
			if strings.HasPrefix(a, "-") {
				r.printUsageError(fmt.Sprintf("unknown flag %q for start", a))
			} else {
				r.printUsageError(fmt.Sprintf("unexpected argument %q for start", a))
			}
			return 2
		}
	}

	if r.LaunchApp == nil {
		_, _ = fmt.Fprintln(r.Err, "Error: app launcher is not configured")
		return 1
	}
	if err := r.LaunchApp(minimized); err != nil {
		_, _ = fmt.Fprintf(r.Err, "Error: %v\n", err)
		return 1
	}

	t := r.themeFor(r.Out)
	if minimized {
		_, _ = fmt.Fprintf(r.Out, "%s Started AudioSync minimized to tray.\n", t.green(t.sym.ok))
	} else {
		_, _ = fmt.Fprintf(r.Out, "%s Started AudioSync.\n", t.green(t.sym.ok))
	}
	return 0
}

func launchDesktopApp(minimized bool) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}
	target := exe
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(exe), ".com") {
		guiExe := filepath.Join(filepath.Dir(exe), "AudioSync.exe")
		info, statErr := os.Stat(guiExe)
		if statErr != nil || info.IsDir() {
			return fmt.Errorf("AudioSync.exe not found next to %s", filepath.Base(exe))
		}
		target = guiExe
	}

	var args []string
	if minimized {
		args = append(args, StartMinimizedFlag)
	}
	cmd := exec.Command(target, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launch %s: %w", filepath.Base(target), err)
	}
	return nil
}
