package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"audiosync/internal/app"
	"audiosync/internal/config"
	"audiosync/internal/syncer"

	"github.com/egoist/mygo/ui"
)

func (s *Screen) dialogSpec() (string, float32, float32) {
	switch s.modal {
	case modalSource:
		if s.sourceForm.source.ID == "" {
			return "Add music source", 620, 540
		}
		return "Edit source", 620, 540
	case modalRule:
		if s.ruleForm.mapping.ID == "" {
			return "New sync rule", 620, 540
		}
		return "Edit sync rule", 620, 540
	case modalAddDevice:
		return "Add target device", 580, 500
	case modalDevice:
		return "Device settings", 580, 360
	case modalSetup:
		switch s.wizard.step {
		case 1:
			return "Step 1 · Add music source", 640, 590
		case 2:
			return "Step 2 · Choose target device", 640, 590
		case 3:
			return "Step 3 · Sync rule & preferences", 640, 590
		default:
			return "Welcome to AudioSync", 640, 590
		}
	case modalJobDetail:
		for _, j := range s.Jobs {
			if j.ID == s.jobID {
				return j.DeviceName, 640, 480
			}
		}
		return "Transfer details", 640, 480
	default:
		return "Activity & logs", 640, 540
	}
}

func (s *Screen) renderDialog(c *ui.Context) {
	if s.modal == "" {
		return
	}
	title, width, height := s.dialogSpec()
	w, h := c.Size()
	p := pal(c)

	dim, shadow := float32(0.36), float32(0.16)
	if p.dark {
		dim, shadow = 0.64, 0.68
	}

	visible := true
	panel := ui.DialogBase(c.Key("dialog:"+s.modal), &visible, func(back, panel ui.Element) {
		motion := enterTransition(c, 180*time.Millisecond)
		motion.Exit = motion.Enter
		fade := ui.ElementTransition{Duration: motion.Duration, Enter: &ui.Motion{}, Exit: &ui.Motion{}}
		back.Background(ui.RGBA(0, 0, 0, dim)).Transition(fade)
		panel.Column().Label(title).Size(min(width, w-32), min(height, h-40)).
			Background(p.bg).Border(1, p.borderStrong).
			Shadow(0, 24, 64, 0, ui.RGBA(0, 0, 0, shadow)).Transition(motion)

		if s.modal == modalSetup && s.wizard.step == 0 {
			s.onboardingStep0(c)
			return
		}

		// head
		ui.Row(c).FillWidth().Height(44).Padding(0, 0, 0, 16).Background(p.bg).
			BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).AlignItems(ui.Stretch).Children(func() {
			ui.Row(c).Grow(1).Basis(0).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).SingleLine().FontSize(13).Bold().TextColor(p.fgStrong)
				if s.modal == modalSetup {
					s.stepDots(c, s.wizard.step)
				}
			})
			if s.busy {
				hint(c, "Working…").AlignSelf(ui.Center).Margin(0, 12, 0, 0)
			}
			vRule(c, p.border)
			iconBtn(c, iconClose, 16, "Close", false, func() {
				if s.modal == modalSetup {
					s.completeOnboarding("")
				} else {
					s.closeModal()
				}
			}).Disabled(s.busy)
		})

		// tabs
		if s.modal == modalRule || (s.modal == modalSetup && s.wizard.step == 3 && len(s.Config.Sources) > 0 && len(s.Config.Devices) > 0) {
			s.ruleTabs(c)
		}

		if s.message != "" {
			testBanner(c, s.message, "err")
		}

		// body
		bodyKey := fmt.Sprintf("dbody:%s:%d:%d", s.modal, s.wizard.step, s.ruleForm.tab)
		isRuleEmptyContent := s.modal == modalRule && s.ruleForm.tab == 1 && (s.ruleForm.mapping.FilterType == config.FilterAll || s.ruleForm.loadingCat)
		if isRuleEmptyContent || s.modal == modalActivity || s.modal == modalJobDetail {
			ui.Column(c.Key(bodyKey)).FillWidth().Grow(1).Basis(0).Background(p.bg).Disabled(s.busy).Children(func() {
				switch s.modal {
				case modalRule:
					s.ruleFormView(c, true)
					testBanner(c, s.ruleForm.preview.text, s.ruleForm.preview.variant)
				case modalActivity:
					s.activityBody(c)
				case modalJobDetail:
					s.jobDetailBody(c)
				}
			})
		} else {
			ui.Scroll(c.Key(bodyKey)).FillWidth().Grow(1).Basis(0).Background(p.bg).Disabled(s.busy).Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					switch s.modal {
					case modalSource:
						s.sourceFormView(c, true, false)
					case modalRule:
						s.ruleFormView(c, true)
						testBanner(c, s.ruleForm.preview.text, s.ruleForm.preview.variant)
					case modalAddDevice:
						s.devicePickerView(c, "add", func(string) { s.closeModal() })
					case modalDevice:
						s.deviceSettingsBody(c)
					case modalSetup:
						s.onboardingBody(c)
					}
				})
			})
		}

		// foot
		ui.Column(c).FillWidth().Disabled(s.busy).Children(func() {
			switch s.modal {
			case modalSource:
				s.sourceFooter(c)
			case modalRule:
				s.ruleFooter(c)
			case modalAddDevice:
				dialogFooter(c, nil, func() {
					footBtn(c, "Close", btnGhost, false, s.closeModal)
				})
			case modalDevice:
				s.deviceFooter(c)
			case modalSetup:
				s.onboardingFooter(c)
			case modalActivity:
				dialogFooter(c, nil, func() {
					footBtn(c, "Done", btnPrimary, false, s.closeModal)
				})
			case modalJobDetail:
				s.jobDetailFooter(c)
			}
		})
	})

	if panel.Dismissed() && !s.busy {
		if s.modal == modalSetup {
			s.completeOnboarding("")
		} else {
			s.closeModal()
		}
	}
}

