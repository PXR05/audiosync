package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"audiosync/internal/config"
	"audiosync/internal/syncer"
)

func fmtBytes(bytes uint64) string {
	if bytes == 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	val := float64(bytes)
	for val >= 1024 && i < len(units)-1 {
		val /= 1024
		i++
	}
	if val >= 10 || i == 0 {
		return fmt.Sprintf("%.0f %s", val, units[i])
	}
	return fmt.Sprintf("%.1f %s", val, units[i])
}

func fmtSpeed(bps int64) string {
	if bps <= 0 {
		return "—"
	}
	return fmtBytes(uint64(bps)) + "/s"
}

func fmtTime(unixMs int64) string {
	if unixMs <= 0 {
		return "Never"
	}
	return time.UnixMilli(unixMs).Format("15:04:05")
}

func fmtRelative(unixMs int64) string {
	if unixMs <= 0 {
		return "Never"
	}
	diff := int64(time.Since(time.UnixMilli(unixMs)).Seconds())
	if diff < 60 {
		return "Just now"
	}
	if diff < 3600 {
		return fmt.Sprintf("%dm ago", diff/60)
	}
	if diff < 86400 {
		return fmt.Sprintf("%dh ago", diff/3600)
	}
	return time.UnixMilli(unixMs).Format("2006-01-02")
}

func pathBasename(p string) string {
	norm := strings.ReplaceAll(p, "\\", "/")
	parts := strings.Split(norm, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] != "" {
			return parts[i]
		}
	}
	return p
}

func sourceTypeLabel(t config.SourceType) string {
	switch t {
	case config.SourceLocal:
		return "Local folder"
	case config.SourceAudioStream:
		return "AudioStream"
	case config.SourceSubsonic:
		return "Subsonic / Navidrome"
	case config.SourceJellyfin:
		return "Jellyfin"
	case config.SourceSMB:
		return "SMB share"
	default:
		return string(t)
	}
}

