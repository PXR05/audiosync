package cli

import (
	"fmt"
	"strings"

	"cymatic-sync/internal/config"
)

func (r *Runner) editRuleWizard(p *Prompter, store *config.Store, withIntro bool) error {
	if withIntro {
		p.Intro("Edit Sync Rule", "Update source, device, scope, layout, or conversion")
	}

	mappings := store.Mappings()
	if len(mappings) == 0 {
		p.Warn("No sync rules configured yet.")
		addNow, err := p.Confirm("Create a sync rule now?", true)
		if err != nil {
			return err
		}
		if !addNow {
			return ErrCancelled
		}
		err = r.addRuleWizard(p, store, false)
		if err != nil {
			return err
		}
		if withIntro {
			p.Outro("Setup complete.")
		}
		return nil
	}

	srcs := store.Sources()
	devs := store.Devices()
	if len(srcs) == 0 || len(devs) == 0 {
		return fmt.Errorf("both a source and a device are required to edit rules")
	}

	srcNames := make(map[string]string, len(srcs))
	for _, s := range srcs {
		srcNames[s.ID] = s.Name
	}
	devNames := make(map[string]string, len(devs))
	for _, d := range devs {
		devNames[d.ID] = d.Name
	}

	ruleOpts := make([]Option, len(mappings))
	for i, m := range mappings {
		sn := srcNames[m.SourceID]
		if sn == "" {
			sn = m.SourceID
		}
		dn := devNames[m.DeviceID]
		if dn == "" {
			dn = m.DeviceID
		}
		target := "/"
		if m.TargetSubDir != "" {
			target = "/" + m.TargetSubDir
		}
		state := "enabled"
		if !m.Enabled {
			state = "disabled"
		}
		ruleOpts[i] = Option{
			Value: m.ID,
			Label: fmt.Sprintf("%s %s %s", sn, p.theme.sym.arrow, dn),
			Hint:  fmt.Sprintf("%s · %s · %s", target, m.SyncMode, state),
		}
	}

	pickedRuleOpt, err := p.Select("Select a sync rule to edit", ruleOpts, 0)
	if err != nil {
		return err
	}
	m, _ := store.GetMapping(pickedRuleOpt.Value)

	srcOpts := make([]Option, len(srcs))
	srcDefIdx := 0
	for i, s := range srcs {
		if s.ID == m.SourceID {
			srcDefIdx = i
		}
		srcOpts[i] = Option{Value: s.ID, Label: s.Name, Hint: string(s.Type)}
	}
	pickedSrcOpt, err := p.Select("Music source", srcOpts, srcDefIdx)
	if err != nil {
		return err
	}
	pickedSrc, _ := store.GetSource(pickedSrcOpt.Value)

	devOpts := make([]Option, len(devs))
	devDefIdx := 0
	for i, d := range devs {
		if d.ID == m.DeviceID {
			devDefIdx = i
		}
		loc := d.CustomPath
		if loc == "" {
			loc = d.LastMountPath
		}
		devOpts[i] = Option{Value: d.ID, Label: d.Name, Hint: loc}
	}
	pickedDevOpt, err := p.Select("Target device", devOpts, devDefIdx)
	if err != nil {
		return err
	}

	defSubDir := m.TargetSubDir
	if defSubDir == "" {
		defSubDir = "/"
	}
	targetSubDir, err := p.Text("Target folder on device", defSubDir, "enter '/' for device root", nil)
	if err != nil {
		return err
	}
	targetSubDir = strings.TrimSpace(targetSubDir)
	if targetSubDir == "/" || targetSubDir == "." {
		targetSubDir = ""
	}
	targetSubDir = strings.Trim(strings.ReplaceAll(targetSubDir, "\\", "/"), "/")

	enabled, err := p.Confirm("Rule enabled?", m.Enabled)
	if err != nil {
		return err
	}

	scopeOpts := []Option{
		{Value: string(config.FilterAll), Label: "All tracks", Hint: "Sync everything from this source"},
		{Value: string(config.FilterArtists), Label: "Specific artists", Hint: "Pick artists from the source"},
		{Value: string(config.FilterAlbums), Label: "Specific albums", Hint: "Pick albums from the source"},
		{Value: string(config.FilterPlaylists), Label: "Specific playlists", Hint: "Pick playlists from the source"},
	}
	scopeDefIdx := optionIndex(scopeOpts, string(m.FilterType))
	scopeOpt, err := p.Select("What to sync", scopeOpts, scopeDefIdx)
	if err != nil {
		return err
	}

	filterType := config.SyncFilterType(scopeOpt.Value)
	var filterValues, filterLabels []string
	if filterType != config.FilterAll {
		keepExisting := false
		if filterType == m.FilterType && pickedSrc.ID == m.SourceID && len(m.FilterValues) > 0 {
			keepExisting, err = p.Confirm(fmt.Sprintf("Keep current %s selection (%d)?", filterType, len(m.FilterValues)), true)
			if err != nil {
				return err
			}
		}
		if keepExisting {
			filterValues = m.FilterValues
			filterLabels = m.FilterLabels
		} else {
			var defaults []string
			if filterType == m.FilterType && pickedSrc.ID == m.SourceID {
				defaults = m.FilterValues
			}
			filterType, filterValues, filterLabels, err = r.pickRuleFilter(p, store, pickedSrc, filterType, defaults)
			if err != nil {
				return err
			}
		}
	}

	modeOpts := []Option{
		{Value: string(config.SyncMirror), Label: "Mirror", Hint: "Remove destination tracks deleted from source"},
		{Value: string(config.SyncAdditive), Label: "Keep all", Hint: "Never delete existing tracks on device"},
	}
	modeOpt, err := p.Select("Sync mode", modeOpts, optionIndex(modeOpts, string(m.SyncMode)))
	if err != nil {
		return err
	}

	structOpts := []Option{
		{Value: string(config.StructurePreserve), Label: "Preserve source layout", Hint: "higma/Beyond/Track.flac"},
		{Value: string(config.StructureArtistAlbum), Label: "Artist / Album / Track", Hint: "higma/Beyond/001.  higma - See you.flac"},
		{Value: string(config.StructureAlbumTrack), Label: "Album / Track", Hint: "Beyond/001.  higma - See you.flac"},
		{Value: string(config.StructurePlaylistTrack), Label: "Playlist / Track", Hint: "Favorites/001.  higma - See you.flac"},
		{Value: string(config.StructureFlat), Label: "Flat", Hint: "001.  higma - See you.flac"},
	}
	structOpt, err := p.Select("Folder layout", structOpts, optionIndex(structOpts, string(m.FolderStructure)))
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

	convOpts := []Option{
		{Value: string(config.ConvertNone), Label: "Keep original format", Hint: "Copy files directly without transcoding"},
		{Value: string(config.ConvertMP3), Label: "MP3", Hint: "Universal compatibility"},
		{Value: string(config.ConvertOpus), Label: "Opus", Hint: "Best quality per megabyte"},
		{Value: string(config.ConvertAAC), Label: "AAC (M4A)", Hint: "Great for Apple & modern players"},
		{Value: string(config.ConvertOGG), Label: "OGG Vorbis", Hint: "Open lossy format"},
		{Value: string(config.ConvertFLAC), Label: "FLAC (Lossless)", Hint: "Lossless compression"},
		{Value: string(config.ConvertWAV), Label: "WAV (PCM)", Hint: "Uncompressed audio"},
	}
	convOpt, err := p.Select("Audio conversion", convOpts, optionIndex(convOpts, string(m.ConvertFormat)))
	if err != nil {
		return err
	}

	convFmt := config.AudioConvertFormat(convOpt.Value)
	convBitrate := 0
	skipMatching := m.ConvertSkipMatching

	if convFmt != config.ConvertNone {
		if isLossyFormat(convFmt) {
			brOpts := []Option{
				{Value: "320", Label: "320 kbps", Hint: "Maximum quality"},
				{Value: "256", Label: "256 kbps", Hint: "High quality"},
				{Value: "192", Label: "192 kbps", Hint: "Balanced size & quality"},
				{Value: "128", Label: "128 kbps", Hint: "Compact storage"},
			}
			defIdx := 0
			if m.ConvertBitrate > 0 {
				defIdx = optionIndex(brOpts, fmt.Sprintf("%d", m.ConvertBitrate))
			} else if convFmt == config.ConvertOpus || convFmt == config.ConvertOGG {
				defIdx = 2
			}
			brOpt, brErr := p.Select("Target bitrate", brOpts, defIdx)
			if brErr != nil {
				return brErr
			}
			_, _ = fmt.Sscanf(brOpt.Value, "%d", &convBitrate)
		}
		if m.ConvertFormat == config.ConvertNone {
			skipMatching = true
		}
		skipMatching, err = p.Confirm("Skip files already in target format?", skipMatching)
		if err != nil {
			return err
		}
	}

	updated := config.SyncMapping{
		ID:                  m.ID,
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
		Enabled:             enabled,
		LastSyncedAt:        m.LastSyncedAt,
		LastFileCount:       m.LastFileCount,
		LastBytesSynced:     m.LastBytesSynced,
	}

	summary := buildRuleSummary(pickedSrcOpt.Label, pickedDevOpt.Label, updated)
	if !updated.Enabled {
		summary = append(summary, [2]string{"Status", "Disabled"})
	}
	p.Summary(summary)

	confirmSave, err := p.Confirm("Save changes to this sync rule?", true)
	if err != nil {
		return err
	}
	if !confirmSave {
		return ErrCancelled
	}

	if _, err := store.SaveMapping(updated); err != nil {
		return err
	}

	if withIntro {
		p.Outro("Updated sync rule (" + pickedSrcOpt.Label + " -> " + pickedDevOpt.Label + ").")
	} else {
		p.Success("Updated sync rule (" + pickedSrcOpt.Label + " -> " + pickedDevOpt.Label + ").")
	}
	return nil
}

func optionIndex(opts []Option, value string) int {
	for i, o := range opts {
		if o.Value == value {
			return i
		}
	}
	return 0
}