func footBtn(c *ui.Context, text string, variant btnVariant, lead bool, fn func()) ui.Element {
	return footBtnIcon(c, text, variant, lead, nil, fn)
}

func footBtnIcon(c *ui.Context, text string, variant btnVariant, lead bool, icon *ui.SVG, fn func()) ui.Element {
	p := pal(c)
	renderVar := variant
	if renderVar == btnDefault {
		renderVar = btnFlush
	}
	b := btnIcons(c, text, renderVar, true, icon, nil, fn).FillHeight().Padding(0, 18)
	if lead {
		b.BorderWidth(0, 1, 0, 0).BorderColor(p.border)
	} else {
		bd := p.border
		if variant == btnPrimary {
			bd = p.primaryBg
		}
		b.BorderWidth(0, 0, 0, 1).BorderColor(bd)
	}
	return b
}

func dialogFooter(c *ui.Context, lead, right func()) {
	p := pal(c)
	ui.Row(c).FillWidth().Height(44).Background(p.bg).
		BorderWidth(1, 0, 0, 0).BorderColor(p.navRule).AlignItems(ui.Stretch).Children(func() {
		if lead != nil {
			lead()
		}
		ui.Spacer(c)
		if right != nil {
			right()
		}
	})
}

func (s *Screen) sourceFooter(c *ui.Context) {
	v := &s.sourceForm.source
	dialogFooter(c, func() {
		if v.ID != "" {
			footBtnIcon(c, "Delete", btnDanger, true, iconTrash, func() {
				s.saveAndClose(func() error { return s.service.DeleteSource(v.ID) })
			})
		}
	}, func() {
		footBtn(c, "Test", btnDefault, false, s.testSourceInForm)
		footBtn(c, "Save", btnPrimary, false, func() {
			src := buildSourceFromForm(*v)
			s.saveAndClose(func() error {
				if err := validateSource(src); err != nil {
					return err
				}
				_, err := s.service.SaveSource(src)
				if err == nil {
					delete(s.testResults, src.ID)
					s.checkAudioStreamSources()
				}
				return err
			})
		})
	})
}

