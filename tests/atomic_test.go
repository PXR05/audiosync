package tests

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cymatic-sync/internal/syncer"
)

type failingReader struct {
	data []byte
	read bool
}

func (f *failingReader) Read(p []byte) (int, error) {
	if !f.read {
		f.read = true
		n := copy(p, f.data)
		return n, nil
	}
	return 0, errors.New("simulated network drop")
}

func TestAtomicWriteStreamSuccessAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "Artist", "Album", "track.flac")
	mod := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)

	payload1 := []byte("original-audio-bytes")
	n, err := syncer.AtomicWriteStream(context.Background(), dest, bytes.NewReader(payload1), int64(len(payload1)), mod, nil)
	if err != nil {
		t.Fatalf("first write failed: %v", err)
	}
	if n != int64(len(payload1)) {
		t.Fatalf("expected %d bytes, got %d", len(payload1), n)
	}
	got1, _ := os.ReadFile(dest)
	if !bytes.Equal(got1, payload1) {
		t.Fatalf("content mismatch: %q", got1)
	}

	payload2 := []byte("updated-audio-bytes-longer")
	_, err = syncer.AtomicWriteStream(context.Background(), dest, bytes.NewReader(payload2), int64(len(payload2)), mod, nil)
	if err != nil {
		t.Fatalf("overwrite failed: %v", err)
	}
	got2, _ := os.ReadFile(dest)
	if !bytes.Equal(got2, payload2) {
		t.Fatalf("overwrite mismatch: %q", got2)
	}
}

func TestAtomicWriteStreamFailureLeavesTargetIntactAndNoTemps(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "track.mp3")
	if err := os.WriteFile(dest, []byte("existing-good"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := syncer.AtomicWriteStream(context.Background(), dest, &failingReader{data: []byte("partial")}, 100, time.Time{}, nil)
	if err == nil {
		t.Fatal("expected error from failingReader")
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "existing-good" {
		t.Fatalf("existing file was corrupted: %q", got)
	}

	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), syncer.TempSuffix) {
			t.Fatalf("stale temp file left behind: %s", e.Name())
		}
	}
}

func TestAtomicWriteStreamIgnoresSizeMismatch(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "outdated-size.flac")
	n, err := syncer.AtomicWriteStream(context.Background(), dest, io.NopCloser(strings.NewReader("short")), 999, time.Time{}, nil)
	if err != nil {
		t.Fatalf("expected size mismatch to be ignored, got error: %v", err)
	}
	if n != 5 {
		t.Fatalf("expected 5 written bytes, got %d", n)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "short" {
		t.Fatalf("unexpected file contents: %q", got)
	}
}
