package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"audiosync/internal/config"
	"audiosync/internal/devices"
	"audiosync/internal/sources"
	"audiosync/internal/syncer"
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

type mockASTrack struct {
	ID        string
	Filename  string
	Title     string
	Artist    string
	Album     string
	UpdatedAt string
	Body      []byte
}

type mockASServer struct {
	mu           sync.Mutex
	playlistName string
	items        []mockASTrack
	streamCounts map[string]int
	srv          *httptest.Server
}

func newMockASServer(playlistName string, items []mockASTrack) *mockASServer {
	m := &mockASServer{
		playlistName: playlistName,
		items:        items,
		streamCounts: make(map[string]int),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"sessionId": "tok"})
	})
	mux.HandleFunc("/v1/playlist/", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		plItems := make([]map[string]any, 0, len(m.items))
		for _, it := range m.items {
			plItems = append(plItems, map[string]any{
				"id": "item-" + it.ID,
				"audio": map[string]any{
					"id":        it.ID,
					"filename":  it.Filename,
					"size":      len(it.Body),
					"updatedAt": it.UpdatedAt,
					"metadata": map[string]any{
						"title":  it.Title,
						"artist": it.Artist,
						"album":  it.Album,
						"format": strings.TrimPrefix(filepath.Ext(it.Filename), "."),
					},
				},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"playlist": map[string]any{
				"id":    "pl-1",
				"name":  m.playlistName,
				"items": plItems,
			},
		})
	})
	mux.HandleFunc("/v1/audio/", func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.TrimPrefix(r.URL.Path, "/v1/audio/")
		if !strings.HasSuffix(trimmed, "/stream") {
			http.NotFound(w, r)
			return
		}
		id := strings.TrimSuffix(trimmed, "/stream")
		m.mu.Lock()
		var body []byte
		for _, it := range m.items {
			if it.ID == id {
				body = it.Body
				m.streamCounts[id]++
				break
			}
		}
		m.mu.Unlock()
		if body == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	})
	m.srv = httptest.NewServer(mux)
	return m
}

func (m *mockASServer) setItems(items []mockASTrack) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items = items
}

func (m *mockASServer) resetCounts() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.streamCounts = make(map[string]int)
}

func (m *mockASServer) streamCount(id string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.streamCounts[id]
}