func describeSource(s config.Source) string {
	lbl := sourceTypeLabel(s.Type)
	switch s.Type {
	case config.SourceLocal:
		path := "Unconfigured"
		if s.Local != nil && s.Local.Path != "" {
			path = s.Local.Path
		}
		return lbl + " · " + path
	case config.SourceAudioStream:
		u := ""
		if s.AudioStream != nil {
			u = s.AudioStream.BaseURL
		}
		return lbl + " · " + u
	case config.SourceSubsonic:
		u := ""
		if s.Subsonic != nil {
			u = s.Subsonic.BaseURL
		}
		return lbl + " · " + u
	case config.SourceJellyfin:
		u := ""
		if s.Jellyfin != nil {
			u = s.Jellyfin.BaseURL
		}
		return lbl + " · " + u
	case config.SourceSMB:
		host, share := "", ""
		if s.SMB != nil {
			host, share = s.SMB.Host, s.SMB.Share
		}
		return lbl + ` · \\` + host + `\` + share
	default:
		return lbl
	}
}

func structureLabel(s config.FolderStructure) string {
	switch s {
	case config.StructureAlbumTrack:
		return "Album / Track"
	case config.StructurePlaylistTrack:
		return "Playlist / Track"
	case config.StructureArtistAlbum:
		return "Artist / Album / Track"
	case config.StructureFlat:
		return "Flat"
	default:
		return "Preserve"
	}
}

func scopeSummary(m config.SyncMapping) string {
	ft := m.FilterType
	if ft == "" {
		ft = config.FilterAll
	}
	count := len(m.FilterValues)
	if ft == config.FilterAll || count == 0 {
		return "All music"
	}
	labels := m.FilterLabels
	if len(labels) == 0 {
		labels = m.FilterValues
	}
	if len(labels) == 1 {
		return labels[0]
	}
	return fmt.Sprintf("%d %s", count, ft)
}

var codecLabels = map[config.AudioConvertFormat]string{
	config.ConvertMP3:  "MP3",
	config.ConvertOpus: "Opus",
	config.ConvertAAC:  "M4A",
	config.ConvertFLAC: "FLAC",
	config.ConvertOGG:  "OGG",
	config.ConvertWAV:  "WAV",
}

func conversionSummary(m config.SyncMapping) string {
	if m.ConvertFormat == "" {
		return ""
	}
	fmtName := codecLabels[m.ConvertFormat]
	if fmtName == "" {
		fmtName = string(m.ConvertFormat)
	}
	br := ""
	if m.ConvertBitrate > 0 {
		br = fmt.Sprintf(" %dk", m.ConvertBitrate)
	}
	return " · " + fmtName + br
}

func ruleSubtext(m config.SyncMapping) string {
	sub := "/"
	if m.TargetSubDir != "" {
		sub += m.TargetSubDir
	} else {
		sub += "Root"
	}
	sub += " · " + structureLabel(m.FolderStructure) + " · " + scopeSummary(m) + conversionSummary(m)
	if !m.Enabled {
		sub += " · Paused"
	}
	return sub
}

func ruleTags(m config.SyncMapping, connected bool) []ruleTag {
	dir := "/"
	if m.TargetSubDir != "" {
		dir += m.TargetSubDir
	} else {
		dir += "Root"
	}
	tags := []ruleTag{
		{text: dir},
		{text: structureLabel(m.FolderStructure)},
		{text: scopeSummary(m)},
	}
	if conv := strings.TrimPrefix(conversionSummary(m), " · "); conv != "" {
		tags = append(tags, ruleTag{text: conv, highlight: true})
	}
	if !m.Enabled {
		tags = append(tags, ruleTag{text: "Paused"})
	} else if !connected {
		tags = append(tags, ruleTag{text: "Offline"})
	}
	return tags
}

func storageUsagePct(totalBytes, freeBytes uint64) float32 {
	if totalBytes == 0 {
		return 0
	}
	var used uint64
	if totalBytes > freeBytes {
		used = totalBytes - freeBytes
	}
	pct := float32(used) / float32(totalBytes)
	if pct > 1 {
		pct = 1
	}
	return pct
}

func isActiveJob(j syncer.SyncJob) bool {
	return j.Status == syncer.JobQueued || j.Status == syncer.JobListing || j.Status == syncer.JobSyncing
}

func jobProgress(j syncer.SyncJob) float32 {
	if j.BytesTotal > 0 {
		return min(1, max(0, float32(j.BytesDone)/float32(j.BytesTotal)))
	}
	if j.FilesTotal > 0 {
		return min(1, max(0, float32(j.FilesDone)/float32(j.FilesTotal)))
	}
	if j.Status == syncer.JobCompleted {
		return 1
	}
	return 0
}

func jobSubtitle(j syncer.SyncJob) string {
	n := len(j.ActiveTransfers)
	activePart := string(j.Status) + " · "
	if n > 0 {
		activePart = fmt.Sprintf("%d active · ", n)
	}
	return fmt.Sprintf("%s%d/%d files · %s", activePart, j.FilesDone, j.FilesTotal, fmtSpeed(j.SpeedBPS))
}

func jobStatsSummary(j syncer.SyncJob) string {
	s := fmt.Sprintf("%d copied · %d skipped · %d deleted", j.FilesCopied, j.FilesSkipped, j.FilesDeleted)
	if j.FilesFailed > 0 {
		s += fmt.Sprintf(" · %d failed", j.FilesFailed)
	}
	return s
}

func jobStatusVariant(status syncer.JobStatus, activeVariant string) string {
	switch status {
	case syncer.JobCompleted:
		return "ok"
	case syncer.JobFailed:
		return "danger"
	case syncer.JobCancelled:
		return "warn"
	default:
		return activeVariant
	}
}

func layoutSamplePath(subDir string, structure config.FolderStructure, conv config.AudioConvertFormat) string {
	sub := strings.Trim(strings.ReplaceAll(strings.TrimSpace(subDir), "\\", "/"), "/")
	prefix := ""
	if sub != "" {
		prefix = sub + "/"
	}
	ext := string(conv)
	if ext == "" {
		ext = "flac"
	}
	var sample string
	switch structure {
	case config.StructureAlbumTrack:
		sample = "Beyond/001.  higma - See you." + ext
	case config.StructurePlaylistTrack:
		sample = "Favorites/001.  higma - See you." + ext
	case config.StructureArtistAlbum:
		sample = "higma/Beyond/001.  higma - See you." + ext
	case config.StructureFlat:
		sample = "001.  higma - See you." + ext
	default:
		sample = "higma/Beyond/Track." + ext
	}
	return prefix + sample
}

func relativeSubDir(chosen, mountPath string) string {
	normChosen := strings.TrimRight(strings.ReplaceAll(chosen, "\\", "/"), "/")
	normMount := strings.TrimRight(strings.ReplaceAll(mountPath, "\\", "/"), "/")
	if normMount != "" {
		lowChosen := strings.ToLower(normChosen)
		lowMount := strings.ToLower(normMount)
		if lowChosen == lowMount {
			return ""
		}
		if strings.HasPrefix(lowChosen, lowMount+"/") {
			return filepath.ToSlash(normChosen[len(normMount)+1:])
		}
	}
	return pathBasename(normChosen)
}
