package cli

import (
	"fmt"
	"strings"
	"time"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/sources"
)

func (r *Runner) addRuleWizard(p *Prompter, store *config.Store, withIntro bool) error {
	if withIntro {
		p.Intro("Add Sync Rule", "Choose what to sync, where it goes, and how it is formatted")
	}

	srcs := store.Sources()
	if len(srcs) == 0 {
		p.Warn("No music sources configured yet.")
		createNow, err := p.Confirm("Add a music source now?", true)
		if err != nil {
			return err
		}
		if !createNow {
			return ErrCancelled
		}
		src, err := r.addSourceAndReturn(p, store, false)
		if err != nil {
			return err
		}
		srcs = []config.Source{src}
	}

	devs := store.Devices()
	if len(devs) == 0 {
		p.Warn("No target devices configured yet.")
		createNow, err := p.Confirm("Add a target device now?", true)
		if err != nil {
			return err
		}
		if !createNow {
			return ErrCancelled
		}
		dev, err := r.addDeviceAndReturn(p, store, false)
		if err != nil {
			return err
		}
		devs = []config.Device{dev}
	}

	srcOpts := make([]Option, len(srcs))
	for i, s := range srcs {
		srcOpts[i] = Option{Value: s.ID, Label: s.Name, Hint: string(s.Type)}
	}
	pickedSrcOpt, err := p.Select("Music source", srcOpts, 0)
	if err != nil {
		return err
	}
	pickedSrc, _ := store.GetSource(pickedSrcOpt.Value)

	devOpts := make([]Option, len(devs))
	for i, d := range devs {
		loc := d.CustomPath
		if loc == "" {
			loc = d.LastMountPath
		}
		devOpts[i] = Option{Value: d.ID, Label: d.Name, Hint: loc}
	}
	pickedDevOpt, err := p.Select("Target device", devOpts, 0)
	if err != nil {
		return err
	}

	targetSubDir, err := p.Text("Target folder on device", "Music", "enter '/' for device root", nil)
	if err != nil {
		return err
	}
	targetSubDir = strings.TrimSpace(targetSubDir)
	if targetSubDir == "/" || targetSubDir == "." {
		targetSubDir = ""
	}
	targetSubDir = strings.Trim(strings.ReplaceAll(targetSubDir, "\\", "/"), "/")

	scopeOpt, err := p.Select("What to sync", []Option{
		{Value: string(config.FilterAll), Label: "All tracks", Hint: "Sync everything from this source"},
		{Value: string(config.FilterArtists), Label: "Specific artists", Hint: "Pick artists from the source"},
		{Value: string(config.FilterAlbums), Label: "Specific albums", Hint: "Pick albums from the source"},
		{Value: string(config.FilterPlaylists), Label: "Specific playlists", Hint: "Pick playlists from the source"},
	}, 0)
	if err != nil {
		return err
	}

	filterType := config.SyncFilterType(scopeOpt.Value)
	var filterValues, filterLabels []string
	if filterType != config.FilterAll {
		filterType, filterValues, filterLabels, err = r.pickRuleFilter(p, store, pickedSrc, filterType, nil)
		if err != nil {
			return err
		}
	}

	modeOpt, err := p.Select("Sync mode", []Option{
		{Value: string(config.SyncMirror), Label: "Mirror", Hint: "Remove destination tracks deleted from source"},
		{Value: string(config.SyncAdditive), Label: "Keep all", Hint: "Never delete existing tracks on device"},
	}, 0)
	if err != nil {
		return err
	}

	structOpt, err := p.Select("Folder layout", []Option{
		{Value: string(config.StructurePreserve), Label: "Preserve source layout", Hint: "higma/Beyond/Track.flac"},
		{Value: string(config.StructureArtistAlbum), Label: "Artist / Album / Track", Hint: "higma/Beyond/001.  higma - See you.flac"},
		{Value: string(config.StructureAlbumTrack), Label: "Album / Track", Hint: "Beyond/001.  higma - See you.flac"},
		{Value: string(config.StructurePlaylistTrack), Label: "Playlist / Track", Hint: "Favorites/001.  higma - See you.flac"},
		{Value: string(config.StructureFlat), Label: "Flat", Hint: "001.  higma - See you.flac"},
	}, 0)
	if err != nil {
		return err
	}

	if r.DetectFFmpeg != nil {
		ff := r.DetectFFmpeg(store.Settings().FFmpegPath)
		if ff.Available {
			p.Success("FFmpeg ready (" + ff.Path + ")")
		} else {
			p.StepInfo("FFmpeg not found in PATH — audio conversion requires FFmpeg during sync.")
		}
	}

	convOpt, err := p.Select("Audio conversion", []Option{
		{Value: string(config.ConvertNone), Label: "Keep original format", Hint: "Copy files directly without transcoding"},
		{Value: string(config.ConvertMP3), Label: "MP3", Hint: "Universal compatibility"},
		{Value: string(config.ConvertOpus), Label: "Opus", Hint: "Best quality per megabyte"},
		{Value: string(config.ConvertAAC), Label: "AAC (M4A)", Hint: "Great for Apple & modern players"},
		{Value: string(config.ConvertOGG), Label: "OGG Vorbis", Hint: "Open lossy format"},
		{Value: string(config.ConvertFLAC), Label: "FLAC (Lossless)", Hint: "Lossless compression"},
		{Value: string(config.ConvertWAV), Label: "WAV (PCM)", Hint: "Uncompressed audio"},
	}, 0)
	if err != nil {
		return err
	}

	convFmt := config.AudioConvertFormat(convOpt.Value)
	convBitrate := 0
	skipMatching := true

	if convFmt != config.ConvertNone {
		if isLossyFormat(convFmt) {
			defIdx := 0 // 320 kbps
			if convFmt == config.ConvertOpus || convFmt == config.ConvertOGG {
				defIdx = 2 // 192 kbps
			}
			brOpt, brErr := p.Select("Target bitrate", []Option{
				{Value: "320", Label: "320 kbps", Hint: "Maximum quality"},
				{Value: "256", Label: "256 kbps", Hint: "High quality"},
				{Value: "192", Label: "192 kbps", Hint: "Balanced size & quality"},
				{Value: "128", Label: "128 kbps", Hint: "Compact storage"},
			}, defIdx)
			if brErr != nil {
				return brErr
			}
			_, _ = fmt.Sscanf(brOpt.Value, "%d", &convBitrate)
		}
		skipMatching, err = p.Confirm("Skip files already in target format?", true)
		if err != nil {
			return err
		}
	}

	mapping := config.SyncMapping{
		SourceID:            pickedSrcOpt.Value,
		DeviceID:            pickedDevOpt.Value,
		TargetSubDir:        targetSubDir,
		SyncMode:            config.SyncMode(modeOpt.Value),
		FolderStructure:     config.FolderStructure(structOpt.Value),
		FilterType:          filterType,
		FilterValues:        filterValues,
		FilterLabels:        filterLabels,
		ConvertFormat:       convFmt,
		ConvertBitrate:      convBitrate,
		ConvertSkipMatching: skipMatching,
		Enabled:             true,
	}

	p.Summary(buildRuleSummary(pickedSrcOpt.Label, pickedDevOpt.Label, mapping))

	confirmSave, err := p.Confirm("Save this sync rule?", true)
	if err != nil {
		return err
	}
	if !confirmSave {
		return ErrCancelled
	}

	if _, err := store.SaveMapping(mapping); err != nil {
		return err
	}

	if withIntro {
		p.Outro("Saved sync rule (" + pickedSrcOpt.Label + " -> " + pickedDevOpt.Label + ").")
	} else {
		p.Success("Saved sync rule (" + pickedSrcOpt.Label + " -> " + pickedDevOpt.Label + ").")
	}
	return nil
}

