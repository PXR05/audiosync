package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"cymatic-sync/internal/config"
)

func (r *Runner) runConfig(rest []string) int {
	action := "path"
	if len(rest) > 1 {
		r.printUsageError(fmt.Sprintf("unexpected argument %q for config", rest[1]))
		return 2
	}
	if len(rest) == 1 {
		switch strings.ToLower(rest[0]) {
		case "path":
			action = "path"
		case "open", "edit":
			action = "open"
		default:
			if strings.HasPrefix(rest[0], "-") {
				r.printUsageError(fmt.Sprintf("unknown flag %q for config", rest[0]))
			} else {
				r.printUsageError(fmt.Sprintf("unknown config action %q (expected path or open)", rest[0]))
			}
			return 2
		}
	}

	store, err := config.OpenStore(r.ConfigDir)
	if err != nil {
		_, _ = fmt.Fprintf(r.Err, "Error: open config store: %v\n", err)
		return 1
	}
	cfgPath := filepath.Join(store.Dir(), "config.json")

	if action == "path" {
		_, _ = fmt.Fprintln(r.Out, cfgPath)
		return 0
	}

	if r.OpenConfig == nil {
		_, _ = fmt.Fprintln(r.Err, "Error: config opener is not configured")
		return 1
	}
	if err := r.OpenConfig(cfgPath); err != nil {
		_, _ = fmt.Fprintf(r.Err, "Error: %v\n", err)
		return 1
	}

	if os.Getenv("VISUAL") == "" && os.Getenv("EDITOR") == "" {
		t := r.themeFor(r.Out)
		_, _ = fmt.Fprintf(r.Out, "%s Opened %s\n", t.green(t.sym.ok), cfgPath)
	}
	return 0
}

func openConfigFile(cfgPath string) error {
	if editor := strings.TrimSpace(os.Getenv("VISUAL")); editor != "" {
		return runEditorCommand(editor, cfgPath)
	}
	if editor := strings.TrimSpace(os.Getenv("EDITOR")); editor != "" {
		return runEditorCommand(editor, cfgPath)
	}

	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", cfgPath).Start()
	case "darwin":
		return exec.Command("open", cfgPath).Start()
	default:
		return exec.Command("xdg-open", cfgPath).Start()
	}
}

func runEditorCommand(editor, cfgPath string) error {
	parts := strings.Fields(editor)
	if len(parts) == 0 {
		return fmt.Errorf("empty editor command")
	}
	args := append(parts[1:], cfgPath)
	cmd := exec.Command(parts[0], args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
