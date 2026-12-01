package tests

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cymatic-sync/internal/cli"
	"cymatic-sync/internal/config"
	"cymatic-sync/internal/devices"
	"cymatic-sync/internal/sources"
	"cymatic-sync/internal/syncer"
	"cymatic-sync/internal/updater"
)

func newTestRunner(t *testing.T, input string) (*cli.Runner, *bytes.Buffer, *bytes.Buffer, string) {
	t.Helper()
	cfgDir := t.TempDir()
	var out, errBuf bytes.Buffer
	r := &cli.Runner{
		In:        strings.NewReader(input),
		Out:       &out,
		Err:       &errBuf,
		Version:   "0.2.4",
		ConfigDir: cfgDir,
		NoColor:   true,
		DetectFFmpeg: func(string) syncer.FFmpegStatus {
			return syncer.FFmpegStatus{Available: true, Path: "ffmpeg"}
		},
	}
	return r, &out, &errBuf, cfgDir
}

func TestShouldRunCLI(t *testing.T) {
	t.Setenv("MYGO_GENERATE", "")

	if cli.ShouldRunCLI(nil) {
		t.Fatal("expected false for empty args")
	}
	if cli.ShouldRunCLI([]string{"-psn_0_12345"}) {
		t.Fatal("expected false for macOS launch services -psn_ arg")
	}
	if cli.ShouldRunCLI([]string{cli.StartMinimizedFlag}) {
		t.Fatal("expected false for --start-minimized")
	}
	if !cli.HasStartMinimizedFlag([]string{"-psn_0_12345", cli.StartMinimizedFlag}) {
		t.Fatal("expected Hascli.StartMinimizedFlag to be true")
	}
	if !cli.ShouldRunCLI([]string{"--version"}) {
		t.Fatal("expected true for --version")
	}
	if !cli.ShouldRunCLI([]string{"add", "source"}) {
		t.Fatal("expected true for add source")
	}

	t.Setenv("MYGO_GENERATE", "src/mygo.ts")
	if cli.ShouldRunCLI([]string{"--version"}) {
		t.Fatal("expected false when MYGO_GENERATE is set")
	}
}

func TestVersionHelpAndUnknownCommands(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"-v"}, {"-V"}, {"--version"}} {
		r, out, errBuf, _ := newTestRunner(t, "")
		code := r.Run(args)
		if code != 0 {
			t.Fatalf("args %v: exit=%d stderr=%s", args, code, errBuf.String())
		}
		if strings.TrimSpace(out.String()) != "audiosync v0.2.4" {
			t.Fatalf("args %v: got %q", args, out.String())
		}
	}

	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {"help", "start"}, {"help", "update"}, {"help", "config"}, {"help", "add"}, {"help", "add", "source"}, {"help", "add", "device"}, {"help", "add", "rule"}, {"help", "edit"}, {"help", "edit", "source"}, {"help", "edit", "device"}, {"help", "edit", "rule"}, {"help", "list"}} {
		r, out, errBuf, _ := newTestRunner(t, "")
		code := r.Run(args)
		if code != 0 {
			t.Fatalf("help %v: exit=%d stderr=%s", args, code, errBuf.String())
		}
		if out.Len() == 0 {
			t.Fatalf("help %v produced empty output", args)
		}
	}

	r, _, errBuf, _ := newTestRunner(t, "")
	if code := r.Run([]string{"bogus"}); code != 2 {
		t.Fatalf("unknown command: exit=%d, want 2", code)
	}
	if !strings.Contains(errBuf.String(), "unknown command") {
		t.Fatalf("expected unknown command message, got %q", errBuf.String())
	}
}