func (r *Runner) pickRuleFilter(
	p *Prompter,
	store *config.Store,
	src config.Source,
	filterType config.SyncFilterType,
	defaultSelected []string,
) (config.SyncFilterType, []string, []string, error) {
	var items []sources.CatalogItem
	var loadErr error

	if r.BuildCatalog != nil {
		p.StepInfo(fmt.Sprintf("Loading %s from \"%s\"...", filterType, src.Name))
		ctx, cancel := r.newTimeoutCtx(30 * time.Second)
		cat, err := r.BuildCatalog(ctx, src, store.Settings().AudioExtensions)
		cancel()
		loadErr = err
		if err == nil {
			switch filterType {
			case config.FilterArtists:
				items = cat.Artists
			case config.FilterAlbums:
				items = cat.Albums
			case config.FilterPlaylists:
				items = cat.Playlists
			}
		}
	}

	if loadErr != nil || len(items) == 0 {
		if loadErr != nil {
			p.Warn("Could not load catalog: " + loadErr.Error())
		} else {
			p.Warn(fmt.Sprintf("No %s found in \"%s\".", filterType, src.Name))
		}
		manual, err := p.Confirm("Enter names manually (comma-separated) instead?", false)
		if err != nil {
			return filterType, nil, nil, err
		}
		if !manual {
			p.StepInfo("Falling back to all tracks.")
			return config.FilterAll, nil, nil, nil
		}
		raw, err := p.Text(fmt.Sprintf("Enter %s (comma-separated)", filterType), "", "leave blank for all tracks", nil)
		if err != nil {
			return filterType, nil, nil, err
		}
		var vals, labels []string
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				vals = append(vals, part)
				labels = append(labels, part)
			}
		}
		if len(vals) == 0 {
			return config.FilterAll, nil, nil, nil
		}
		return filterType, vals, labels, nil
	}

	opts := make([]Option, len(items))
	for i, it := range items {
		hint := fmt.Sprintf("%d tracks", it.Count)
		if it.Subtitle != "" {
			hint = it.Subtitle + " · " + hint
		}
		opts[i] = Option{Value: it.ID, Label: it.Name, Hint: hint}
	}

	picked, err := p.MultiSelectWithDefaults(fmt.Sprintf("Select %s to sync", filterType), opts, defaultSelected)
	if err != nil {
		return filterType, nil, nil, err
	}
	if len(picked) == 0 {
		p.StepInfo("No items selected; syncing all tracks.")
		return config.FilterAll, nil, nil, nil
	}

	vals := make([]string, len(picked))
	labels := make([]string, len(picked))
	for i, o := range picked {
		vals[i] = o.Value
		labels[i] = o.Label
	}
	return filterType, vals, labels, nil
}