func validateSource(v config.Source) error {
	if strings.TrimSpace(v.Name) == "" {
		return fmt.Errorf("Enter a source name")
	}
	if v.Type == config.SourceLocal && (v.Local == nil || strings.TrimSpace(v.Local.Path) == "") {
		return fmt.Errorf("Choose a music folder")
	}
	if v.Type == config.SourceSMB && (v.SMB == nil || v.SMB.Host == "" || v.SMB.Share == "") {
		return fmt.Errorf("Enter the host and share")
	}
	if (v.Type == config.SourceSubsonic && (v.Subsonic == nil || v.Subsonic.BaseURL == "")) ||
		(v.Type == config.SourceAudioStream && (v.AudioStream == nil || v.AudioStream.BaseURL == "")) ||
		(v.Type == config.SourceJellyfin && (v.Jellyfin == nil || v.Jellyfin.BaseURL == "")) {
		return fmt.Errorf("Enter the server URL")
	}
	return nil
}

func (s *Screen) ruleFooter(c *ui.Context) {
	m := &s.ruleForm.mapping
	dialogFooter(c, func() {
		if m.ID != "" {
			footBtnIcon(c, "Delete", btnDanger, true, iconTrash, func() {
				s.saveAndClose(func() error { return s.service.DeleteMapping(m.ID) })
			})
		}
	}, func() {
		if m.ID != "" {
			footBtnIcon(c, "Preview", btnDefault, false, iconEye, func() {
				id := m.ID
				s.ruleForm.preview = bannerMsg{text: "Scanning source and target...", variant: ""}
				runBG(s, func() (syncer.PreviewResult, error) {
					return s.service.PreviewMapping(id)
				}, func(res syncer.PreviewResult, err error) {
					if err != nil {
						s.ruleForm.preview = bannerMsg{text: err.Error(), variant: "err"}
						return
					}
					msg := fmt.Sprintf("Dry run: +%d add, ~%d update, -%d remove, %d unchanged (%s)",
						res.AddCount, res.UpdateCount, res.DeleteCount, res.SkipCount, fmtBytes(uint64(res.TransferSize)))
					if len(res.SamplePaths) > 0 {
						msg += "\n" + strings.Join(res.SamplePaths, " · ")
					}
					s.ruleForm.preview = bannerMsg{text: msg, variant: "ok"}
				})
			})
		}
		footBtn(c, "Save", btnPrimary, false, func() {
			mapping := *m
			s.saveAndClose(func() error {
				if mapping.FilterType != config.FilterAll && len(mapping.FilterValues) == 0 {
					return fmt.Errorf("Select at least one item or choose all")
				}
				if mapping.TargetSubDir != "" && !filepath.IsLocal(mapping.TargetSubDir) {
					return fmt.Errorf("Choose a relative folder inside the device")
				}
				_, err := s.service.SaveMapping(mapping)
				return err
			})
		})
	})
}

func (s *Screen) deviceSettingsBody(c *ui.Context) {
	p := pal(c)
	st := &s.deviceEdit
	d := &st.Device
	statusLbl, statusVar := "Offline", ""
	if st.Connected {
		statusLbl, statusVar = "Online", "ok"
	}

	sectionHead(c, "Location & storage", "", func() {
		ui.Row(c).FillHeight().Padding(0, 14).Background(p.surfaceSubtle).
			BorderWidth(0, 0, 0, 1).BorderColor(p.border).AlignItems(ui.Center).Children(func() {
			col := p.muted
			if statusVar == "ok" {
				col = p.ok
			}
			ui.Text(c, statusLbl).SingleLine().FontSize(11).Bold().TextColor(col)
		})
	})

	dialogBand(c, bandKV, false, func() {
		loc := st.MountPath
		if loc == "" {
			loc = d.CustomPath
		}
		if loc == "" {
			loc = d.LastMountPath
		}
		if loc == "" {
			loc = "Offline"
		}
		if d.VolumeSerial != "" {
			loc += " · Serial " + d.VolumeSerial
		}
		if st.TotalBytes > 0 {
			loc += fmt.Sprintf(" · %s free of %s", fmtBytes(st.FreeBytes), fmtBytes(st.TotalBytes))
		}
		ui.Text(c, loc).FontSize(12).TextColor(p.fgStrong).Selectable()
		if st.TotalBytes > 0 {
			progressBar(c, storageUsagePct(st.TotalBytes, st.FreeBytes), "ok")
		}
	})

	dialogBand(c, bandDefault, false, func() {
		field(c, "Device name", "", func() {
			styledInput(c, &d.Name, "", false).FillWidth().AutoFocus()
		})
	})
	dialogBand(c, bandSwitches, true, func() {
		switchRow(c, &d.AutoSync, "Auto-sync when attached", "Automatically sync enabled rules when plugged in.", true, true)
	})
}

