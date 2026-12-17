package desktop

import (
	"fmt"
	"time"

	"audiosync/internal/app"
	"audiosync/internal/config"
	"audiosync/internal/devices"
	"audiosync/internal/sources"
	"github.com/egoist/mygo/ui"
)

func (s *Screen) overviewView(c *ui.Context) {
	p := pal(c)
	cfg := s.Config
	needsSetup := len(cfg.Sources) == 0 || len(cfg.Devices) == 0 || len(cfg.Mappings) == 0

	ui.Column(c).FillWidth().Grow(1).Basis(0).Background(p.bg).Children(func() {
		if needsSetup {
			banner := ui.ButtonBase(c).Label("Finish setting up AudioSync").
				FillWidth().MinHeight(56).BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).
				AlignItems(ui.Stretch).OnClick(s.openOnboarding)
			if banner.Hovered() {
				banner.Background(p.surfaceSubtle)
			} else {
				dotGrid(banner, p)
			}
			banner.Children(func() {
				ui.Row(c).Grow(1).Basis(0).Padding(10, 14, 10, 16).Gap(14).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(2).Clip().Children(func() {
						label(c, "Finish setting up AudioSync").Bold()
						hint(c, "Connect a music source, pick a device, and choose what to sync.")
					})
				})
				ui.Row(c).FillHeight().Padding(0, 20).Background(p.primaryBg).
					BorderWidth(0, 0, 0, 1).BorderColor(p.navRule).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Start guide").SingleLine().FontSize(12).Bold().TextColor(p.primaryFg)
				})
			})
		}

		s.transfersBanner(c, s.activeJobs())

		w, _ := c.Size()
		if w*fontScale(s.Config.Settings.FontSize) < 740 {
			ui.Scroll(c).FillWidth().Grow(1).Basis(0).Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					s.sourcesPane(c, false)
					hRule(c, p.navRule)
					s.devicesPane(c, false)
					hRule(c, p.navRule)
					s.rulesPane(c, false)
				})
			})
			return
		}

		ui.Row(c).FillWidth().Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(5).Basis(0).Children(func() {
				ui.Column(c).FillWidth().Grow(1).Basis(0).Children(func() { s.sourcesPane(c, true) })
				hRule(c, p.navRule)
				ui.Column(c).FillWidth().Grow(1).Basis(0).Children(func() { s.devicesPane(c, true) })
			})
			vRule(c, p.navRule)
			ui.Column(c).Grow(7).Basis(0).Children(func() { s.rulesPane(c, true) })
		})
	})
}

func (s *Screen) paneHead(c *ui.Context, title, count, addTip string, addDisabled bool, onNav, onAdd func()) {
	p := pal(c)
	ui.Row(c).FillWidth().Height(44).Background(p.bg).BorderWidth(0, 0, 1, 0).BorderColor(p.border).AlignItems(ui.Stretch).Children(func() {
		navBtn := ui.ButtonBase(c).Label(title).Grow(1).Basis(0).FillHeight().
			Padding(0, 16).Gap(8).AlignItems(ui.Center).Justify(ui.Start).OnClick(onNav)
		var shift float32
		arrowCol := p.faint
		if navBtn.Hovered() {
			navBtn.Background(p.surfaceSubtle)
			shift = 3
			arrowCol = p.fgStrong
		}
		dx := navBtn.Animate("chevron", shift, 140*time.Millisecond)
		navBtn.Children(func() {
			ui.Text(c, title).SingleLine().FontSize(13).Bold().TextColor(p.fgStrong)
			paneCount(c, count)
			ui.Icon(c, iconArrowRight).Size(14, 14).TextColor(arrowCol).Translate(dx, 0)
		})
		vRule(c, p.border)
		addBtn := iconBtn(c, iconPlus, 16, addTip, false, onAdd).Disabled(addDisabled)
		if addDisabled {
			addBtn.Opacity(0.38)
		}
	})
}

func (s *Screen) testSourceRow(src config.Source) {
	if s.testResults == nil {
		s.testResults = make(map[string]sourceTestResult)
	}
	s.testResults[src.ID] = sourceTestResult{testing: true}
	runBG(s, func() (sources.ConnectionInfo, error) {
		return s.service.TestSource(src)
	}, func(info sources.ConnectionInfo, err error) {
		if s.testResults == nil {
			s.testResults = make(map[string]sourceTestResult)
		}
		if err != nil {
			s.testResults[src.ID] = sourceTestResult{ok: false, message: err.Error()}
			return
		}
		s.testResults[src.ID] = sourceTestResult{ok: info.OK, message: info.Message}
	})
}