func isLossyFormat(fmt config.AudioConvertFormat) bool {
	return fmt == config.ConvertMP3 || fmt == config.ConvertOpus || fmt == config.ConvertAAC || fmt == config.ConvertOGG
}

func buildRuleSummary(srcName, devName string, m config.SyncMapping) [][2]string {
	target := "/"
	if m.TargetSubDir != "" {
		target = "/" + m.TargetSubDir
	}
	scope := "All tracks"
	if m.FilterType != config.FilterAll && len(m.FilterLabels) > 0 {
		if len(m.FilterLabels) <= 3 {
			scope = fmt.Sprintf("%s: %s", m.FilterType, strings.Join(m.FilterLabels, ", "))
		} else {
			scope = fmt.Sprintf("%d %s selected", len(m.FilterLabels), m.FilterType)
		}
	}
	audio := "Keep original"
	if m.ConvertFormat != config.ConvertNone {
		audio = strings.ToUpper(string(m.ConvertFormat))
		if m.ConvertBitrate > 0 && isLossyFormat(m.ConvertFormat) {
			audio += fmt.Sprintf(" (%d kbps)", m.ConvertBitrate)
		}
	}
	return [][2]string{
		{"Source", srcName},
		{"Device", devName},
		{"Target folder", target},
		{"Scope", scope},
		{"Sync mode", string(m.SyncMode)},
		{"Layout", string(m.FolderStructure)},
		{"Audio", audio},
		{"Example path", exampleOutputPath(m)},
	}
}

func exampleOutputPath(m config.SyncMapping) string {
	prefix := ""
	if m.TargetSubDir != "" {
		prefix = m.TargetSubDir + "/"
	}
	ext := "flac"
	if m.ConvertFormat != config.ConvertNone {
		ext = string(m.ConvertFormat)
	}
	switch m.FolderStructure {
	case config.StructureAlbumTrack:
		return prefix + "Beyond/001.  higma - See you." + ext
	case config.StructurePlaylistTrack:
		return prefix + "Favorites/001.  higma - See you." + ext
	case config.StructureArtistAlbum:
		return prefix + "higma/Beyond/001.  higma - See you." + ext
	case config.StructureFlat:
		return prefix + "001.  higma - See you." + ext
	default:
		return prefix + "higma/Beyond/Track." + ext
	}
}