func (s *Screen) deviceFooter(c *ui.Context) {
	st := &s.deviceEdit
	d := &st.Device
	dialogFooter(c, func() {
		footBtnIcon(c, "Remove", btnDanger, true, iconTrash, func() {
			s.saveAndClose(func() error { return s.service.DeleteDevice(d.ID) })
		})
	}, func() {
		if st.Connected {
			footBtn(c, "Sync now", btnDefault, false, func() {
				id := d.ID
				s.closeModal()
				run(s, func() (string, error) { return s.service.SyncDevice(id) }, func(string) {})
			})
		}
		footBtn(c, "Save", btnPrimary, false, func() {
			dev := *d
			s.saveAndClose(func() error {
				if strings.TrimSpace(dev.Name) == "" {
					return fmt.Errorf("Enter a name")
				}
				_, err := s.service.UpdateDevice(dev)
				return err
			})
		})
	})
}

func (s *Screen) stepDots(c *ui.Context, step int) {
	p := pal(c)
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		paneCount(c, fmt.Sprintf("0%d/04", step+1))
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			for i := 0; i < 4; i++ {
				w := float32(14)
				col := p.borderStrong
				if i == step {
					w = 24
					col = p.fgStrong
				} else if i < step {
					col = p.ok
				}
				ui.Box(c).Size(w, 4).Background(col)
			}
		})
	})
}

func (s *Screen) completeOnboarding(syncDeviceID string) {
	if s.service == nil {
		s.closeModal()
		return
	}
	next := s.Config.Settings
	next.OnboardingCompleted = true
	next.AutoSyncOnAttach = s.wizard.autoSyncAttach
	next.MinimizeToTray = s.wizard.minimizeToTray
	s.saveAndClose(func() error {
		if _, err := s.service.UpdateSettings(next); err != nil {
			return err
		}
		if syncDeviceID != "" {
			_, _ = s.service.SyncDevice(syncDeviceID)
		}
		return nil
	})
}

func (s *Screen) onboardingStep0(c *ui.Context) {
	p := pal(c)
	ui.Row(c).FillWidth().Height(44).Padding(0, 0, 0, 16).Background(p.bg).
		BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Children(func() { s.stepDots(c, 0) })
		footBtn(c, "Skip", btnGhost, false, func() { s.completeOnboarding("") })
	})

	ui.Column(c).FillWidth().Grow(1).Basis(0).Children(func() {
		hero := ui.Column(c).FillWidth().Grow(1).Basis(0).Center().Padding(28, 24).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.navRule)
		dotGrid(hero, p)
		hero.Children(func() {
			ui.Text(c, "Welcome to AudioSync").FontSize(19).Bold().TextColor(p.fgStrong)
			ui.Text(c, "Sync your music libraries to USB players, SD cards, and local folders.").
				FontSize(13).TextColor(p.muted).MaxWidth(420).TextAlign(ui.Center)
		})

		cards := []struct {
			idx, title, desc string
			icon             *ui.SVG
			sqVar            string
		}{
			{"01", "Connect music", "AudioStream, Navidrome, Jellyfin, SMB, or local folders.", iconSources, ""},
			{"02", "Pick device", "Auto-detects USB & SD drives on plug-in.", iconDevices, "ok"},
			{"03", "Create rule", "Pick scope, folder layout, and optional audio conversion.", iconMappings, ""},
		}
		ui.Grid(c).FillWidth().Columns(3).Background(p.surface).Children(func() {
			for i, card := range cards {
				col := ui.Column(c.Key("ob-card:" + card.idx)).FillWidth().Padding(16).Gap(8)
				surfaceSheen(col, p)
				if i < 2 {
					col.BorderWidth(0, 1, 0, 0).BorderColor(p.border)
				}
				col.Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						faintText(c, card.idx)
						squircle(c, card.icon, 28, card.sqVar)
					})
					ui.Text(c, card.title).FontSize(13).Bold().TextColor(p.fgStrong)
					ui.Text(c, card.desc).FontSize(11.5).TextColor(p.muted)
				})
			}
		})
	})

	dialogFooter(c, nil, func() {
		footBtn(c, "Start setup", btnPrimary, false, func() {
			s.wizard.step = 1
			s.sourceForm = sourceFormState{
				source: config.Source{
					Type:        config.SourceAudioStream,
					Name:        sourceTypeLabel(config.SourceAudioStream),
					Enabled:     true,
					Local:       &config.LocalConfig{Recursive: true, AudioOnly: true},
					SMB:         &config.SMBConfig{Port: 445, AudioOnly: true},
					Jellyfin:    &config.JellyfinConfig{},
					Subsonic:    &config.SubsonicConfig{UseStreamFallback: true},
					AudioStream: &config.AudioStreamConfig{BaseURL: "http://localhost:3000"},
				},
			}
		})
	})
}