func (s *Screen) checkAudioStreamSources() {
	if s.service == nil {
		return
	}
	for _, src := range s.Config.Sources {
		source := src
		if !source.Enabled || source.Type != config.SourceAudioStream || source.AudioStream == nil {
			continue
		}
		runBG(s, func() (string, error) {
			return s.service.CheckSourceCompatibility(source), nil
		}, func(msg string, _ error) {
			if msg == "" {
				return
			}
			if s.testResults == nil {
				s.testResults = make(map[string]sourceTestResult)
			}
			s.testResults[source.ID] = sourceTestResult{ok: false, message: msg}
		})
	}
}

func (s *Screen) renderSourceRows(c *ui.Context) {
	p := pal(c)
	for i, src := range s.Config.Sources {
		source := src
		sub := describeSource(source)
		if !source.Enabled {
			sub += " · Paused"
		}
		var subCol ui.Color
		actionLbl := "Test"
		testing := false
		if res, ok := s.testResults[source.ID]; ok {
			if res.testing {
				actionLbl = "Testing..."
				testing = true
			} else if res.message != "" {
				sub = res.message
				if res.ok {
					subCol = p.ok
				} else {
					subCol = p.danger
				}
			}
		}
		gridRow(c, gridRowOpts{
			key:        "src:" + source.ID,
			index:      i + 1,
			icon:       sourceTypeIcon(source.Type),
			title:      source.Name,
			sub:        sub,
			subColor:   subCol,
			action:     actionLbl,
			actionKind: btnFlush,
			disabled:   testing,
			onEdit:     func() { s.openSourceDialog(&source) },
			onAction:   func() { s.testSourceRow(source) },
		})
	}
}

func (s *Screen) sourcesPane(c *ui.Context, scrollable bool) {
	s.paneHead(c, "Sources", fmt.Sprint(len(s.Config.Sources)), "Add source", false,
		func() { s.navigate(pageSources) },
		func() { s.openSourceDialog(nil) },
	)
	if len(s.Config.Sources) == 0 {
		emptyPane(c, iconSources, "", "No music sources yet. Add a server, SMB share, or local folder.", "Add source", func() {
			s.openSourceDialog(nil)
		})
		return
	}
	body := func() {
		ui.Column(c).FillWidth().Children(func() { s.renderSourceRows(c) })
	}
	if scrollable {
		ui.Scroll(c.Key("scroll:sources")).FillWidth().Grow(1).Basis(0).Children(body)
	} else {
		body()
	}
}

func (s *Screen) devicesPane(c *ui.Context, scrollable bool) {
	var connected []devices.DeviceStatus
	for _, st := range s.Statuses {
		if st.Connected {
			connected = append(connected, st)
		}
	}
	s.paneHead(c, "Connected devices", fmt.Sprintf("%d/%d", len(connected), len(s.Statuses)), "Add target device", false,
		func() { s.navigate(pageDevices) },
		s.openAddDeviceDialog,
	)
	if len(connected) == 0 {
		emptyPane(c, iconDevices, "", "No devices plugged in right now.", "", nil)
		return
	}
	body := func() {
		ui.Column(c).FillWidth().Children(func() {
			for i, st := range connected {
				status := st
				d := status.Device
				sub := status.MountPath
				if status.TotalBytes > 0 {
					sub = fmtBytes(status.FreeBytes) + " free"
				}
				enabledCount := 0
				for _, m := range s.Config.Mappings {
					if m.DeviceID == d.ID && m.Enabled {
						enabledCount++
					}
				}
				gridRow(c, gridRowOpts{
					key:        "dev:" + d.ID,
					index:      i + 1,
					icon:       deviceIcon(d.CustomPath),
					iconStyle:  "ok",
					title:      d.Name,
					sub:        sub,
					action:     "Sync",
					actionKind: btnFlush,
					disabled:   enabledCount == 0,
					onEdit:     func() { s.openDeviceDialog(status) },
					onAction: func() {
						run(s, func() (string, error) { return s.service.SyncDevice(d.ID) }, func(string) {})
					},
				})
			}
		})
	}
	if scrollable {
		ui.Scroll(c.Key("scroll:devices")).FillWidth().Grow(1).Basis(0).Children(body)
	} else {
		body()
	}
}

