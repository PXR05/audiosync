package cli

import (
	"fmt"
	"os"
	"strings"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/devices"
)

func (r *Runner) editDeviceWizard(p *Prompter, store *config.Store, withIntro bool) error {
	if withIntro {
		p.Intro("Edit Target Device", "Update a registered drive or local folder target")
	}

	devs := store.Devices()
	if len(devs) == 0 {
		p.Warn("No target devices configured yet.")
		addNow, err := p.Confirm("Add a target device now?", true)
		if err != nil {
			return err
		}
		if !addNow {
			return ErrCancelled
		}
		_, err = r.addDeviceAndReturn(p, store, false)
		if err != nil {
			return err
		}
		if withIntro {
			p.Outro("Setup complete.")
		}
		return nil
	}

	var vols []devices.DetectedVolume
	if r.DetectVolumes != nil {
		if detected, err := r.DetectVolumes(); err == nil {
			vols = detected
		}
	}

	opts := make([]Option, len(devs))
	for i, d := range devs {
		connected, mount := resolveDeviceConnection(d, vols)
		state := "offline"
		if connected {
			state = "connected"
		}
		loc := mount
		if loc == "" {
			loc = d.CustomPath
		}
		if loc == "" {
			loc = d.LastMountPath
		}
		if loc == "" {
			loc = "not mounted"
		}
		opts[i] = Option{
			Value: d.ID,
			Label: d.Name,
			Hint:  fmt.Sprintf("%s · %s", state, loc),
		}
	}

	pickedOpt, err := p.Select("Select a target device to edit", opts, 0)
	if err != nil {
		return err
	}
	dev, _ := store.GetDevice(pickedOpt.Value)
	oldName := dev.Name

	name, err := p.Text("Device name", dev.Name, "", func(v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("device name is required")
		}
		return nil
	})
	if err != nil {
		return err
	}
	dev.Name = strings.TrimSpace(name)

	if dev.CustomPath != "" {
		for {
			val, err := p.Text("Target folder path", dev.CustomPath, "", func(v string) error {
				if strings.TrimSpace(v) == "" {
					return fmt.Errorf("folder path is required")
				}
				return nil
			})
			if err != nil {
				return err
			}
			expanded := expandHome(val)
			info, statErr := os.Stat(expanded)
			if statErr != nil {
				create, cErr := p.Confirm("Folder does not exist. Create it now?", true)
				if cErr != nil {
					return cErr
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
			dev.CustomPath = expanded
			dev.LastMountPath = expanded
			break
		}
	}

	autoPrompt := "Enable auto-sync when plugged in?"
	if dev.CustomPath != "" {
		autoPrompt = "Enable auto-sync?"
	}
	autoSync, err := p.Confirm(autoPrompt, dev.AutoSync)
	if err != nil {
		return err
	}
	dev.AutoSync = autoSync

	saved, err := store.SaveDevice(dev)
	if err != nil {
		return err
	}

	if saved.CustomPath == "" && saved.Name != oldName && saved.MarkerID != "" {
		if connected, mount := resolveDeviceConnection(saved, vols); connected && mount != "" {
			_ = devices.WriteDeviceMarker(mount, saved.MarkerID, saved.Name)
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
		p.Outro("Updated target device \"" + saved.Name + "\".")
	} else {
		p.Success("Updated target device \"" + saved.Name + "\".")
	}
	return nil
}
