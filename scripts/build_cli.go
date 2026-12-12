//go:build ignore

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type mygoConfig struct {
	Name       string `json:"name"`
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
	Updates    *struct {
		PublicKey string `json:"publicKey"`
		GitHub    string `json:"github"`
		URL       string `json:"url"`
	} `json:"updates"`
}

func main() {
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		fatalf("read mygo.json: %v", err)
	}
	var cfg mygoConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		fatalf("parse mygo.json: %v", err)
	}
	if cfg.Name == "" {
		cfg.Name = "AudioSync"
	}
	if cfg.Identifier == "" {
		cfg.Identifier = "com.audiosync.app"
	}
	if cfg.Version == "" {
		cfg.Version = "0.2.8"
	}

	for _, arch := range []string{"amd64", "arm64"} {
		outDir := filepath.Join("resources", "windows-"+arch)
		outFile := filepath.Join(outDir, "AudioSync.com")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			fatalf("mkdir %s: %v", outDir, err)
		}

		flags := []string{
			"-s", "-w",
			`-X "github.com/egoist/mygo.production=1"`,
			fmt.Sprintf(`-X "github.com/egoist/mygo.packageName=%s"`, cfg.Name),
			fmt.Sprintf(`-X "github.com/egoist/mygo.packageVersion=%s"`, cfg.Version),
			fmt.Sprintf(`-X "github.com/egoist/mygo.packageIdentifier=%s"`, cfg.Identifier),
			fmt.Sprintf(`-X "cymatic-sync/internal/updater.BuildVersion=%s"`, cfg.Version),
		}

		if cfg.Updates != nil && cfg.Updates.PublicKey != "" {
			var feed string
			switch {
			case cfg.Updates.GitHub != "":
				feed = fmt.Sprintf("https://github.com/%s/releases/latest/download/update-windows-%s.json", cfg.Updates.GitHub, arch)
			case cfg.Updates.URL != "":
				feed = fmt.Sprintf("%s/update-windows-%s.json", strings.TrimRight(cfg.Updates.URL, "/"), arch)
			}
			if feed != "" {
				flags = append(flags,
					fmt.Sprintf(`-X "github.com/egoist/mygo.packageUpdateFeed=%s"`, feed),
					fmt.Sprintf(`-X "github.com/egoist/mygo.packageUpdateKey=%s"`, cfg.Updates.PublicKey),
				)
			}
		}

		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", strings.Join(flags, " "), "-o", outFile, "./cmd/audiosync")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=windows", "GOARCH="+arch)
		if err := cmd.Run(); err != nil {
			fatalf("build %s: %v", outFile, err)
		}
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
