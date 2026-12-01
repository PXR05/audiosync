package cli

import (
	"fmt"
	"os"
	"strings"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/devices"
)

func (r *Runner) runList(rest []string) int {
	section := "all"
	if len(rest) > 1 {
		r.printUsageError(fmt.Sprintf("unexpected argument %q for list", rest[1]))
		return 2
	}
	if len(rest) == 1 {
		switch strings.ToLower(rest[0]) {
		case "source", "sources", "src":
			section = "sources"
		case "device", "devices", "dev":
			section = "devices"
		case "rule", "rules", "mapping", "mappings":
			section = "rules"
		default:
			r.printUsageError(fmt.Sprintf("unknown list filter %q (expected sources, devices, or rules)", rest[0]))
			return 2
		}
	}

	store, err := config.OpenStore(r.ConfigDir)
	if err != nil {
		_, _ = fmt.Fprintf(r.Err, "Error: open config store: %v\n", err)
		return 1
	}

	t := r.themeFor(r.Out)
	snap := store.Snapshot()

	_, _ = fmt.Fprintln(r.Out)
	if section == "all" || section == "sources" {
		r.printSourcesList(t, snap.Sources)
	}
	if section == "all" || section == "devices" {
		r.printDevicesList(t, snap.Devices)
	}
	if section == "all" || section == "rules" {
		r.printRulesList(t, snap)
	}
	return 0
}

func (r *Runner) printSourcesList(t theme, srcs []config.Source) {
	_, _ = fmt.Fprintf(r.Out, "  %s %s\n", t.bold("SOURCES"), t.dim(fmt.Sprintf("(%d)", len(srcs))))
	if len(srcs) == 0 {
		_, _ = fmt.Fprintf(r.Out, "    %s\n\n", t.dim("None configured. Run: audiosync add source"))
		return
	}
	for _, s := range srcs {
		status := t.green("enabled")
		if !s.Enabled {
			status = t.dim("disabled")
		}
		_, _ = fmt.Fprintf(r.Out, "    %s %s  %s  %s\n", t.cyan(t.sym.radioOn), t.bold(s.Name), t.dim("["+string(s.Type)+"]"), status)
		_, _ = fmt.Fprintf(r.Out, "      %s\n", t.dim(describeSource(s)))
	}
	_, _ = fmt.Fprintln(r.Out)
}

func describeSource(s config.Source) string {
	switch s.Type {
	case config.SourceLocal:
		if s.Local != nil {
			return s.Local.Path
		}
	case config.SourceAudioStream:
		if s.AudioStream != nil {
			info := s.AudioStream.BaseURL
			if s.AudioStream.Username != "" {
				info += " (" + s.AudioStream.Username + ")"
			}
			if s.AudioStream.PlaylistName != "" {
				info += " · playlist: " + s.AudioStream.PlaylistName
			}
			return info
		}
	case config.SourceSubsonic:
		if s.Subsonic != nil {
			info := s.Subsonic.BaseURL
			if s.Subsonic.Username != "" {
				info += " (" + s.Subsonic.Username + ")"
			}
			if s.Subsonic.PlaylistName != "" {
				info += " · playlist: " + s.Subsonic.PlaylistName
			}
			return info
		}
	case config.SourceJellyfin:
		if s.Jellyfin != nil {
			info := s.Jellyfin.BaseURL
			if s.Jellyfin.APIKey != "" {
				info += " (API key)"
			} else if s.Jellyfin.Username != "" {
				info += " (" + s.Jellyfin.Username + ")"
			}
			if s.Jellyfin.PlaylistName != "" {
				info += " · playlist: " + s.Jellyfin.PlaylistName
			}
			return info
		}
	case config.SourceSMB:
		if s.SMB != nil {
			target := fmt.Sprintf("\\\\%s\\%s", s.SMB.Host, s.SMB.Share)
			if s.SMB.SubPath != "" {
				target += "\\" + s.SMB.SubPath
			}
			if s.SMB.Username != "" {
				target += " (" + s.SMB.Username + ")"
			}
			return target
		}
	}
	return ""
}