func (s *Screen) onboardingBody(c *ui.Context) {
	p := pal(c)
	switch s.wizard.step {
	case 1:
		s.sourceFormView(c, false, true)
	case 2:
		s.devicePickerView(c, "onboarding", func(devID string) {
			s.wizard.createdDeviceID = devID
			s.wizard.step = 3
			if len(s.Config.Sources) > 0 && len(s.Config.Devices) > 0 {
				srcID := s.wizard.createdSourceID
				if srcID == "" {
					srcID = s.Config.Sources[0].ID
				}
				s.initRuleForm(config.SyncMapping{
					SourceID:            srcID,
					DeviceID:            devID,
					Enabled:             true,
					TargetSubDir:        "Music",
					SyncMode:            config.SyncMirror,
					FolderStructure:     config.StructurePreserve,
					FilterType:          config.FilterAll,
					ConvertSkipMatching: true,
				})
			}
		})
	case 3:
		if len(s.Config.Sources) > 0 && len(s.Config.Devices) > 0 {
			s.ruleFormView(c, false)
		} else {
			dialogBand(c, bandKV, false, func() {
				label(c, "Almost ready").Bold()
				ui.Text(c, "You can create a sync rule anytime from the Rules page once you have both a source and a device.").
					FontSize(12).TextColor(p.muted)
			})
		}
		sectionHead(c, "Preferences", "", nil)
		dialogBand(c, bandSwitches, true, func() {
			switchRow(c, &s.wizard.autoSyncAttach, "Auto-sync when plugged in", "Start syncing automatically when a registered drive attaches.", true, false)
			switchRow(c, &s.wizard.minimizeToTray, "Minimize to tray when closed", "Keep AudioSync running quietly in the background.", false, true)
		})
	}
}

func (s *Screen) onboardingFooter(c *ui.Context) {
	switch s.wizard.step {
	case 1:
		dialogFooter(c, func() {
			footBtn(c, "Back", btnGhost, true, func() { s.wizard.step = 0 })
		}, func() {
			footBtn(c, "Test", btnDefault, false, s.testSourceInForm)
			footBtn(c, "Skip", btnGhost, false, func() {
				s.devicePicker = devicePickerState{}
				s.wizard.step = 2
			})
			footBtn(c, "Save & continue", btnPrimary, false, func() {
				src := buildSourceFromForm(s.sourceForm.source)
				run(s, func() (app.AppState, error) {
					if err := validateSource(src); err != nil {
						return app.AppState{}, err
					}
					saved, err := s.service.SaveSource(src)
					if err != nil {
						return app.AppState{}, err
					}
					s.wizard.createdSourceID = saved.ID
					return s.service.GetState(), nil
				}, func(st app.AppState) {
					s.Config, s.Statuses, s.Detected = st.Config, st.Statuses, st.Detected
					s.devicePicker = devicePickerState{}
					s.wizard.step = 2
				})
			})
		})
	case 2:
		dialogFooter(c, func() {
			footBtn(c, "Back", btnGhost, true, func() { s.wizard.step = 1 })
		}, func() {
			footBtn(c, "Plug in later", btnGhost, false, func() {
				s.wizard.step = 3
			})
		})
	case 3:
		canLink := len(s.Config.Sources) > 0 && len(s.Config.Devices) > 0
		devID := s.ruleForm.mapping.DeviceID
		if devID == "" {
			devID = s.wizard.createdDeviceID
		}
		devOnline := false
		for _, st := range s.Statuses {
			if st.Device.ID == devID && st.Connected {
				devOnline = true
				break
			}
		}
		finish := func(andSync bool) {
			run(s, func() (bool, error) {
				if canLink {
					if _, err := s.service.SaveMapping(s.ruleForm.mapping); err != nil {
						return false, err
					}
				}
				return true, nil
			}, func(bool) {
				if andSync {
					s.completeOnboarding(devID)
				} else {
					s.completeOnboarding("")
				}
			})
		}
		dialogFooter(c, func() {
			footBtn(c, "Back", btnGhost, true, func() { s.wizard.step = 2 })
		}, func() {
			if canLink && devOnline {
				footBtn(c, "Finish", btnSoft, false, func() { finish(false) })
				footBtn(c, "Finish & sync now", btnPrimary, false, func() { finish(true) })
			} else {
				footBtn(c, "Finish setup", btnPrimary, false, func() { finish(false) })
			}
		})
	}
}

