package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStore_AutoCheckUpdatesDefaultsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	// Legacy config without autoCheckUpdates should default to true.
	if err := os.WriteFile(cfgPath, []byte(`{"version":1,"settings":{"theme":"dark"}}`), 0o644); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}

	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if !s.Settings().AutoCheckUpdates {
		t.Fatal("expected AutoCheckUpdates to default to true for legacy config")
	}

	// Explicit false must be preserved across reload.
	st := s.Settings()
	st.AutoCheckUpdates = false
	st.IncludePrereleases = true
	if _, err := s.UpdateSettings(st); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	s2, err := OpenStore(dir)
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