func (s *Screen) renderRuleRows(c *ui.Context) {
	srcs := make(map[string]config.Source, len(s.Config.Sources))
	devs := make(map[string]config.Device, len(s.Config.Devices))
	stats := make(map[string]devices.DeviceStatus, len(s.Statuses))
	for _, v := range s.Config.Sources {
		srcs[v.ID] = v
	}
	for _, v := range s.Config.Devices {
		devs[v.ID] = v
	}
	for _, v := range s.Statuses {
		stats[v.Device.ID] = v
	}

	for i, m := range s.Config.Mappings {
		mapping := m
		src := srcs[mapping.SourceID]
		dev := devs[mapping.DeviceID]
		st := stats[mapping.DeviceID]
		srcName := src.Name
		if srcName == "" {
			srcName = "Source"
		}
		devName := dev.Name
		if devName == "" {
			devName = "Device"
		}
		gridRow(c, gridRowOpts{
			key:        "rule:" + mapping.ID,
			index:      i + 1,
			icon:       sourceTypeIcon(src.Type),
			title:      srcName,
			titleRight: devName,
			sub:        ruleSubtext(mapping),
			tags:       ruleTags(mapping, st.Connected),
			action:     "Sync",
			actionKind: btnFlush,
			disabled:   !st.Connected || !mapping.Enabled,
			onEdit:     func() { s.openRuleDialog(&mapping) },
			onAction: func() {
				run(s, func() (string, error) { return s.service.SyncMapping(mapping.ID) }, func(string) {})
			},
		})
	}
}

func (s *Screen) rulesPane(c *ui.Context, scrollable bool) {
	canCreate := len(s.Config.Sources) > 0 && len(s.Config.Devices) > 0
	enabled := 0
	for _, m := range s.Config.Mappings {
		if m.Enabled {
			enabled++
		}
	}
	s.paneHead(c, "Sync rules", fmt.Sprintf("%d/%d", enabled, len(s.Config.Mappings)), "New rule", !canCreate,
		func() { s.navigate(pageRules) },
		func() { s.openRuleDialog(nil) },
	)
	if len(s.Config.Mappings) == 0 {
		msg := "Add a source and a device first to create sync rules."
		cta := ""
		var onCTA func()
		if canCreate {
			msg = "No rules yet. Create one to link a source and device."
			cta = "New rule"
			onCTA = func() { s.openRuleDialog(nil) }
		}
		emptyPane(c, iconMappings, "", msg, cta, onCTA)
		return
	}
	body := func() {
		ui.Column(c).FillWidth().Children(func() { s.renderRuleRows(c) })
	}
	if scrollable {
		ui.Scroll(c.Key("scroll:rules")).FillWidth().Grow(1).Basis(0).Children(body)
	} else {
		body()
	}
}

func (s *Screen) sourcesView(c *ui.Context) {
	p := pal(c)
	pageHead(c, "Sources", func() { s.navigate(pageOverview) }, func() {
		vRule(c, p.border)
		iconBtn(c, iconPlus, 18, "Add source", true, func() { s.openSourceDialog(nil) })
	})
	if len(s.Config.Sources) == 0 {
		emptyPane(c, iconSources, "No music sources yet", "Add AudioStream, Subsonic / Navidrome, Jellyfin, an SMB share, or a local folder.", "Add source", func() {
			s.openSourceDialog(nil)
		})
		return
	}
	ui.Scroll(c.Key("subview:sources")).FillWidth().Grow(1).Basis(0).Background(p.bg).Children(func() {
		ui.Column(c).FillWidth().Children(func() { s.renderSourceRows(c) })
	})
}