func (s *Screen) activityBody(c *ui.Context) {
	p := pal(c)
	jobs := s.Jobs
	if len(jobs) > 8 {
		jobs = jobs[:8]
	}
	logs := s.Logs
	if len(logs) > 60 {
		logs = logs[len(logs)-60:]
	}

	sectionHead(c, "Recent sync jobs", fmt.Sprint(len(jobs)), nil)
	if len(jobs) == 0 {
		ui.Column(c).FillWidth().Grow(1).Basis(0).BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).Children(func() {
			emptyPane(c, iconMappings, "", "No sync jobs recorded yet.", "", nil)
		})
	} else {
		ui.Scroll(c.Key("act-jobs")).FillWidth().MaxHeight(200).BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for i, j := range jobs {
					job := j
					r := ui.Row(c.Key("ajob:"+job.ID)).FillWidth().MinHeight(58).Padding(0, 0, 0, 16).
						BorderWidth(0, 0, 1, 0).BorderColor(p.border).AlignItems(ui.Stretch)
					surfaceSheen(r, p)
					r.Children(func() {
						ui.Row(c).Grow(1).Basis(0).Padding(10, 12, 10, 0).Gap(12).AlignItems(ui.Center).Children(func() {
							faintText(c, fmt.Sprintf("%02d", i+1)).Width(20)
							ui.Column(c).Grow(1).Basis(0).Gap(2).Clip().Children(func() {
								label(c, job.DeviceName).Bold()
								hint(c, jobStatsSummary(job))
							})
						})
						vRule(c, p.border)
						pill(c, string(job.Status), jobStatusVariant(job.Status, "accent")).FillHeight().Padding(0, 14)
					})
				}
			})
		})
	}

	sectionHead(c, "Event log", fmt.Sprint(len(logs)), nil)
	if len(logs) == 0 {
		ui.Column(c).FillWidth().Grow(1).Basis(0).Children(func() {
			emptyPane(c, iconSources, "", "No events yet.", "", nil)
		})
	} else {
		ui.Scroll(c.Key("act-logs")).FillWidth().Grow(1).Basis(0).Background(p.bg).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for i := len(logs) - 1; i >= 0; i-- {
					l := logs[i]
					lv := ""
					switch l.Level {
					case "error":
						lv = "danger"
					case "warn":
						lv = "warn"
					}
					ui.Row(c.Key(fmt.Sprintf("log:%d:%d", i, l.Timestamp))).FillWidth().Padding(9, 16).Gap(10).
						Background(p.surface).BorderWidth(0, 0, 1, 0).BorderColor(p.border).AlignItems(ui.Center).Children(func() {
						faintText(c, fmtTime(l.Timestamp))
						pill(c, l.Level, lv)
						ui.Text(c, l.Message).FontSize(12).TextColor(p.fg).Grow(1).Basis(0).Selectable()
					})
				}
			})
		})
	}
}

