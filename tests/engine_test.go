package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/devices"
	"cymatic-sync/internal/sources"
	"cymatic-sync/internal/syncer"
)

func waitForJobsDone(t *testing.T, eng *syncer.Engine, timeout time.Duration) []syncer.SyncJob {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		jobs := eng.Jobs()
		if len(jobs) > 0 {
			allDone := true
			for _, j := range jobs {
				if j.Status == syncer.JobQueued || j.Status == syncer.JobListing || j.Status == syncer.JobSyncing {
					allDone = false
					break
				}
			}
			if allDone {
				return jobs
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for sync jobs to finish")
	return nil
}

func TestManyToManySharedAndSeparateAndConcurrentDevices(t *testing.T) {
	cfgDir := t.TempDir()
	src1Dir := t.TempDir()
	src2Dir := t.TempDir()
	dev1Dir := t.TempDir()
	dev2Dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(src1Dir, "songA.flac"), []byte("flac-a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src1Dir, "songB.mp3"), []byte("mp3-b"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(src2Dir, "songC.opus"), []byte("opus-c"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := config.OpenStore(cfgDir)
	if err != nil {
		t.Fatal(err)
	}

	s1, _ := store.SaveSource(config.Source{
		Name:    "Local 1",
		Type:    config.SourceLocal,
		Enabled: true,
		Local:   &config.LocalConfig{Path: src1Dir, Recursive: true, AudioOnly: true},
	})
	s2, _ := store.SaveSource(config.Source{
		Name:    "Local 2",
		Type:    config.SourceLocal,
		Enabled: true,
		Local:   &config.LocalConfig{Path: src2Dir, Recursive: true, AudioOnly: true},
	})

	d1, _ := store.SaveDevice(config.Device{Name: "DAP 1", CustomPath: dev1Dir, AutoSync: false})
	d2, _ := store.SaveDevice(config.Device{Name: "DAP 2", CustomPath: dev2Dir, AutoSync: false})

	_, _ = store.SaveMapping(config.SyncMapping{
		SourceID: s1.ID, DeviceID: d1.ID, TargetSubDir: "Music",
		SyncMode: config.SyncMirror, FolderStructure: config.StructurePreserve, Enabled: true,
	})
	_, _ = store.SaveMapping(config.SyncMapping{
		SourceID: s2.ID, DeviceID: d1.ID, TargetSubDir: "Music",
		SyncMode: config.SyncMirror, FolderStructure: config.StructurePreserve, Enabled: true,
	})

	_, _ = store.SaveMapping(config.SyncMapping{
		SourceID: s1.ID, DeviceID: d2.ID, TargetSubDir: "Library/S1",
		SyncMode: config.SyncMirror, FolderStructure: config.StructurePreserve, Enabled: true,
	})

	watcher := devices.NewWatcher(store, time.Hour, nil)
	watcher.ScanNow(false)
	eng := syncer.NewEngine(store, watcher, nil, nil)

	started := eng.SyncAllConnected()
	if len(started) != 2 {
		t.Fatalf("expected 2 concurrent device jobs, got %d", len(started))
	}

	jobs := waitForJobsDone(t, eng, 10*time.Second)
	for _, j := range jobs {
		if j.Status != syncer.JobCompleted {
			t.Fatalf("job %s failed: %s", j.ID, j.Error)
		}
	}

	for _, name := range []string{"songA.flac", "songB.mp3", "songC.opus"} {
		if _, err := os.Stat(filepath.Join(dev1Dir, "Music", name)); err != nil {
			t.Fatalf("missing %s in shared dir on DAP 1: %v", name, err)
		}
	}

	for _, name := range []string{"songA.flac", "songB.mp3"} {
		if _, err := os.Stat(filepath.Join(dev2Dir, "Library", "S1", name)); err != nil {
			t.Fatalf("missing %s on DAP 2: %v", name, err)
		}
	}

	if err := os.Remove(filepath.Join(src1Dir, "songB.mp3")); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.SyncDevice(d1.ID); err != nil {
		t.Fatal(err)
	}
	jobs2 := waitForJobsDone(t, eng, 10*time.Second)
	if jobs2[0].FilesDeleted != 1 || jobs2[0].FilesSkipped != 2 {
		t.Fatalf("expected 1 deleted and 2 skipped, got deleted=%d skipped=%d copied=%d",
			jobs2[0].FilesDeleted, jobs2[0].FilesSkipped, jobs2[0].FilesCopied)
	}
	if _, err := os.Stat(filepath.Join(dev1Dir, "Music", "songB.mp3")); !os.IsNotExist(err) {
		t.Fatal("songB.mp3 should have been deleted in mirror mode")
	}
	if _, err := os.Stat(filepath.Join(dev1Dir, "Music", "songC.opus")); err != nil {
		t.Fatal("songC.opus from Source 2 was wrongly deleted!")
	}
}

func TestSelectiveFilterAndAlbumTrackNumbering(t *testing.T) {
	cfgDir := t.TempDir()
	srcDir := t.TempDir()
	devDir := t.TempDir()

	_ = os.MkdirAll(filepath.Join(srcDir, "ArtistA", "AlbumOne"), 0o755)
	_ = os.MkdirAll(filepath.Join(srcDir, "ArtistB", "AlbumTwo"), 0o755)
	_ = os.WriteFile(filepath.Join(srcDir, "ArtistA", "AlbumOne", "01 - Alpha.flac"), []byte("alpha"), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "ArtistB", "AlbumTwo", "02 - Beta.flac"), []byte("beta"), 0o644)

	store, err := config.OpenStore(cfgDir)
	if err != nil {
		t.Fatal(err)
	}

	src, _ := store.SaveSource(config.Source{
		Name:    "Local",
		Type:    config.SourceLocal,
		Enabled: true,
		Local:   &config.LocalConfig{Path: srcDir, Recursive: true, AudioOnly: true},
	})
	dev, _ := store.SaveDevice(config.Device{Name: "DAP", CustomPath: devDir, AutoSync: false})

	_, _ = store.SaveMapping(config.SyncMapping{
		SourceID:        src.ID,
		DeviceID:        dev.ID,
		TargetSubDir:    "Music",
		SyncMode:        config.SyncMirror,
		FolderStructure: config.StructureAlbumTrack,
		FilterType:      config.FilterAlbums,
		FilterValues:    []string{"AlbumOne"},
		FilterLabels:    []string{"AlbumOne"},
		Enabled:         true,
	})

	watcher := devices.NewWatcher(store, time.Hour, nil)
	watcher.ScanNow(false)
	eng := syncer.NewEngine(store, watcher, nil, nil)

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	jobs := waitForJobsDone(t, eng, 10*time.Second)
	if jobs[0].Status != syncer.JobCompleted || jobs[0].FilesCopied != 1 {
		t.Fatalf("expected 1 copied file, got status=%s copied=%d err=%s", jobs[0].Status, jobs[0].FilesCopied, jobs[0].Error)
	}

	expectedPath := filepath.Join(devDir, "Music", "AlbumOne", "001.  ArtistA - Alpha.flac")
	if _, err := os.Stat(expectedPath); err != nil {
		t.Fatalf("expected numbered track at %s: %v", expectedPath, err)
	}
	excludedPath := filepath.Join(devDir, "Music", "AlbumTwo", "002.  ArtistB - Beta.flac")
	if _, err := os.Stat(excludedPath); !os.IsNotExist(err) {
		t.Fatalf("AlbumTwo should have been filtered out")
	}
}

func TestAudioConversionAndIncrementalSkip(t *testing.T) {
	ff := syncer.DetectFFmpeg("")
	if !ff.Available {
		t.Skip("ffmpeg not installed; skipping conversion test")
	}

	cfgDir := t.TempDir()
	srcDir := t.TempDir()
	devDir := t.TempDir()

	wavPath := filepath.Join(srcDir, "ArtistX", "AlbumY", "01 - Tone.wav")
	if err := os.MkdirAll(filepath.Dir(wavPath), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(ff.Path, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-t", "0.1", wavPath)
	syncer.HideCommandWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate test wav: %v (%s)", err, string(out))
	}

	store, err := config.OpenStore(cfgDir)
	if err != nil {
		t.Fatal(err)
	}
	src, _ := store.SaveSource(config.Source{
		Name:    "Local",
		Type:    config.SourceLocal,
		Enabled: true,
		Local:   &config.LocalConfig{Path: srcDir, Recursive: true, AudioOnly: true},
	})
	dev, _ := store.SaveDevice(config.Device{Name: "DAP", CustomPath: devDir, AutoSync: false})
	_, _ = store.SaveMapping(config.SyncMapping{
		SourceID:        src.ID,
		DeviceID:        dev.ID,
		TargetSubDir:    "Music",
		SyncMode:        config.SyncMirror,
		FolderStructure: config.StructureAlbumTrack,
		ConvertFormat:   config.ConvertMP3,
		ConvertBitrate:  192,
		Enabled:         true,
	})

	watcher := devices.NewWatcher(store, time.Hour, nil)
	watcher.ScanNow(false)
	eng := syncer.NewEngine(store, watcher, nil, nil)

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	jobs := waitForJobsDone(t, eng, 15*time.Second)
	if jobs[0].Status != syncer.JobCompleted || jobs[0].FilesCopied != 1 {
		t.Fatalf("expected 1 converted copy, got status=%s copied=%d err=%s", jobs[0].Status, jobs[0].FilesCopied, jobs[0].Error)
	}

	outMP3 := filepath.Join(devDir, "Music", "AlbumY", "001.  ArtistX - Tone.mp3")
	info, err := os.Stat(outMP3)
	if err != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty converted mp3 at %s: err=%v", outMP3, err)
	}

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	jobs2 := waitForJobsDone(t, eng, 10*time.Second)
	if jobs2[0].FilesCopied != 0 || jobs2[0].FilesSkipped != 1 {
		t.Fatalf("expected 0 copied and 1 skipped on second run, got copied=%d skipped=%d", jobs2[0].FilesCopied, jobs2[0].FilesSkipped)
	}
}

func TestShouldSkipWithOutdatedSourceSize(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "track.flac")
	if err := os.WriteFile(dest, []byte("short"), 0o644); err != nil {
		t.Fatal(err)
	}

	rf := sources.RemoteFile{
		ID:       "track-1",
		Size:     999,
		Checksum: "track-1:999",
	}
	entry := syncer.SyncedFileEntry{
		SourceFileID: "track-1",
		Size:         5,
		SourceSize:   999,
		Checksum:     "track-1:999",
	}

	if !syncer.ShouldSkip(dest, rf, entry, "") {
		t.Fatal("expected unchanged file with outdated source size to be skipped")
	}

	if err := os.WriteFile(dest, []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	if syncer.ShouldSkip(dest, rf, entry, "") {
		t.Fatal("expected modified local file not to be skipped")
	}

	if err := os.WriteFile(dest, []byte("short"), 0o644); err != nil {
		t.Fatal(err)
	}
	rfChangedChecksum := rf
	rfChangedChecksum.Checksum = "track-1:1000"
	if syncer.ShouldSkip(dest, rfChangedChecksum, entry, "") {
		t.Fatal("expected changed checksum not to be skipped")
	}

	rfChangedSize := rf
	rfChangedSize.Size = 1000
	if syncer.ShouldSkip(dest, rfChangedSize, entry, "") {
		t.Fatal("expected changed remote size not to be skipped")
	}
}