func (s *Screen) devicesView(c *ui.Context) {
	p := pal(c)
	pageHead(c, "Devices", func() { s.navigate(pageOverview) }, func() {
		vRule(c, p.border)
		iconBtn(c, iconRefresh, 16, "Rescan drives", false, func() {
			run(s, func() (app.AppState, error) {
				s.service.RefreshDevices()
				return s.service.GetState(), nil
			}, func(st app.AppState) {
				s.Config, s.Statuses, s.Detected = st.Config, st.Statuses, st.Detected
			})
		})
		vRule(c, p.border)
		iconBtn(c, iconPlus, 18, "Add target device", true, s.openAddDeviceDialog)
	})

	var unregistered []devices.DetectedVolume
	for _, d := range s.Detected {
		if !d.Registered {
			unregistered = append(unregistered, d)
		}
	}

	if len(unregistered) == 0 && len(s.Statuses) == 0 {
		emptyPane(c, iconDevices, "No registered devices", "Plug in a USB player or SD card to register it, or add a local folder target.", "Add device", s.openAddDeviceDialog)
		return
	}

	ui.Scroll(c.Key("subview:devices")).FillWidth().Grow(1).Basis(0).Background(p.bg).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			if len(unregistered) > 0 {
				sectionHead(c, "Detected drives", "", nil)
				for _, vol := range unregistered {
					v := vol
					detectedVolumeRow(c, v, 0, "row", func() {
						btn(c, "Add", btnPrimary, true, func() {
							run(s, func() (app.AppState, error) {
								if _, err := s.service.RegisterDevice(v.MountPath, v.VolumeLabel); err != nil {
									return app.AppState{}, err
								}
								return s.service.GetState(), nil
							}, func(st app.AppState) {
								s.Config, s.Statuses, s.Detected = st.Config, st.Statuses, st.Detected
							})
						}).FillHeight().Padding(0, 16)
					})
				}
			}

			if len(unregistered) > 0 && len(s.Statuses) > 0 {
				sectionHead(c, "Registered devices", "", nil)
			}

			if len(s.Statuses) == 0 {
				emptyPane(c, iconDevices, "No registered devices", "Plug in a USB player or SD card to register it, or add a local folder target.", "Add device", s.openAddDeviceDialog)
				return
			}

			w, _ := c.Size()
			cols := max(1, int(w/280))
			ui.Grid(c).FillWidth().Columns(cols).Background(p.bg).Children(func() {
				for i, st := range s.Statuses {
					status := st
					d := status.Device
					mappingCount := 0
					for _, m := range s.Config.Mappings {
						if m.DeviceID == d.ID {
							mappingCount++
						}
					}
					s.deviceTile(c, status, i+1, mappingCount)
				}
			})
		})
	})
}

func (s *Screen) deviceTile(c *ui.Context, st devices.DeviceStatus, index, mappingCount int) {
	p := pal(c)
	d := st.Device
	tile := ui.ButtonBase(c.Key("tile:"+d.ID)).Label(d.Name).
		FillWidth().Column().Padding(16).Gap(12).AlignItems(ui.Stretch).
		BorderWidth(0, 1, 1, 0).BorderColor(p.border).
		OnClick(func() { s.openDeviceDialog(st) })
	if tile.Hovered() {
		tile.Background(p.surfaceSubtle)
	} else {
		tile.Background(p.surface)
	}

	tile.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				faintText(c, fmt.Sprintf("%02d", index)).Width(20)
				sqVariant := ""
				if st.Connected {
					sqVariant = "ok"
				}
				squircle(c, deviceIcon(d.CustomPath), 34, sqVariant)
			})
			disabled := !st.Connected || mappingCount == 0
			btn(c, "Sync", btnDefault, true, func() {
				run(s, func() (string, error) { return s.service.SyncDevice(d.ID) }, func(string) {})
			}).Disabled(disabled)
		})

		ui.Column(c).FillWidth().Gap(3).Children(func() {
			label(c, d.Name).Bold()
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				dotState := ""
				sub := "Offline"
				if st.Connected {
					dotState = "online"
					if st.TotalBytes > 0 {
						sub = fmtBytes(st.FreeBytes) + " free"
					} else {
						sub = st.MountPath
					}
				}
				statusDot(c, dotState)
				hint(c, sub)
			})
		})

		if st.TotalBytes > 0 {
			progressBar(c, storageUsagePct(st.TotalBytes, st.FreeBytes), "ok")
		}
	})
}

func (s *Screen) rulesView(c *ui.Context) {
	p := pal(c)
	canCreate := len(s.Config.Sources) > 0 && len(s.Config.Devices) > 0
	pageHead(c, "Sync rules", func() { s.navigate(pageOverview) }, func() {
		vRule(c, p.border)
		addBtn := iconBtn(c, iconPlus, 18, "New rule", true, func() { s.openRuleDialog(nil) }).Disabled(!canCreate)
		if !canCreate {
			addBtn.Opacity(0.38)
		}
	})
	if !canCreate {
		emptyPane(c, iconMappings, "Add a source and a device first", "Once you have at least one source and one device, you can link them here.", "", nil)
		return
	}
	if len(s.Config.Mappings) == 0 {
		emptyPane(c, iconMappings, "No sync rules yet", "Create a rule to sync an entire library or pick specific albums, artists, or playlists.", "New rule", func() {
			s.openRuleDialog(nil)
		})
		return
	}
	ui.Scroll(c.Key("subview:rules")).FillWidth().Grow(1).Basis(0).Background(p.bg).Children(func() {
		ui.Column(c).FillWidth().Children(func() { s.renderRuleRows(c) })
	})
}