func (s *Screen) jobDetailBody(c *ui.Context) {
	p := pal(c)
	var job *syncer.SyncJob
	for i := range s.Jobs {
		if s.Jobs[i].ID == s.jobID {
			job = &s.Jobs[i]
			break
		}
	}
	if job == nil {
		emptyPane(c, iconMappings, "", "Job not found.", "", nil)
		return
	}

	running := isActiveJob(*job)
	dotState := ""
	if running {
		dotState = "live"
	} else if job.Status == syncer.JobCompleted {
		dotState = "online"
	}
	tsText := fmtTime(job.FinishedAt)
	if running {
		tsText = fmtSpeed(job.SpeedBPS)
	} else if job.FinishedAt == 0 {
		tsText = fmtTime(job.StartedAt)
	}

	ui.Row(c).FillWidth().Height(36).Padding(0, 0, 0, 16).Background(p.surfaceRaised).
		BorderWidth(0, 0, 1, 0).BorderColor(p.border).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Grow(1).Basis(0).Gap(8).AlignItems(ui.Center).Children(func() {
			statusDot(c, dotState)
			hint(c, tsText)
		})
		pill(c, string(job.Status), jobStatusVariant(job.Status, "live")).FillHeight().Padding(0, 14)
	})

	dialogBand(c, bandSheen, false, func() {
		hint(c, fmt.Sprintf("%d/%d files · %s", job.FilesDone, job.FilesTotal, jobStatsSummary(*job)))
		barVar := "live"
		if job.Status == syncer.JobCompleted {
			barVar = "ok"
		}
		progressBar(c, jobProgress(*job), barVar)
	})

	if job.Error != "" {
		testBanner(c, job.Error, "err")
	}

	transfers := job.ActiveTransfers
	sectionHead(c, "Concurrent transfers", fmt.Sprint(len(transfers)), nil)
	if len(transfers) == 0 {
		msg := "All transfers finished."
		if running {
			msg = "Preparing next batch..."
		}
		ui.Column(c).FillWidth().Grow(1).Basis(0).Children(func() {
			emptyPane(c, iconMappings, "", msg, "", nil)
		})
		return
	}

	ui.Scroll(c.Key("jd-transfers")).FillWidth().Grow(1).Basis(0).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			for _, tr := range transfers {
				t := tr
				rowEl := ui.Column(c.Key("tr:"+t.ID)).FillWidth().Padding(12, 16).Gap(8).
					BorderWidth(0, 0, 1, 0).BorderColor(p.border)
				surfaceSheen(rowEl, p)
				rowEl.Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Column(c).Grow(1).Basis(0).Gap(2).Clip().Children(func() {
							label(c, t.Filename).Bold()
							hint(c, t.RelPath)
						})
						stLbl, stVar := "Writing", "accent"
						if t.Stage == "converting" {
							stLbl, stVar = "Converting", "warn"
						} else if t.Stage == "downloading" {
							stLbl, stVar = "Downloading", "live"
						}
						pill(c, stLbl, stVar)
					})
					var pct float32
					if t.BytesTotal > 0 {
						pct = min(1, max(0, float32(t.BytesDone)/float32(t.BytesTotal)))
					}
					barVar := "live"
					if t.Stage == "converting" {
						barVar = "warn"
					}
					progressBar(c, pct, barVar)
					bTxt := fmtBytes(uint64(t.BytesDone))
					if t.BytesTotal > 0 {
						bTxt = fmt.Sprintf("%s / %s", fmtBytes(uint64(t.BytesDone)), fmtBytes(uint64(t.BytesTotal)))
					}
					faintText(c, bTxt)
				})
			}
		})
	})
}

func (s *Screen) jobDetailFooter(c *ui.Context) {
	running := false
	for _, j := range s.Jobs {
		if j.ID == s.jobID && isActiveJob(j) {
			running = true
			break
		}
	}
	dialogFooter(c, func() {
		if running {
			footBtn(c, "Cancel sync", btnDanger, true, func() {
				if s.service != nil {
					s.service.CancelJob(s.jobID)
				}
			})
		}
	}, func() {
		footBtn(c, "Done", btnPrimary, false, s.closeModal)
	})
}
