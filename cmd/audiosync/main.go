package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"cymatic-sync/internal/cli"
)

func main() {
	if cli.ShouldRunCLI(os.Args[1:]) {
		os.Exit(cli.Run(os.Args[1:]))
	}

	if runtime.GOOS == "windows" {
		if exe, err := os.Executable(); err == nil {
			guiExe := filepath.Join(filepath.Dir(exe), "AudioSync.exe")
			if info, statErr := os.Stat(guiExe); statErr == nil && !info.IsDir() {
				cmd := exec.Command(guiExe)
				if err := cmd.Start(); err == nil {
					return
				}
			}
		}
	}

	os.Exit(cli.Run([]string{"--help"}))
}
