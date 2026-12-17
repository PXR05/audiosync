package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"audiosync/internal/app"
	"audiosync/internal/config"
	"audiosync/internal/devices"
	"audiosync/internal/sources"
	"audiosync/internal/syncer"
	"audiosync/internal/updater"
	"github.com/egoist/mygo/ui"
)

func newTester(view func(*ui.Context), w, h int) *ui.Tester {
	tt := ui.NewTester(view, w, h)
	if os.Getenv("AUDIOSYNC_SCREENSHOTS") == "" {
		tt.SetScale(0.25)
		tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	} else {
		tt.SetScale(2)
	}
	return tt
}

func saveShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("AUDIOSYNC_SCREENSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func exampleScreen() *Screen {
	s := &Screen{}
	s.Config.Settings = config.DefaultSettings()
	for i, name := range []string{"Navidrome", "NAS Lossless", "Local FLAC"} {
		s.Config.Sources = append(s.Config.Sources, config.Source{
			ID:      name,
			Name:    name,
			Enabled: true,
			Type:    []config.SourceType{config.SourceSubsonic, config.SourceSMB, config.SourceLocal}[i],
		})
	}
	for i, name := range []string{"Walkman NW-A306", "Car USB", "HiBy R4 SD"} {
		d := config.Device{ID: name, Name: name}
		s.Config.Devices = append(s.Config.Devices, d)
		s.Statuses = append(s.Statuses, devices.DeviceStatus{
			Device:     d,
			Connected:  i < 2,
			TotalBytes: 64 << 30,
			FreeBytes:  []uint64{48 << 30, 19 << 30, 0}[i],
		})
	}
	for i, dir := range []string{"Music", "Lossless", "Road", "Playlists"} {
		m := config.SyncMapping{
			ID:              fmt.Sprint(i),
			SourceID:        s.Config.Sources[i%3].ID,
			DeviceID:        s.Config.Devices[max(i-1, 0)].ID,
			Enabled:         true,
			TargetSubDir:    dir,
			SyncMode:        config.SyncAdditive,
			FilterType:      config.FilterAll,
			FolderStructure: config.StructurePreserve,
		}
		if i == 0 {
			m.ConvertFormat = config.ConvertOpus
			m.ConvertBitrate = 192
		}
		if i == 2 {
			m.ConvertFormat = config.ConvertMP3
			m.ConvertBitrate = 320
		}
		s.Config.Mappings = append(s.Config.Mappings, m)
	}
	s.Config.Sources[0].Subsonic = &config.SubsonicConfig{BaseURL: "https://music.home.local"}
	s.Config.Sources[1].SMB = &config.SMBConfig{Host: "nas.local", Share: "music"}
	s.Config.Sources[2].Local = &config.LocalConfig{Path: "D:/Music/Library"}
	for i := range s.Config.Mappings {
		m := &s.Config.Mappings[i]
		m.FolderStructure = config.StructureArtistAlbum
		if i > 1 {
			m.FolderStructure = config.StructurePlaylistTrack
		}
		m.FilterType = config.FilterPlaylists
		m.FilterValues = []string{"1"}
		m.FilterLabels = []string{"Favorites"}
		if i == 1 {
			m.FilterType = config.FilterAlbums
			m.FilterValues = make([]string, 6)
			m.FilterLabels = nil
		}
		if i == 2 {
			m.FilterLabels = []string{"Driving"}
		}
		if i == 3 {
			m.FilterValues = make([]string, 4)
			m.FilterLabels = nil
		}
	}
	s.Jobs = []syncer.SyncJob{{
		ID:              "job",
		DeviceID:        "Walkman NW-A306",
		DeviceName:      "Walkman NW-A306",
		MappingID:       "0",
		ActiveTransfers: make([]syncer.ActiveTransfer, 3),
		FilesDone:       142,
		FilesTotal:      218,
		SpeedBPS:        28 << 20,
		Status:          syncer.JobSyncing,
	}}
	return s
}