func setupAudioStreamPlaylistSync(
	t *testing.T,
	srv *mockASServer,
	syncMode config.SyncMode,
) (*config.Store, *syncer.Engine, config.Device, config.SyncMapping, string) {
	t.Helper()
	cfgDir := t.TempDir()
	devDir := t.TempDir()
	store, err := config.OpenStore(cfgDir)
	if err != nil {
		t.Fatal(err)
	}
	src, err := store.SaveSource(config.Source{
		Name:    "AudioStream",
		Type:    config.SourceAudioStream,
		Enabled: true,
		AudioStream: &config.AudioStreamConfig{
			BaseURL:      srv.srv.URL,
			Username:     "u",
			Password:     "p",
			PlaylistID:   "pl-1",
			PlaylistName: srv.playlistName,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := store.SaveDevice(config.Device{Name: "DAP", CustomPath: devDir, AutoSync: false})
	if err != nil {
		t.Fatal(err)
	}
	mp, err := store.SaveMapping(config.SyncMapping{
		SourceID:        src.ID,
		DeviceID:        dev.ID,
		TargetSubDir:    "Music",
		SyncMode:        syncMode,
		FolderStructure: config.StructurePlaylistTrack,
		FilterType:      config.FilterPlaylists,
		FilterValues:    []string{"pl-1"},
		Enabled:         true,
	})
	if err != nil {
		t.Fatal(err)
	}
	watcher := devices.NewWatcher(store, time.Hour, nil)
	watcher.ScanNow(false)
	eng := syncer.NewEngine(store, watcher, nil, nil)
	return store, eng, dev, mp, devDir
}

func TestAudioStreamPlaylistPrependRenamesWithoutRedownload(t *testing.T) {
	t1 := mockASTrack{ID: "t1", Filename: "one.flac", Title: "One", Artist: "ArtistA", UpdatedAt: "2026-01-01T00:00:00Z", Body: []byte("track-one-audio")}
	t2 := mockASTrack{ID: "t2", Filename: "two.flac", Title: "Two", Artist: "ArtistB", UpdatedAt: "2026-01-01T00:00:00Z", Body: []byte("track-two-audio")}
	t3 := mockASTrack{ID: "t3", Filename: "three.flac", Title: "Three", Artist: "ArtistC", UpdatedAt: "2026-01-01T00:00:00Z", Body: []byte("track-three-audio")}
	tNew := mockASTrack{ID: "t0", Filename: "zero.flac", Title: "Zero", Artist: "ArtistZ", UpdatedAt: "2026-01-02T00:00:00Z", Body: []byte("track-zero-new")}

	srv := newMockASServer("Favorites", []mockASTrack{t1, t2, t3})
	defer srv.srv.Close()

	_, eng, dev, mp, devDir := setupAudioStreamPlaylistSync(t, srv, config.SyncMirror)

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	jobs := waitForJobsDone(t, eng, 10*time.Second)
	if jobs[0].Status != syncer.JobCompleted || jobs[0].FilesCopied != 3 {
		t.Fatalf("initial sync failed: %+v", jobs[0])
	}

	srv.resetCounts()
	srv.setItems([]mockASTrack{tNew, t1, t2, t3})

	prev, err := eng.PreviewMapping(context.Background(), mp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if prev.AddCount != 1 || prev.UpdateCount != 0 || prev.DeleteCount != 0 || prev.SkipCount != 3 {
		t.Fatalf("unexpected preview after prepend: %+v", prev)
	}

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	jobs2 := waitForJobsDone(t, eng, 10*time.Second)
	if jobs2[0].Status != syncer.JobCompleted {
		t.Fatalf("second sync failed: %+v", jobs2[0])
	}
	if jobs2[0].FilesCopied != 1 || jobs2[0].FilesSkipped != 3 || jobs2[0].FilesDeleted != 0 {
		t.Fatalf("expected copied=1 skipped=3 deleted=0, got %+v", jobs2[0])
	}

	if srv.streamCount("t0") != 1 {
		t.Fatalf("expected t0 downloaded once, got %d", srv.streamCount("t0"))
	}
	for _, id := range []string{"t1", "t2", "t3"} {
		if got := srv.streamCount(id); got != 0 {
			t.Fatalf("expected %s not to be redownloaded, got %d streams", id, got)
		}
	}

	expected := map[string]string{
		"001.  ArtistZ - Zero.flac":  "track-zero-new",
		"002.  ArtistA - One.flac":   "track-one-audio",
		"003.  ArtistB - Two.flac":   "track-two-audio",
		"004.  ArtistC - Three.flac": "track-three-audio",
	}
	plDir := filepath.Join(devDir, "Music", "Favorites")
	for name, wantBody := range expected {
		data, err := os.ReadFile(filepath.Join(plDir, name))
		if err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
		if string(data) != wantBody {
			t.Fatalf("%s content = %q, want %q", name, string(data), wantBody)
		}
	}
}

func TestAudioStreamPlaylistSwapCycle(t *testing.T) {
	t1 := mockASTrack{ID: "t1", Filename: "a.flac", Title: "Same", Artist: "SameArtist", UpdatedAt: "2026-01-01T00:00:00Z", Body: []byte("first-body")}
	t2 := mockASTrack{ID: "t2", Filename: "b.flac", Title: "Same", Artist: "SameArtist", UpdatedAt: "2026-01-01T00:00:00Z", Body: []byte("second-body")}

	srv := newMockASServer("SwapList", []mockASTrack{t1, t2})
	defer srv.srv.Close()

	_, eng, dev, _, devDir := setupAudioStreamPlaylistSync(t, srv, config.SyncMirror)

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	waitForJobsDone(t, eng, 10*time.Second)

	srv.resetCounts()
	srv.setItems([]mockASTrack{t2, t1})

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	jobs2 := waitForJobsDone(t, eng, 10*time.Second)
	if jobs2[0].Status != syncer.JobCompleted || jobs2[0].FilesCopied != 0 || jobs2[0].FilesSkipped != 2 || jobs2[0].FilesDeleted != 0 {
		t.Fatalf("expected 0 copied, 2 skipped, 0 deleted on swap, got %+v", jobs2[0])
	}
	if srv.streamCount("t1") != 0 || srv.streamCount("t2") != 0 {
		t.Fatalf("expected 0 downloads on swap, got t1=%d t2=%d", srv.streamCount("t1"), srv.streamCount("t2"))
	}

	plDir := filepath.Join(devDir, "Music", "SwapList")
	b1, err := os.ReadFile(filepath.Join(plDir, "001.  SameArtist - Same.flac"))
	if err != nil || string(b1) != "second-body" {
		t.Fatalf("001 content = %q, err=%v; want second-body", string(b1), err)
	}
	b2, err := os.ReadFile(filepath.Join(plDir, "002.  SameArtist - Same.flac"))
	if err != nil || string(b2) != "first-body" {
		t.Fatalf("002 content = %q, err=%v; want first-body", string(b2), err)
	}
}

func TestAudioStreamPlaylistAdditiveRename(t *testing.T) {
	t1 := mockASTrack{ID: "t1", Filename: "one.flac", Title: "One", Artist: "ArtistA", UpdatedAt: "2026-01-01T00:00:00Z", Body: []byte("one")}
	tNew := mockASTrack{ID: "t0", Filename: "zero.flac", Title: "Zero", Artist: "ArtistZ", UpdatedAt: "2026-01-02T00:00:00Z", Body: []byte("zero")}

	srv := newMockASServer("AddList", []mockASTrack{t1})
	defer srv.srv.Close()

	_, eng, dev, _, devDir := setupAudioStreamPlaylistSync(t, srv, config.SyncAdditive)

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	waitForJobsDone(t, eng, 10*time.Second)

	srv.resetCounts()
	srv.setItems([]mockASTrack{tNew, t1})

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	jobs2 := waitForJobsDone(t, eng, 10*time.Second)
	if jobs2[0].Status != syncer.JobCompleted || jobs2[0].FilesCopied != 1 || jobs2[0].FilesSkipped != 1 {
		t.Fatalf("expected copied=1 skipped=1, got %+v", jobs2[0])
	}
	if srv.streamCount("t1") != 0 {
		t.Fatalf("expected t1 not redownloaded in additive mode, got %d", srv.streamCount("t1"))
	}

	entries, err := os.ReadDir(filepath.Join(devDir, "Music", "AddList"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 files without duplicates, got %d", len(entries))
	}
}

func TestAudioStreamPlaylistShiftedAndModifiedRedownloads(t *testing.T) {
	t1 := mockASTrack{ID: "t1", Filename: "one.flac", Title: "One", Artist: "ArtistA", UpdatedAt: "2026-01-01T00:00:00Z", Body: []byte("one-v1")}
	t2 := mockASTrack{ID: "t2", Filename: "two.flac", Title: "Two", Artist: "ArtistB", UpdatedAt: "2026-01-01T00:00:00Z", Body: []byte("two-v1")}
	tNew := mockASTrack{ID: "t0", Filename: "zero.flac", Title: "Zero", Artist: "ArtistZ", UpdatedAt: "2026-01-02T00:00:00Z", Body: []byte("zero")}

	srv := newMockASServer("ModList", []mockASTrack{t1, t2})
	defer srv.srv.Close()

	_, eng, dev, _, devDir := setupAudioStreamPlaylistSync(t, srv, config.SyncMirror)

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	waitForJobsDone(t, eng, 10*time.Second)

	srv.resetCounts()
	t1Modified := t1
	t1Modified.UpdatedAt = "2026-01-03T00:00:00Z"
	t1Modified.Body = []byte("one-v2-updated")
	srv.setItems([]mockASTrack{tNew, t1Modified, t2})

	if _, err := eng.SyncDevice(dev.ID); err != nil {
		t.Fatal(err)
	}
	jobs2 := waitForJobsDone(t, eng, 10*time.Second)
	if jobs2[0].Status != syncer.JobCompleted || jobs2[0].FilesCopied != 2 || jobs2[0].FilesSkipped != 1 {
		t.Fatalf("expected copied=2 (t0+t1) skipped=1 (t2), got %+v", jobs2[0])
	}
	if srv.streamCount("t1") != 1 || srv.streamCount("t2") != 0 || srv.streamCount("t0") != 1 {
		t.Fatalf("unexpected stream counts: t0=%d t1=%d t2=%d", srv.streamCount("t0"), srv.streamCount("t1"), srv.streamCount("t2"))
	}

	b, err := os.ReadFile(filepath.Join(devDir, "Music", "ModList", "002.  ArtistA - One.flac"))
	if err != nil || string(b) != "one-v2-updated" {
		t.Fatalf("expected updated content for 002, got %q err=%v", string(b), err)
	}
}

func TestConvertOpusPreservesMetadata(t *testing.T) {
	ff := syncer.DetectFFmpeg("")
	if !ff.Available {
		t.Skip("ffmpeg not installed; skipping opus metadata test")
	}
	ffprobeBin, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not installed; skipping opus metadata test")
	}

	tmpDir := t.TempDir()
	opusPath := filepath.Join(tmpDir, "input.opus")
	mp3Path := filepath.Join(tmpDir, "output.mp3")

	genCmd := exec.Command(
		ff.Path, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "0.1",
		"-metadata", "title=Opus Title",
		"-metadata", "artist=Opus Artist",
		"-metadata", "album=Opus Album",
		"-c:a", "libopus", opusPath,
	)
	syncer.HideCommandWindow(genCmd)
	if out, err := genCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate test opus: %v (%s)", err, string(out))
	}

	written, err := syncer.AtomicConvertFile(
		context.Background(),
		ff.Path,
		opusPath,
		mp3Path,
		config.ConvertMP3,
		192,
		time.Now(),
	)
	if err != nil || written == 0 {
		t.Fatalf("AtomicConvertFile failed: written=%d err=%v", written, err)
	}

	probeCmd := exec.Command(
		ffprobeBin, "-hide_banner", "-loglevel", "error",
		"-show_entries", "format_tags", "-of", "default=nw=1", mp3Path,
	)
	syncer.HideCommandWindow(probeCmd)
	probeOut, err := probeCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe failed: %v (%s)", err, string(probeOut))
	}

	tags := string(probeOut)
	for _, expected := range []string{
		"TAG:title=Opus Title",
		"TAG:artist=Opus Artist",
		"TAG:album=Opus Album",
	} {
		if !strings.Contains(tags, expected) {
			t.Fatalf("expected %q in ffprobe output, got:\n%s", expected, tags)
		}
	}
}

func TestCancelDuringAudioStreamListing(t *testing.T) {
	page2Started := make(chan struct{})
	var once sync.Once

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]string{"sessionId": "tok"})
		case "/v1/audio/":
			if r.URL.Query().Get("page") == "1" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"files": []map[string]any{
						{"id": "1", "filename": "a.flac", "size": 10},
					},
					"count":   2,
					"page":    1,
					"hasNext": true,
				})
				return
			}
			once.Do(func() { close(page2Started) })
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := config.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src, err := store.SaveSource(config.Source{
		Name:    "AS",
		Type:    config.SourceAudioStream,
		Enabled: true,
		AudioStream: &config.AudioStreamConfig{
			BaseURL:  srv.URL,
			Username: "u",
			Password: "p",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := store.SaveDevice(config.Device{
		Name:       "SlowDrive",
		CustomPath: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveMapping(config.SyncMapping{
		SourceID:        src.ID,
		DeviceID:        dev.ID,
		Enabled:         true,
		SyncMode:        config.SyncAdditive,
		FolderStructure: config.StructurePreserve,
	}); err != nil {
		t.Fatal(err)
	}

	watcher := devices.NewWatcher(store, time.Hour, nil)
	eng := syncer.NewEngine(store, watcher, nil, nil)
	jobID, err := eng.SyncDevice(dev.ID)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-page2Started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for page 2 listing request")
	}

	eng.CancelJob(jobID)
	jobs := waitForJobsDone(t, eng, 3*time.Second)
	if len(jobs) != 1 || jobs[0].Status != syncer.JobCancelled {
		t.Fatalf("expected JobCancelled, got %+v", jobs)
	}
}

func TestSweepStaleTempFilesCtxCancel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stale"+syncer.TempSuffix), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := syncer.SweepStaleTempFilesCtx(ctx, dir); err == nil {
		t.Fatal("expected context.Canceled error")
	}
	if _, err := os.Stat(filepath.Join(dir, "stale"+syncer.TempSuffix)); err != nil {
		t.Fatalf("expected stale file to remain untouched when cancelled: %v", err)
	}
}