func TestAddSourceAllTypes(t *testing.T) {
	t.Run("audiostream with test and playlist", func(t *testing.T) {
		// 1=AudioStream, name, url, user, pass, test=y, playlist=2
		in := "1\nMy AudioStream\nhttp://music.local:3000\nalice\nsuper-secret-pass\ny\n2\n"
		r, _, errBuf, cfgDir := newTestRunner(t, in)
		r.TestSource = func(_ context.Context, src config.Source, _ []string) (sources.ConnectionInfo, error) {
			return sources.ConnectionInfo{OK: true, Message: "Connected (42 tracks)"}, nil
		}
		r.ListPlaylists = func(_ context.Context, src config.Source, _ []string) ([]sources.PlaylistOption, error) {
			return []sources.PlaylistOption{{ID: "pl-1", Name: "Favorites", Count: 12}}, nil
		}

		if code := r.Run([]string{"add", "source"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		store, _ := config.OpenStore(cfgDir)
		srcs := store.Sources()
		if len(srcs) != 1 || srcs[0].Type != config.SourceAudioStream || srcs[0].AudioStream.PlaylistID != "pl-1" {
			t.Fatalf("unexpected sources: %+v", srcs)
		}
	})

	t.Run("subsonic with advanced options", func(t *testing.T) {
		// 2=Subsonic, name, url, user, pass, adv=y, legacy=y, fallback=n, test=n
		in := "2\nNavidrome\nhttps://nav.example.com\nbob\npw123\ny\ny\nn\nn\n"
		r, _, errBuf, cfgDir := newTestRunner(t, in)
		if code := r.Run([]string{"add", "source"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		store, _ := config.OpenStore(cfgDir)
		srcs := store.Sources()
		if len(srcs) != 1 || !srcs[0].Subsonic.LegacyAuth || srcs[0].Subsonic.UseStreamFallback {
			t.Fatalf("unexpected subsonic: %+v", srcs)
		}
	})

	t.Run("jellyfin with API key", func(t *testing.T) {
		// 3=Jellyfin, name, url, auth=1(apikey), key, test=n
		in := "3\nHome Jellyfin\nhttp://localhost:8096\n1\njf-secret-api-key\nn\n"
		r, _, errBuf, cfgDir := newTestRunner(t, in)
		if code := r.Run([]string{"add", "source"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		store, _ := config.OpenStore(cfgDir)
		srcs := store.Sources()
		if len(srcs) != 1 || srcs[0].Jellyfin.APIKey != "jf-secret-api-key" {
			t.Fatalf("unexpected jellyfin: %+v", srcs)
		}
	})

	t.Run("local folder", func(t *testing.T) {
		musicDir := t.TempDir()
		// 4=Local, name, path, recursive=y, audioOnly=y, sidecars=n, test=n
		in := "4\nFLAC Library\n" + musicDir + "\ny\ny\nn\nn\n"
		r, _, errBuf, cfgDir := newTestRunner(t, in)
		if code := r.Run([]string{"add", "source"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		store, _ := config.OpenStore(cfgDir)
		srcs := store.Sources()
		if len(srcs) != 1 || srcs[0].Local.Path != musicDir || !srcs[0].Local.Recursive {
			t.Fatalf("unexpected local: %+v", srcs)
		}
	})

	t.Run("smb share", func(t *testing.T) {
		// 5=SMB, name, host, port, share, sub, user, pass, domain, audioOnly=y, sidecars=y, test=n
		in := "5\nNAS Music\n192.168.1.50\n445\nmusic\nLossless\nnasuser\nnaspass\nWORKGROUP\ny\ny\nn\n"
		r, _, errBuf, cfgDir := newTestRunner(t, in)
		if code := r.Run([]string{"add", "source"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		store, _ := config.OpenStore(cfgDir)
		srcs := store.Sources()
		if len(srcs) != 1 || srcs[0].SMB.Host != "192.168.1.50" || !srcs[0].SMB.IncludeSidecars {
			t.Fatalf("unexpected smb: %+v", srcs)
		}
	})

	t.Run("failed connection declined does not save", func(t *testing.T) {
		// 1=AudioStream, name, url, user, pass, test=y, saveAnyway=n
		in := "1\nBad Server\nhttp://localhost:3000\nalice\npw\ny\nn\n"
		r, _, _, cfgDir := newTestRunner(t, in)
		r.TestSource = func(_ context.Context, _ config.Source, _ []string) (sources.ConnectionInfo, error) {
			return sources.ConnectionInfo{OK: false, Message: "connection refused"}, nil
		}
		if code := r.Run([]string{"add", "source"}); code != 130 {
			t.Fatalf("expected 130, got %d", code)
		}
		store, _ := config.OpenStore(cfgDir)
		if len(store.Sources()) != 0 {
			t.Fatalf("expected 0 saved sources, got %d", len(store.Sources()))
		}
	})
}

func TestAddDeviceUSBAndFolder(t *testing.T) {
	t.Run("detected USB drive writes marker and saves", func(t *testing.T) {
		usbMount := t.TempDir()
		// 1=detected drive, name, autoSync=y
		in := "1\nWalkman SD\ny\n"
		r, _, errBuf, cfgDir := newTestRunner(t, in)
		r.DetectVolumes = func() ([]devices.DetectedVolume, error) {
			return []devices.DetectedVolume{{
				MountPath:    usbMount,
				VolumeLabel:  "WALKMAN",
				VolumeSerial: "1234-ABCD",
				BusType:      "USB",
				TotalBytes:   64 << 30,
				FreeBytes:    32 << 30,
				Removable:    true,
			}}, nil
		}

		if code := r.Run([]string{"add", "device"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		store, _ := config.OpenStore(cfgDir)
		devs := store.Devices()
		if len(devs) != 1 || devs[0].Name != "Walkman SD" || devs[0].VolumeSerial != "1234-ABCD" || devs[0].MarkerID == "" {
			t.Fatalf("unexpected devices: %+v", devs)
		}
		if m, ok := devices.ReadDeviceMarker(usbMount); !ok || m.MarkerID != devs[0].MarkerID {
			t.Fatalf("expected marker file on USB mount, got ok=%v m=%+v", ok, m)
		}
	})

	t.Run("local folder creates missing dir and saves", func(t *testing.T) {
		targetDir := filepath.Join(t.TempDir(), "MyDAP")
		// 1=Local folder (no USB detected), path, create=y, name, autoSync=n
		in := "1\n" + targetDir + "\ny\nMy DAP Folder\nn\n"
		r, _, errBuf, cfgDir := newTestRunner(t, in)
		r.DetectVolumes = func() ([]devices.DetectedVolume, error) { return nil, nil }

		if code := r.Run([]string{"add", "device"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		if info, err := os.Stat(targetDir); err != nil || !info.IsDir() {
			t.Fatalf("expected targetDir to be created: %v", err)
		}
		store, _ := config.OpenStore(cfgDir)
		devs := store.Devices()
		if len(devs) != 1 || devs[0].CustomPath != targetDir || devs[0].AutoSync {
			t.Fatalf("unexpected devices: %+v", devs)
		}
	})
}

func TestAddRuleAndList(t *testing.T) {
	t.Run("rule with filtered artists and transcoding", func(t *testing.T) {
		// Pre-populate source and device.
		cfgDir := t.TempDir()
		store, err := config.OpenStore(cfgDir)
		if err != nil {
			t.Fatal(err)
		}
		src, _ := store.SaveSource(config.Source{
			Name:    "Secret Source",
			Type:    config.SourceAudioStream,
			Enabled: true,
			AudioStream: &config.AudioStreamConfig{
				BaseURL:  "http://localhost:3000",
				Username: "alice",
				Password: "do-not-print-this-password",
			},
		})
		devDir := t.TempDir()
		dev, _ := store.SaveDevice(config.Device{
			Name:          "DAP",
			CustomPath:    devDir,
			LastMountPath: devDir,
			AutoSync:      true,
		})

		// source=1, device=1, subdir=/, scope=2(artists), pick=1,2, mode=2(additive), layout=2(artist-album), conv=3(opus), bitrate=3(192), skip=y, save=y
		in := "1\n1\n/\n2\n1,2\n2\n2\n3\n3\ny\ny\n"
		var out, errBuf bytes.Buffer
		r := &cli.Runner{
			In:           strings.NewReader(in),
			Out:          &out,
			Err:          &errBuf,
			Version:      "0.2.4",
			ConfigDir:    cfgDir,
			NoColor:      true,
			DetectFFmpeg: func(string) syncer.FFmpegStatus { return syncer.FFmpegStatus{Available: true, Path: "ffmpeg"} },
			BuildCatalog: func(_ context.Context, _ config.Source, _ []string) (sources.SourceCatalog, error) {
				return sources.SourceCatalog{
					Artists: []sources.CatalogItem{
						{ID: "a1", Name: "higma", Count: 10},
						{ID: "a2", Name: "Nujabes", Count: 25},
					},
				}, nil
			},
		}

		if code := r.Run([]string{"add", "rule"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}

		reloaded, _ := config.OpenStore(cfgDir)
		mappings := reloaded.Mappings()
		if len(mappings) != 1 {
			t.Fatalf("expected 1 mapping, got %d", len(mappings))
		}
		m := mappings[0]
		if m.SourceID != src.ID || m.DeviceID != dev.ID || m.TargetSubDir != "" ||
			m.FilterType != config.FilterArtists || len(m.FilterValues) != 2 ||
			m.SyncMode != config.SyncAdditive || m.FolderStructure != config.StructureArtistAlbum ||
			m.ConvertFormat != config.ConvertOpus || m.ConvertBitrate != 192 {
			t.Fatalf("unexpected mapping: %+v", m)
		}

		// Verify list output shows items and never leaks secrets.
		out.Reset()
		if code := r.Run([]string{"list"}); code != 0 {
			t.Fatalf("list exit=%d stderr=%s", code, errBuf.String())
		}
		listOut := out.String()
		if !strings.Contains(listOut, "Secret Source") || !strings.Contains(listOut, "DAP") || !strings.Contains(listOut, "connected") {
			t.Fatalf("unexpected list output:\n%s", listOut)
		}
		if strings.Contains(listOut, "do-not-print-this-password") {
			t.Fatalf("list output leaked password!")
		}
	})

	t.Run("rule inline prerequisite creation when empty", func(t *testing.T) {
		srcDir := t.TempDir()
		devDir := t.TempDir()
		// Confirm add source=y -> 4(Local), name, path, rec=y, audio=y, sidecars=n, test=n
		// Confirm add device=y -> 1(Local folder), path, name, auto=y
		// Rule: src=1, dev=1, subdir=Music, scope=1(all), mode=1(mirror), layout=1(preserve), conv=1(keep), save=y
		in := strings.Join([]string{
			"y", "4", "My Music", srcDir, "y", "y", "n", "n",
			"y", "1", devDir, "My Player", "y",
			"1", "1", "Music", "1", "1", "1", "1", "y",
		}, "\n") + "\n"

		r, _, errBuf, cfgDir := newTestRunner(t, in)
		r.DetectVolumes = func() ([]devices.DetectedVolume, error) { return nil, nil }

		if code := r.Run([]string{"add", "rule"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}

		store, _ := config.OpenStore(cfgDir)
		if len(store.Sources()) != 1 || len(store.Devices()) != 1 || len(store.Mappings()) != 1 {
			t.Fatalf("expected 1 source, 1 device, 1 rule; got %d, %d, %d",
				len(store.Sources()), len(store.Devices()), len(store.Mappings()))
		}
	})

	t.Run("top-level add menu and EOF cancellation", func(t *testing.T) {
		// Top-level add -> 1(source), then EOF immediately -> exit 130.
		r, _, _, cfgDir := newTestRunner(t, "1\n")
		if code := r.Run([]string{"add"}); code != 130 {
			t.Fatalf("expected 130 on cancel, got %d", code)
		}
		store, _ := config.OpenStore(cfgDir)
		if len(store.Sources()) != 0 {
			t.Fatalf("expected no sources saved on cancel")
		}
	})
}

func TestEditSourceDeviceAndRule(t *testing.T) {
	t.Run("edit source preserves password when unchanged", func(t *testing.T) {
		cfgDir := t.TempDir()
		store, err := config.OpenStore(cfgDir)
		if err != nil {
			t.Fatal(err)
		}
		orig, _ := store.SaveSource(config.Source{
			Name:    "Old Navidrome",
			Type:    config.SourceSubsonic,
			Enabled: true,
			Subsonic: &config.SubsonicConfig{
				BaseURL:           "https://old.example.com",
				Username:          "alice",
				Password:          "keep-this-secret",
				UseStreamFallback: true,
			},
		})

		// pick=1, name, enabled=n, url, user, changePass=n, legacy=y, fallback=y, test=n
		in := strings.Join([]string{
			"1", "New Navidrome", "n", "https://new.example.com", "bob", "n", "y", "y", "n",
		}, "\n") + "\n"
		var out, errBuf bytes.Buffer
		r := &cli.Runner{
			In:        strings.NewReader(in),
			Out:       &out,
			Err:       &errBuf,
			Version:   "0.2.4",
			ConfigDir: cfgDir,
			NoColor:   true,
		}

		if code := r.Run([]string{"edit", "source"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		if strings.Contains(out.String(), "keep-this-secret") {
			t.Fatalf("output leaked password!")
		}

		reloaded, _ := config.OpenStore(cfgDir)
		got, ok := reloaded.GetSource(orig.ID)
		if !ok {
			t.Fatal("source missing after edit")
		}
		if got.Name != "New Navidrome" || got.Enabled || got.Subsonic.BaseURL != "https://new.example.com" ||
			got.Subsonic.Username != "bob" || got.Subsonic.Password != "keep-this-secret" || !got.Subsonic.LegacyAuth {
			t.Fatalf("unexpected edited source: %+v", got)
		}
	})

	t.Run("edit device renames USB and updates folder path", func(t *testing.T) {
		cfgDir := t.TempDir()
		store, _ := config.OpenStore(cfgDir)
		usbMount := t.TempDir()
		_ = devices.WriteDeviceMarker(usbMount, "marker-1", "Old USB")
		usbDev, _ := store.SaveDevice(config.Device{
			Name:          "Old USB",
			VolumeSerial:  "AAAA-BBBB",
			MarkerID:      "marker-1",
			LastMountPath: usbMount,
			AutoSync:      true,
		})
		oldFolder := t.TempDir()
		newFolder := filepath.Join(t.TempDir(), "UpdatedFolder")
		folderDev, _ := store.SaveDevice(config.Device{
			Name:          "Folder Target",
			CustomPath:    oldFolder,
			LastMountPath: oldFolder,
			AutoSync:      false,
		})

		// 1) Edit USB device (pick=1, name="Walkman", autoSync=n)
		in1 := "1\nWalkman\nn\n"
		var out1, err1 bytes.Buffer
		r1 := &cli.Runner{
			In:        strings.NewReader(in1),
			Out:       &out1,
			Err:       &err1,
			Version:   "0.2.4",
			ConfigDir: cfgDir,
			NoColor:   true,
			DetectVolumes: func() ([]devices.DetectedVolume, error) {
				return []devices.DetectedVolume{{
					MountPath:    usbMount,
					VolumeSerial: "AAAA-BBBB",
					MarkerID:     "marker-1",
				}}, nil
			},
		}
		if code := r1.Run([]string{"device", "edit"}); code != 0 {
			t.Fatalf("usb edit exit=%d stderr=%s", code, err1.String())
		}
		reloaded, _ := config.OpenStore(cfgDir)
		gotUSB, _ := reloaded.GetDevice(usbDev.ID)
		if gotUSB.Name != "Walkman" || gotUSB.AutoSync {
			t.Fatalf("unexpected USB device: %+v", gotUSB)
		}
		if m, ok := devices.ReadDeviceMarker(usbMount); !ok || m.Name != "Walkman" {
			t.Fatalf("expected updated marker name Walkman, got ok=%v m=%+v", ok, m)
		}

		// 2) Edit folder device (pick=2, name="New Folder", path=newFolder, create=y, autoSync=y)
		in2 := "2\nNew Folder\n" + newFolder + "\ny\ny\n"
		var out2, err2 bytes.Buffer
		r2 := &cli.Runner{
			In:        strings.NewReader(in2),
			Out:       &out2,
			Err:       &err2,
			Version:   "0.2.4",
			ConfigDir: cfgDir,
			NoColor:   true,
			DetectVolumes: func() ([]devices.DetectedVolume, error) { return nil, nil },
		}
		if code := r2.Run([]string{"edit", "device"}); code != 0 {
			t.Fatalf("folder edit exit=%d stderr=%s", code, err2.String())
		}
		reloaded2, _ := config.OpenStore(cfgDir)
		gotFolder, _ := reloaded2.GetDevice(folderDev.ID)
		if gotFolder.Name != "New Folder" || gotFolder.CustomPath != newFolder || !gotFolder.AutoSync {
			t.Fatalf("unexpected folder device: %+v", gotFolder)
		}
	})

	t.Run("edit rule keeps filter selection and updates layout/audio", func(t *testing.T) {
		cfgDir := t.TempDir()
		store, _ := config.OpenStore(cfgDir)
		src, _ := store.SaveSource(config.Source{Name: "Src", Type: config.SourceLocal, Enabled: true, Local: &config.LocalConfig{Path: t.TempDir()}})
		dev, _ := store.SaveDevice(config.Device{Name: "Dev", CustomPath: t.TempDir()})
		origRule, _ := store.SaveMapping(config.SyncMapping{
			SourceID:        src.ID,
			DeviceID:        dev.ID,
			TargetSubDir:    "Music",
			SyncMode:        config.SyncMirror,
			FolderStructure: config.StructurePreserve,
			FilterType:      config.FilterArtists,
			FilterValues:    []string{"Nujabes"},
			FilterLabels:    []string{"Nujabes"},
			Enabled:         true,
		})

		// Top-level `edit` -> 3(rule), pick=1, src=1, dev=1, subdir=Audio, enabled=n, scope=2(artists), keep=y, mode=2(additive), layout=5(flat), conv=2(mp3), bitrate=2(256), skip=y, save=y
		in := "3\n1\n1\n1\nAudio\nn\n2\ny\n2\n5\n2\n2\ny\ny\n"
		var out, errBuf bytes.Buffer
		r := &cli.Runner{
			In:           strings.NewReader(in),
			Out:          &out,
			Err:          &errBuf,
			Version:      "0.2.4",
			ConfigDir:    cfgDir,
			NoColor:      true,
			DetectFFmpeg: func(string) syncer.FFmpegStatus { return syncer.FFmpegStatus{Available: true, Path: "ffmpeg"} },
		}
		if code := r.Run([]string{"edit"}); code != 0 {
			t.Fatalf("edit rule exit=%d stderr=%s", code, errBuf.String())
		}

		reloaded, _ := config.OpenStore(cfgDir)
		got, ok := reloaded.GetMapping(origRule.ID)
		if !ok {
			t.Fatal("mapping missing")
		}
		if got.TargetSubDir != "Audio" || got.Enabled || got.FilterType != config.FilterArtists ||
			len(got.FilterValues) != 1 || got.FilterValues[0] != "Nujabes" ||
			got.SyncMode != config.SyncAdditive || got.FolderStructure != config.StructureFlat ||
			got.ConvertFormat != config.ConvertMP3 || got.ConvertBitrate != 256 {
			t.Fatalf("unexpected edited rule: %+v", got)
		}
	})
}

func TestStartAndUpdateCommands(t *testing.T) {
	t.Run("start normal and minimized", func(t *testing.T) {
		var launched []bool
		r, out, errBuf, _ := newTestRunner(t, "")
		r.LaunchApp = func(min bool) error {
			launched = append(launched, min)
			return nil
		}

		if code := r.Run([]string{"start"}); code != 0 {
			t.Fatalf("start exit=%d stderr=%s", code, errBuf.String())
		}
		if code := r.Run([]string{"start", "--minimized"}); code != 0 {
			t.Fatalf("start --minimized exit=%d stderr=%s", code, errBuf.String())
		}
		if code := r.Run([]string{"start", "-m"}); code != 0 {
			t.Fatalf("start -m exit=%d stderr=%s", code, errBuf.String())
		}
		if len(launched) != 3 || launched[0] || !launched[1] || !launched[2] {
			t.Fatalf("unexpected launch calls: %+v", launched)
		}
		if !strings.Contains(out.String(), "minimized to tray") {
			t.Fatalf("expected minimized output, got %q", out.String())
		}

		if code := r.Run([]string{"start", "--bogus"}); code != 2 {
			t.Fatalf("expected exit 2 for unknown start flag, got %d", code)
		}
	})

	t.Run("update up-to-date", func(t *testing.T) {
		r, out, errBuf, _ := newTestRunner(t, "")
		r.CheckUpdate = func(_ context.Context, _ bool) (updater.UpdateState, error) {
			return updater.UpdateState{
				CurrentVersion:  "0.2.4",
				LatestVersion:   "0.2.4",
				Status:          updater.StatusUpToDate,
				UpdateAvailable: false,
			}, nil
		}
		if code := r.Run([]string{"update"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		if !strings.Contains(out.String(), "up to date") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("update check and manual download", func(t *testing.T) {
		r, out, errBuf, _ := newTestRunner(t, "")
		r.CheckUpdate = func(_ context.Context, _ bool) (updater.UpdateState, error) {
			return updater.UpdateState{
				CurrentVersion:  "0.2.4",
				LatestVersion:   "0.3.0",
				Status:          updater.StatusAvailable,
				UpdateAvailable: true,
				CanAutoInstall:  false,
				DownloadURL:     "https://example.com/setup.exe",
				ReleaseNotes:    "Bug fixes",
			}, nil
		}
		if code := r.Run([]string{"update", "--check"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		if !strings.Contains(out.String(), "0.3.0") || !strings.Contains(out.String(), "https://example.com/setup.exe") {
			t.Fatalf("unexpected output: %s", out.String())
		}

		out.Reset()
		if code := r.Run([]string{"update"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, errBuf.String())
		}
		if !strings.Contains(out.String(), "https://example.com/setup.exe") {
			t.Fatalf("expected download URL, got %s", out.String())
		}
	})

	t.Run("update auto-install confirm, cancel, and -y --prerelease", func(t *testing.T) {
		// 1) Decline confirmation -> exit 130
		r1, _, _, _ := newTestRunner(t, "n\n")
		installed := false
		r1.CheckUpdate = func(_ context.Context, _ bool) (updater.UpdateState, error) {
			return updater.UpdateState{
				CurrentVersion:  "0.2.4",
				LatestVersion:   "0.3.0",
				Status:          updater.StatusAvailable,
				UpdateAvailable: true,
				CanAutoInstall:  true,
			}, nil
		}
		r1.InstallUpdate = func(_ context.Context, _ func(updater.UpdateState)) (updater.UpdateState, error) {
			installed = true
			return updater.UpdateState{}, nil
		}
		if code := r1.Run([]string{"update"}); code != 130 {
			t.Fatalf("expected 130 on decline, got %d", code)
		}
		if installed {
			t.Fatal("should not install when declined")
		}

		// 2) -y --prerelease installs without prompting
		r2, out2, err2, _ := newTestRunner(t, "")
		var gotPre bool
		r2.CheckUpdate = func(_ context.Context, pre bool) (updater.UpdateState, error) {
			gotPre = pre
			return updater.UpdateState{
				CurrentVersion:  "0.2.4",
				LatestVersion:   "0.3.0-beta.1",
				Status:          updater.StatusAvailable,
				UpdateAvailable: true,
				CanAutoInstall:  true,
			}, nil
		}
		r2.InstallUpdate = func(_ context.Context, cb func(updater.UpdateState)) (updater.UpdateState, error) {
			if cb != nil {
				cb(updater.UpdateState{Status: updater.StatusDownloading, DownloadedBytes: 512, TotalBytes: 1024, ProgressPct: 50})
			}
			return updater.UpdateState{LatestVersion: "0.3.0-beta.1", Status: updater.StatusReady}, nil
		}
		if code := r2.Run([]string{"update", "-y", "--prerelease"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, err2.String())
		}
		if !gotPre {
			t.Fatal("expected prerelease flag to be passed")
		}
		if !strings.Contains(out2.String(), "Updated AudioSync to v0.3.0-beta.1") {
			t.Fatalf("unexpected output: %s", out2.String())
		}
	})
}

func TestConfigCommand(t *testing.T) {
	r, out, errBuf, cfgDir := newTestRunner(t, "")
	wantPath := filepath.Join(cfgDir, "config.json")

	if code := r.Run([]string{"config"}); code != 0 {
		t.Fatalf("config exit=%d stderr=%s", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != wantPath {
		t.Fatalf("config got %q, want %q", out.String(), wantPath)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("expected config.json to exist: %v", err)
	}

	out.Reset()
	if code := r.Run([]string{"config", "path"}); code != 0 {
		t.Fatalf("config path exit=%d stderr=%s", code, errBuf.String())
	}
	if strings.TrimSpace(out.String()) != wantPath {
		t.Fatalf("config path got %q, want %q", out.String(), wantPath)
	}

	var opened []string
	r.OpenConfig = func(p string) error {
		opened = append(opened, p)
		return nil
	}
	if code := r.Run([]string{"config", "open"}); code != 0 {
		t.Fatalf("config open exit=%d stderr=%s", code, errBuf.String())
	}
	if code := r.Run([]string{"config", "edit"}); code != 0 {
		t.Fatalf("config edit exit=%d stderr=%s", code, errBuf.String())
	}
	if len(opened) != 2 || opened[0] != wantPath || opened[1] != wantPath {
		t.Fatalf("unexpected opened paths: %+v", opened)
	}

	if code := r.Run([]string{"config", "bogus"}); code != 2 {
		t.Fatalf("expected exit 2 for unknown config action, got %d", code)
	}
}