func TestDashboard(t *testing.T) {
	for _, mode := range []string{"dark", "light"} {
		s := exampleScreen()
		s.Config.Settings.Theme = mode
		tt := newTester(s.View, 1120, 760)
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		if !tt.HasText("In progress") || jobProgress(s.Jobs[0]) < 0.65 {
			t.Fatalf("missing live progress in %s", mode)
		}
		saveShot(t, tt, "screenshot-"+mode+".png")

		s.Jobs = nil
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		if !tt.HasText("Sync now") {
			t.Fatal("missing standby display")
		}
		for _, name := range []string{
			"AudioSync — Settings",
			"Back to Home",
			"Activity & logs",
			"Close",
			"Navidrome",
			"Close",
			"Car USB",
			"Close",
			"New rule",
			"Close",
		} {
			if err := tt.Click(name); err != nil {
				t.Fatalf("%s (%s): %v", name, mode, err)
			}
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
		}
	}
}

func TestDiscardSource(t *testing.T) {
	s := exampleScreen()
	s.Config.Sources[0].Subsonic = &config.SubsonicConfig{Username: "before"}
	s.openSourceDialog(&s.Config.Sources[0])
	s.sourceForm.source.Subsonic.Username = "after"
	s.closeModal()
	if s.Config.Sources[0].Subsonic.Username != "before" {
		t.Fatal("discarded settings leaked")
	}
}

func TestRuleDialog(t *testing.T) {
	s := exampleScreen()
	s.Config.Settings.Theme = "dark"
	s.navigate(pageRules)
	tt := newTester(s.View, 1120, 760)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Advance(250 * time.Millisecond)
	}
	click("New rule")
	if s.modal != modalRule || s.page != pageRules || !tt.HasText("New sync rule") {
		t.Fatal("missing rule dialog")
	}
	saveShot(t, tt, "rule-dialog.png")
	for i, tab := range []string{"Content", "Layout", "Audio", "Destination"} {
		click(tab)
		if s.ruleForm.tab != (i+1)%4 {
			t.Fatalf("tab %s did not open", tab)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	if s.modal != "" || s.page != pageRules {
		t.Fatal("Escape did not restore the expanded list")
	}
	click("New rule")
	tt.ClickAt(15, 15)
	tt.Advance(250 * time.Millisecond)
	if s.modal != "" || s.page != pageRules {
		t.Fatal("backdrop click leaked to the title bar")
	}
}

func TestScreenshotsExtra(t *testing.T) {
	if os.Getenv("AUDIOSYNC_SCREENSHOTS") == "" {
		t.Skip("set AUDIOSYNC_SCREENSHOTS to render extra screenshots")
	}
	s := exampleScreen()
	s.Config.Settings.Theme = "dark"
	s.navigate(pageSettings)
	tt := newTester(s.View, 1120, 760)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "settings-dark.png")

	s.navigate(pageDevices)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "devices-dark.png")

	s.navigate(pageOverview)
	s.openSourceDialog(nil)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "source-dialog.png")

	s.openOnboarding()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "onboarding-step0.png")

	// Empty Connected devices pane (full-height dot grid)
	s = exampleScreen()
	s.Config.Settings.Theme = "dark"
	s.Jobs = nil
	for i := range s.Statuses {
		s.Statuses[i].Connected = false
	}
	tt = newTester(s.View, 1120, 760)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "empty-devices.png")

	// Rule dialog Content tab (All -> full-height dot grid)
	s.openRuleDialog(nil)
	s.ruleForm.tab = 1
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "rule-content-all.png")

	// Rule dialog Content tab (Playlists -> checked item left bar)
	s.ruleForm.mapping.FilterType = config.FilterPlaylists
	s.ruleForm.loadedSrcID = s.ruleForm.mapping.SourceID
	s.ruleForm.catalog.Playlists = []sources.CatalogItem{
		{ID: "p1", Name: "40mP; Kaguya(cv.Yuko Natsuyoshi); Cosmic Princess Kaguya!", Count: 1},
		{ID: "p2", Name: "Favorites", Count: 24},
	}
	s.ruleForm.mapping.FilterValues = []string{"p1"}
	s.ruleForm.mapping.FilterLabels = []string{"40mP"}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "rule-content-list.png")

	// Rule dialog Content tab (Loading -> custom pixel spinner)
	s.ruleForm.loadingCat = true
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "rule-content-loading.png")
	s.ruleForm.loadingCat = false

	// Empty Activity & logs dialog
	s.Jobs = nil
	s.Logs = nil
	s.openActivityDialog()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	saveShot(t, tt, "activity-empty.png")
}

