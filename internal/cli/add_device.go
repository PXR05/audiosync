package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/devices"
	"github.com/google/uuid"
)

func (r *Runner) addDeviceWizard(p *Prompter, store *config.Store, withIntro bool) error {
	_, err := r.addDeviceAndReturn(p, store, withIntro)
	return err
}

func (r *Runner) addDeviceAndReturn(p *Prompter, store *config.Store, withIntro bool) (config.Device, error) {
	if withIntro {
		p.Intro("Add Target Device", "Register a USB/SD drive or local folder")
	}

	var saved config.Device
	for {
		var vols []devices.DetectedVolume
		if r.DetectVolumes != nil {
			p.StepInfo("Scanning for connected USB and SD drives...")
			if detected, err := r.DetectVolumes(); err == nil {
				vols = detected
			}
		}

		existing := store.Devices()
		var unregistered []devices.DetectedVolume
		regCount := 0
		for _, v := range vols {
			if isVolumeRegistered(v, existing) {
				regCount++
			} else {
				unregistered = append(unregistered, v)
			}
		}

		if regCount > 0 {
			p.StepInfo(fmt.Sprintf("%d connected drive(s) already registered.", regCount))
		} else if len(unregistered) == 0 {
			p.StepInfo("No new USB or SD drives detected.")
		}

		opts := make([]Option, 0, len(unregistered)+2)
		for i, v := range unregistered {
			label := v.VolumeLabel
			if label == "" {
				label = "Removable Drive"
			}
			hint := fmt.Sprintf("%s · %s free / %s", v.BusType, formatBytes(v.FreeBytes), formatBytes(v.TotalBytes))
			if v.VolumeSerial != "" {
				hint += " · " + v.VolumeSerial
			}
			opts = append(opts, Option{
				Value: fmt.Sprintf("vol:%d", i),
				Label: fmt.Sprintf("%s (%s)", label, v.MountPath),
				Hint:  hint,
			})
		}
		opts = append(opts,
			Option{Value: "folder", Label: "Local folder", Hint: "Sync into any folder on this computer"},
			Option{Value: "rescan", Label: "Rescan drives", Hint: "Check again for newly plugged-in drives"},
		)

		choice, err := p.Select("Choose a target device", opts, 0)
		if err != nil {
			return config.Device{}, err
		}

		if choice.Value == "rescan" {
			continue
		}

		if choice.Value == "folder" {
			dev, err := r.configureFolderDevice(p, store)
			if err != nil {
				return config.Device{}, err
			}
			saved = dev
			break
		}

		var idx int
		_, _ = fmt.Sscanf(choice.Value, "vol:%d", &idx)
		if idx >= 0 && idx < len(unregistered) {
			dev, err := r.configureVolumeDevice(p, store, unregistered[idx])
			if err != nil {
				return config.Device{}, err
			}
			saved = dev
			break
		}
	}

	loc := saved.CustomPath
	if loc == "" {
		loc = saved.LastMountPath
	}
	autoStr := "No"
	if saved.AutoSync {
		autoStr = "Yes"
	}
	p.Summary([][2]string{
		{"Name", saved.Name},
		{"Location", loc},
		{"Auto-sync", autoStr},
	})

	if withIntro {
		if len(store.Sources()) == 0 {
			p.StepInfo("Next: run 'audiosync add source' to add your music library.")
		} else {
			p.StepInfo("Next: run 'audiosync add rule' to choose what syncs to this device.")
		}
		p.Outro("Saved target device \"" + saved.Name + "\".")
	} else {
		p.Success("Saved target device \"" + saved.Name + "\".")
	}
	return saved, nil
}

func isVolumeRegistered(v devices.DetectedVolume, existing []config.Device) bool {
	for _, d := range existing {
		if (d.MarkerID != "" && v.MarkerID == d.MarkerID) || (d.VolumeSerial != "" && v.VolumeSerial == d.VolumeSerial) {
			return true
		}
	}
	return false
}

func (r *Runner) configureVolumeDevice(p *Prompter, store *config.Store, v devices.DetectedVolume) (config.Device, error) {
	defName := strings.TrimSpace(v.VolumeLabel)
	if defName == "" {
		defName = fmt.Sprintf("USB Drive (%s)", v.MountPath)
	}
	name, err := p.Text("Device name", defName, "", func(val string) error {
		if strings.TrimSpace(val) == "" {
			return fmt.Errorf("device name is required")
		}
		return nil
	})
	if err != nil {
		return config.Device{}, err
	}

	autoSync, err := p.Confirm("Enable auto-sync when plugged in?", true)
	if err != nil {
		return config.Device{}, err
	}

	markerID := v.MarkerID
	if markerID == "" {
		markerID = uuid.NewString()
	}
	_ = devices.WriteDeviceMarker(v.MountPath, markerID, strings.TrimSpace(name))

	return store.SaveDevice(config.Device{
		Name:          strings.TrimSpace(name),
		VolumeSerial:  v.VolumeSerial,
		VolumeLabel:   v.VolumeLabel,
		MarkerID:      markerID,
		LastMountPath: v.MountPath,
		AutoSync:      autoSync,
	})
}

func (r *Runner) configureFolderDevice(p *Prompter, store *config.Store) (config.Device, error) {
	var folderPath string
	for {
		val, err := p.Text("Target folder path", "", "e.g. ~/Music/PlayerSync", func(v string) error {
			if strings.TrimSpace(v) == "" {
				return fmt.Errorf("folder path is required")
			}
			return nil
		})
		if err != nil {
			return config.Device{}, err
		}
		expanded := expandHome(val)
		info, statErr := os.Stat(expanded)
		if statErr != nil {
			create, cErr := p.Confirm("Folder does not exist. Create it now?", true)
			if cErr != nil {
				return config.Device{}, cErr
			}
			if create {
				if mkErr := os.MkdirAll(expanded, 0o755); mkErr != nil {
					p.Warn("Could not create folder: " + mkErr.Error())
					continue
				}
			} else {
				continue
			}
		} else if !info.IsDir() {
			p.Warn("That path is a file, not a folder.")
			continue
		}
		folderPath = expanded
		break
	}

	defName := filepath.Base(folderPath)
	if defName == "" || defName == "." || defName == string(filepath.Separator) {
		defName = folderPath
	}
	name, err := p.Text("Device name", defName, "", func(val string) error {
		if strings.TrimSpace(val) == "" {
			return fmt.Errorf("device name is required")
		}
		return nil
	})
	if err != nil {
		return config.Device{}, err
	}

	autoSync, err := p.Confirm("Enable auto-sync?", true)
	if err != nil {
		return config.Device{}, err
	}

	return store.SaveDevice(config.Device{
		Name:          strings.TrimSpace(name),
		CustomPath:    folderPath,
		LastMountPath: folderPath,
		AutoSync:      autoSync,
	})
}