func (r *Runner) printDevicesList(t theme, devs []config.Device) {
	_, _ = fmt.Fprintf(r.Out, "  %s %s\n", t.bold("DEVICES"), t.dim(fmt.Sprintf("(%d)", len(devs))))
	if len(devs) == 0 {
		_, _ = fmt.Fprintf(r.Out, "    %s\n\n", t.dim("None configured. Run: audiosync add device"))
		return
	}

	var vols []devices.DetectedVolume
	if r.DetectVolumes != nil {
		if v, err := r.DetectVolumes(); err == nil {
			vols = v
		}
	}

	for _, d := range devs {
		connected, mount := resolveDeviceConnection(d, vols)
		stateStr := t.dim("offline")
		bullet := t.dim(t.sym.radioOff)
		if connected {
			stateStr = t.green("connected")
			bullet = t.green(t.sym.radioOn)
		}
		loc := mount
		if loc == "" {
			loc = d.LastMountPath
		}
		if loc == "" {
			loc = "not mounted"
		}
		auto := "manual"
		if d.AutoSync {
			auto = "auto-sync"
		}
		_, _ = fmt.Fprintf(r.Out, "    %s %s  %s  %s\n", bullet, t.bold(d.Name), stateStr, t.dim("· "+auto))
		_, _ = fmt.Fprintf(r.Out, "      %s\n", t.dim(loc))
	}
	_, _ = fmt.Fprintln(r.Out)
}

func resolveDeviceConnection(d config.Device, vols []devices.DetectedVolume) (bool, string) {
	if d.CustomPath != "" {
		if info, err := os.Stat(d.CustomPath); err == nil && info.IsDir() {
			return true, d.CustomPath
		}
		return false, d.CustomPath
	}
	for _, v := range vols {
		if (d.MarkerID != "" && v.MarkerID == d.MarkerID) || (d.VolumeSerial != "" && v.VolumeSerial == d.VolumeSerial) {
			return true, v.MountPath
		}
	}
	return false, ""
}

func (r *Runner) printRulesList(t theme, snap config.AppConfig) {
	_, _ = fmt.Fprintf(r.Out, "  %s %s\n", t.bold("RULES"), t.dim(fmt.Sprintf("(%d)", len(snap.Mappings))))
	if len(snap.Mappings) == 0 {
		_, _ = fmt.Fprintf(r.Out, "    %s\n\n", t.dim("None configured. Run: audiosync add rule"))
		return
	}

	srcNames := make(map[string]string, len(snap.Sources))
	for _, s := range snap.Sources {
		srcNames[s.ID] = s.Name
	}
	devNames := make(map[string]string, len(snap.Devices))
	for _, d := range snap.Devices {
		devNames[d.ID] = d.Name
	}

	for _, m := range snap.Mappings {
		srcName := srcNames[m.SourceID]
		if srcName == "" {
			srcName = m.SourceID
		}
		devName := devNames[m.DeviceID]
		if devName == "" {
			devName = m.DeviceID
		}
		status := t.green("enabled")
		if !m.Enabled {
			status = t.dim("disabled")
		}
		target := "/"
		if m.TargetSubDir != "" {
			target = "/" + m.TargetSubDir
		}
		scope := "all tracks"
		if m.FilterType != "" && m.FilterType != config.FilterAll {
			scope = fmt.Sprintf("%s (%d)", m.FilterType, len(m.FilterValues))
		}
		audio := "original"
		if m.ConvertFormat != config.ConvertNone {
			audio = strings.ToUpper(string(m.ConvertFormat))
			if m.ConvertBitrate > 0 && m.ConvertFormat != config.ConvertFLAC && m.ConvertFormat != config.ConvertWAV {
				audio += fmt.Sprintf(" %dk", m.ConvertBitrate)
			}
		}
		_, _ = fmt.Fprintf(r.Out, "    %s %s %s %s  %s\n", t.cyan(t.sym.radioOn), t.bold(srcName), t.dim(t.sym.arrow), t.bold(devName), status)
		_, _ = fmt.Fprintf(r.Out, "      %s\n", t.dim(fmt.Sprintf("folder: %s · scope: %s · mode: %s · layout: %s · audio: %s", target, scope, m.SyncMode, m.FolderStructure, audio)))
	}
	_, _ = fmt.Fprintln(r.Out)
}