func TestNativeSave(t *testing.T) {
	store, err := config.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	watcher := devices.NewWatcher(store, time.Hour, nil)
	engine := syncer.NewEngine(store, watcher, nil, nil)
	service := app.NewSyncService(store, watcher, engine, nil, nil)
	updates := make(chan func(), 1)
	s := &Screen{}
	s.Init(service, func(fn func()) { updates <- fn }, store.Snapshot(), updater.UpdateState{})
	tt := newTester(s.View, 900, 700)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("Start setup"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("Local folder"); err != nil {
		t.Fatal(err)
	}
	s.sourceForm.source.Name = "Local"
	s.sourceForm.source.Local.Path = t.TempDir()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("Save & continue"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	select {
	case update := <-updates:
		update()
	case <-time.After(15 * time.Second):
		t.Fatal("save timed out")
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if s.modal != modalSetup || s.wizard.step != 2 || len(store.Sources()) != 1 || s.Config.Sources[0].Name != "Local" {
		t.Fatalf("source not saved: step=%d msg=%s", s.wizard.step, s.message)
	}
}

func TestSmallWindow(t *testing.T) {
	s := exampleScreen()
	s.Config.Settings.FontSize = "xlarge"
	tt := newTester(s.View, 800, 600)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	for _, page := range []string{"Connected devices", "Sources", "Sync rules"} {
		if err := tt.Click(page); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		if err := tt.Click("Back to Home"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
	}
	s.openRuleDialog(&s.Config.Mappings[0])
	s.ruleForm.tab = 1
	s.ruleForm.catalog.Playlists = []sources.CatalogItem{{ID: "a", Name: "One"}, {ID: "b", Name: "Two"}}
	s.ruleForm.loadedSrcID = s.ruleForm.mapping.SourceID
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	s.ruleForm.query = "one"
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	s.ruleForm.query = ""
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
}

func TestSyncNow(t *testing.T) {
	store, err := config.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	from, to := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(from, "track.mp3"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	src, err := store.SaveSource(config.Source{Name: "Test library", Type: config.SourceLocal, Enabled: true, Local: &config.LocalConfig{Path: from, Recursive: true}})
	if err != nil {
		t.Fatal(err)
	}
	device, err := store.SaveDevice(config.Device{Name: "Test player", CustomPath: to})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.SaveMapping(config.SyncMapping{SourceID: src.ID, DeviceID: device.ID, Enabled: true, SyncMode: config.SyncAdditive, FolderStructure: config.StructurePreserve})
	if err != nil {
		t.Fatal(err)
	}
	s := &Screen{}
	updates := make(chan func(), 32)
	publish := func(fn func()) { updates <- fn }
	watcher := devices.NewWatcher(store, time.Hour, nil)
	engine := syncer.NewEngine(store, watcher, func(jobs []syncer.SyncJob) { publish(func() { s.Jobs = jobs }) }, nil)
	defer engine.CancelAll()
	s.Init(app.NewSyncService(store, watcher, engine, nil, nil), publish, store.Snapshot(), updater.UpdateState{})
	s.Statuses, s.Detected = watcher.ScanNow(false)
	tt := newTester(s.View, 1120, 760)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("Sync now"); err != nil {
		t.Fatal(err)
	}
	timeout := time.After(15 * time.Second)
	for s.busy || len(s.Jobs) == 0 || isActiveJob(s.Jobs[0]) {
		select {
		case fn := <-updates:
			fn()
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
		case <-timeout:
			t.Fatalf("sync timed out: %s", s.message)
		}
	}
	if s.Jobs[0].Status != syncer.JobCompleted || !tt.HasText("Sync now") {
		t.Fatalf("unexpected sync result: %+v", s.Jobs[0])
	}
	data, err := os.ReadFile(filepath.Join(to, "track.mp3"))
	if err != nil || string(data) != "fixture" {
		t.Fatalf("check transfer: %v", err)
	}
}
