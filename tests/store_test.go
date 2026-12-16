package tests

import (
	"os"
	"path/filepath"
	"testing"

	"audiosync/internal/config"
)

func TestStore_AutoCheckUpdatesDefaultsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	if err := os.WriteFile(cfgPath, []byte(`{"version":1,"settings":{"theme":"dark"}}`), 0o644); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}

	s, err := config.OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if !s.Settings().AutoCheckUpdates {
		t.Fatal("expected AutoCheckUpdates to default to true for legacy config")
	}

	st := s.Settings()
	st.AutoCheckUpdates = false
	st.IncludePrereleases = true
	if _, err := s.UpdateSettings(st); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	s2, err := config.OpenStore(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	if s2.Settings().AutoCheckUpdates {
		t.Fatal("expected AutoCheckUpdates to stay false after reload")
	}
	if !s2.Settings().IncludePrereleases {
		t.Fatal("expected IncludePrereleases to stay true after reload")
	}
}

func TestDefaultConfigDir_DevVsProduction(t *testing.T) {
	devDir, err := config.DefaultConfigDir()
	if err != nil {
		t.Fatalf("DefaultConfigDir (dev): %v", err)
	}
	if filepath.Base(devDir) != "AudioSync-Dev" {
		t.Fatalf("expected AudioSync-Dev in dev, got %q", devDir)
	}

	t.Setenv("MYGO_ENV", "production")
	prodDir, err := config.DefaultConfigDir()
	if err != nil {
		t.Fatalf("DefaultConfigDir (prod): %v", err)
	}
	if filepath.Base(prodDir) != "AudioSync" {
		t.Fatalf("expected AudioSync in production, got %q", prodDir)
	}
}
