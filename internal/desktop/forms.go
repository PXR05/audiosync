package desktop

import (
	"fmt"
	"slices"
	"strings"

	"cymatic-sync/internal/app"
	"cymatic-sync/internal/config"
	"cymatic-sync/internal/sources"
	"cymatic-sync/internal/syncer"
	"github.com/egoist/mygo/ui"
)

var sourceTypeOptions = []struct {
	kind  config.SourceType
	title string
	desc  string
}{
	{config.SourceAudioStream, "AudioStream", "Your AudioStream server"},
	{config.SourceSubsonic, "Subsonic", "Navidrome / OpenSubsonic"},
	{config.SourceJellyfin, "Jellyfin", "Jellyfin audio library"},
	{config.SourceLocal, "Local folder", "Music folder on this PC"},
	{config.SourceSMB, "SMB share", "NAS or network folder"},
}

func buildSourceFromForm(v config.Source) config.Source {
	if strings.TrimSpace(v.Name) == "" {
		v.Name = sourceTypeLabel(v.Type)
	}
	if v.Type != config.SourceLocal {
		v.Local = nil
	}
	if v.Type != config.SourceSMB {
		v.SMB = nil
	}
	if v.Type != config.SourceJellyfin {
		v.Jellyfin = nil
	}
	if v.Type != config.SourceAudioStream {
		v.AudioStream = nil
	}
	if v.Type != config.SourceSubsonic {
		v.Subsonic = nil
	}
	return v
}

func (s *Screen) testSourceInForm() {
	src := buildSourceFromForm(s.sourceForm.source)
	s.sourceForm.testBanner = bannerMsg{text: "Testing connection...", variant: ""}
	runBG(s, func() (sources.ConnectionInfo, error) {
		return s.service.TestSource(src)
	}, func(info sources.ConnectionInfo, err error) {
		if err != nil {
			s.sourceForm.testBanner = bannerMsg{text: err.Error(), variant: "err"}
			return
		}
		v := "err"
		if info.OK {
			v = "ok"
		}
		msg := info.Message
		if msg == "" {
			if info.OK {
				msg = "Connected"
			} else {
				msg = "Connection failed"
			}
		}
		s.sourceForm.testBanner = bannerMsg{text: msg, variant: v}
	})
}

func (s *Screen) loadSourcePlaylists() {
	src := buildSourceFromForm(s.sourceForm.source)
	s.sourceForm.testBanner = bannerMsg{text: "Loading playlists...", variant: ""}
	runBG(s, func() ([]sources.PlaylistOption, error) {
		return s.service.FetchSourcePlaylists(src)
	}, func(pls []sources.PlaylistOption, err error) {
		if err != nil {
			s.sourceForm.testBanner = bannerMsg{text: err.Error(), variant: "err"}
			return
		}
		s.sourceForm.playlists = pls
		s.sourceForm.testBanner = bannerMsg{
			text:    fmt.Sprintf("Loaded %d playlist(s).", len(pls)),
			variant: "ok",
		}
	})
}

func (s *Screen) sourceFormView(c *ui.Context, showEnabledToggle, showDescriptions bool) {
	p := pal(c)
	sf := &s.sourceForm
	v := &sf.source

	if v.ID == "" {
		ui.Grid(c).FillWidth().Columns(5).Background(p.surfaceRaised).
			BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).Children(func() {
			for i, opt := range sourceTypeOptions {
				selected := v.Type == opt.kind
				tile := ui.ButtonBase(c.Key("st:"+string(opt.kind))).Label(opt.title).
					FillWidth().MinHeight(72).Padding(12, 10).Gap(8).Column().
					AlignItems(ui.Start).Justify(ui.Start).
					OnClick(func() {
						if v.Type == opt.kind {
							return
						}
						v.Type = opt.kind
						sf.testBanner = bannerMsg{}
						sf.playlists = nil
						if !sf.nameDirty {
							v.Name = opt.title
						}
					})
				if i < len(sourceTypeOptions)-1 {
					tile.BorderWidth(0, 1, 0, 0).BorderColor(p.border)
				}
				if selected {
					tile.Background(p.surface)
					tile.DrawOver(func(painter *ui.Painter, r ui.Rect) {
						painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, p.live, 0)
					})
				} else if tile.Hovered() {
					tile.Background(p.surfaceSubtle)
				}
				sqVar := ""
				if selected {
					sqVar = "inverted"
				}
				tile.Children(func() {
					squircle(c, sourceTypeIcon(opt.kind), 28, sqVar)
					ui.Text(c, opt.title).SingleLine().FontSize(11.5).Bold().TextColor(p.fgStrong)
				})
			}
		})

		if showDescriptions {
			desc := ""
			for _, opt := range sourceTypeOptions {
				if opt.kind == v.Type {
					desc = opt.desc
					break
				}
			}
			ui.Row(c).FillWidth().Height(32).Padding(0, 16).Background(p.bg).
				BorderWidth(0, 0, 1, 0).BorderColor(p.border).AlignItems(ui.Center).Children(func() {
				hint(c, desc)
			})
		}
	}

	dialogBand(c, bandDefault, false, func() {
		field(c, "Friendly name", "", func() {
			if styledInput(c, &v.Name, "e.g. Home Navidrome / Lossless folder", false).FillWidth().AutoFocus().Changed() {
				sf.nameDirty = strings.TrimSpace(v.Name) != ""
			}
		})
	})

	if showEnabledToggle {
		dialogBand(c, bandSwitches, false, func() {
			switchRow(c, &v.Enabled, "Source enabled", "", true, true)
		})
	}

	playlistPicker := func(pid, pname *string, emptyLabel string) {
		keys := []string{""}
		labels := []string{emptyLabel}
		seen := map[string]bool{"": true}
		for _, pl := range sf.playlists {
			keys = append(keys, pl.ID)
			labels = append(labels, fmt.Sprintf("%s (%d)", pl.Name, pl.Count))
			seen[pl.ID] = true
		}
		if *pid != "" && !seen[*pid] {
			lbl := *pname
			if lbl == "" {
				lbl = *pid
			}
			keys = append(keys, *pid)
			labels = append(labels, lbl)
		}
		field(c, "Playlist filter (optional)", "", func() {
			inputGroup(c, func() {
				if styledSelectKV(c, pid, keys, labels).Changed() {
					*pname = ""
					for _, pl := range sf.playlists {
						if pl.ID == *pid {
							*pname = pl.Name
							break
						}
					}
				}
			}, "Load", false, s.loadSourcePlaylists)
		})
	}

	ui.Column(c.Key("sf-fields:" + string(v.Type))).FillWidth().Children(func() {
		switch v.Type {
		case config.SourceLocal:
			l := v.Local
			dialogBand(c, bandDefault, false, func() {
				field(c, "Directory path", "", func() {
					inputGroupIcon(c, func() {
						styledInput(c, &l.Path, `C:\Music\FLAC`, false).FillWidth()
					}, "Browse", iconFolder, false, func() {
						run(s, func() (string, error) {
							return s.service.PickDirectory("Select local music folder")
						}, func(dir string) {
							if dir != "" {
								l.Path = dir
							}
						})
					})
				})
			})
			dialogBand(c, bandSwitches, true, func() {
				switchRow(c, &l.Recursive, "Include subfolders", "", true, false)
				switchRow(c, &l.AudioOnly, "Audio files only", "", false, false)
				switchRow(c, &l.IncludeSidecars, "Include .lrc lyrics & cover art", "", false, true)
			})

		case config.SourceAudioStream:
			a := v.AudioStream
			dialogBand(c, bandDefault, true, func() {
				field(c, "AudioStream server URL", "", func() {
					styledInput(c, &a.BaseURL, "http://localhost:3000", false).FillWidth()
				})
				fieldRow(c, func() {
					field(c, "Username", "", func() { styledInput(c, &a.Username, "", false).FillWidth() })
				}, func() {
					field(c, "Password", "", func() { styledInput(c, &a.Password, "", true).FillWidth() })
				})
				playlistPicker(&a.PlaylistID, &a.PlaylistName, "All library tracks")
			})

		case config.SourceSubsonic:
			b := v.Subsonic
			dialogBand(c, bandDefault, false, func() {
				field(c, "Server URL (Navidrome / OpenSubsonic)", "", func() {
					styledInput(c, &b.BaseURL, "https://music.example.com", false).FillWidth()
				})
				fieldRow(c, func() {
					field(c, "Username", "", func() { styledInput(c, &b.Username, "", false).FillWidth() })
				}, func() {
					field(c, "Password", "", func() { styledInput(c, &b.Password, "", true).FillWidth() })
				})
				playlistPicker(&b.PlaylistID, &b.PlaylistName, "All library tracks")
			})
			dialogBand(c, bandSwitches, true, func() {
				switchRow(c, &b.LegacyAuth, "Legacy hex password auth", "", true, false)
				switchRow(c, &b.UseStreamFallback, "Fallback to stream.view", "", false, true)
			})

		case config.SourceJellyfin:
			j := v.Jellyfin
			dialogBand(c, bandDefault, true, func() {
				field(c, "Jellyfin server URL", "", func() {
					styledInput(c, &j.BaseURL, "http://localhost:8096", false).FillWidth()
				})
				field(c, "API key (recommended) or username & password", "", func() {
					styledInput(c, &j.APIKey, "Optional if using username/password", true).FillWidth()
				})
				fieldRow(c, func() {
					field(c, "Username", "", func() { styledInput(c, &j.Username, "", false).FillWidth() })
				}, func() {
					field(c, "Password", "", func() { styledInput(c, &j.Password, "", true).FillWidth() })
				})
				playlistPicker(&j.PlaylistID, &j.PlaylistName, "All audio tracks")
			})

		case config.SourceSMB:
			b := v.SMB
			dialogBand(c, bandDefault, false, func() {
				fieldRow(c, func() {
					field(c, "Host / IP", "", func() { styledInput(c, &b.Host, "192.168.1.50", false).FillWidth() })
				}, func() {
					field(c, "Port", "", func() { styledNumber(c, &b.Port, 1, 65535, 0, nil) })
				})
				fieldRow(c, func() {
					field(c, "Share name", "", func() { styledInput(c, &b.Share, "music", false).FillWidth() })
				}, func() {
					field(c, "Subfolder (optional)", "", func() { styledInput(c, &b.SubPath, "Lossless", false).FillWidth() })
				})
				fieldRow(c, func() {
					field(c, "Username", "", func() { styledInput(c, &b.Username, "", false).FillWidth() })
				}, func() {
					field(c, "Password", "", func() { styledInput(c, &b.Password, "", true).FillWidth() })
				})
			})
			dialogBand(c, bandSwitches, true, func() {
				switchRow(c, &b.AudioOnly, "Audio files only", "", true, false)
				switchRow(c, &b.IncludeSidecars, "Include .lrc lyrics & cover art", "", false, true)
			})
		}
	})

	testBanner(c, sf.testBanner.text, sf.testBanner.variant)
}

func (s *Screen) devicePickerView(c *ui.Context, mode string, onPicked func(deviceID string)) {
	p := pal(c)
	dp := &s.devicePicker

	sectionHead(c, "Detected drives", fmt.Sprint(len(s.Detected)), func() {
		vRule(c, p.border)
		rescan := btnIcons(c, "Rescan", btnGhost, true, iconRefresh, nil, func() {
			dp.rescanning = true
			runBG(s, func() (app.AppState, error) {
				s.service.RefreshDevices()
				return s.service.GetState(), nil
			}, func(st app.AppState, _ error) {
				dp.rescanning = false
				s.Config, s.Statuses, s.Detected = st.Config, st.Statuses, st.Detected
			})
		}).FillHeight().Padding(0, 14).Disabled(dp.rescanning)
		rescan.BorderWidth(0)
	})

	if len(s.Detected) == 0 {
		ui.Column(c).FillWidth().MinHeight(140).Children(func() {
			emptyPane(c, iconUSB, "No USB or SD drives detected", "Plug in a player or card and it will appear here automatically.", "", nil)
		})
	} else {
		ui.Column(c).FillWidth().BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).Children(func() {
			for i, vol := range s.Detected {
				v := vol
				detectedVolumeRow(c, v, i+1, "option", func() {
					if mode != "onboarding" && v.Registered {
						ui.Row(c).FillHeight().Padding(0, 14).Background(p.okSoft).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "Added").SingleLine().FontSize(11).Bold().TextColor(p.ok)
						})
						return
					}
					lbl := "Add"
					if mode == "onboarding" {
						if v.Registered {
							lbl = "Select"
						} else {
							lbl = "Add & continue"
						}
					}
					act := btn(c, lbl, btnPrimary, true, func() {
						dp.registeringMnt = v.MountPath
						dp.errMsg = ""
						runBG(s, func() (string, error) {
							for _, st := range s.Statuses {
								if st.MountPath == v.MountPath {
									return st.Device.ID, nil
								}
							}
							dev, err := s.service.RegisterDevice(v.MountPath, v.VolumeLabel)
							if err != nil {
								return "", err
							}
							return dev.ID, nil
						}, func(devID string, err error) {
							dp.registeringMnt = ""
							if err != nil {
								dp.errMsg = err.Error()
								return
							}
							runBG(s, func() (app.AppState, error) { return s.service.GetState(), nil }, func(st app.AppState, _ error) {
								s.Config, s.Statuses, s.Detected = st.Config, st.Statuses, st.Detected
								onPicked(devID)
							})
						})
					}).FillHeight().Padding(0, 14).Disabled(dp.registeringMnt == v.MountPath)
					act.BorderWidth(0)
				})
			}
		})
	}

	sectionHead(c, "Local folder target", "", nil)
	dialogBand(c, bandDefault, true, func() {
		field(c, "Target folder", "", func() {
			inputGroupIcon(c, func() {
				styledInput(c, &dp.folderPath, "Choose a folder on this PC...", false).FillWidth().ReadOnly(true)
			}, "Browse", iconFolder, false, func() {
				dp.errMsg = ""
				run(s, func() (string, error) {
					return s.service.PickDirectory("Select target music folder")
				}, func(dir string) {
					if dir == "" {
						return
					}
					dp.folderPath = dir
					base := pathBasename(dir)
					cur := strings.TrimSpace(dp.folderName)
					if cur == "" || cur == dp.lastAutoName {
						dp.folderName = base
						dp.lastAutoName = base
					}
				})
			})
		})
		field(c, "Device name", "", func() {
			styledInput(c, &dp.folderName, "e.g. Walkman SD, Backup folder", false).FillWidth()
		})
		if dp.errMsg != "" {
			testBanner(c, dp.errMsg, "err")
		}
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
			hint(c, "Sync music into any folder on your computer.")
			btn(c, "Add folder", btnPrimary, true, func() {
				dir := strings.TrimSpace(dp.folderPath)
				if dir == "" {
					return
				}
				name := strings.TrimSpace(dp.folderName)
				if name == "" {
					name = pathBasename(dir)
				}
				dp.addingFolder = true
				dp.errMsg = ""
				runBG(s, func() (config.Device, error) {
					return s.service.AddFolderDevice(dir, name)
				}, func(dev config.Device, err error) {
					dp.addingFolder = false
					if err != nil {
						dp.errMsg = err.Error()
						return
					}
					runBG(s, func() (app.AppState, error) { return s.service.GetState(), nil }, func(st app.AppState, _ error) {
						s.Config, s.Statuses, s.Detected = st.Config, st.Statuses, st.Detected
						onPicked(dev.ID)
					})
				})
			}).Disabled(strings.TrimSpace(dp.folderPath) == "" || dp.addingFolder)
		})
	})
}

func (s *Screen) ensureRuleCatalog() {
	rf := &s.ruleForm
	sid := rf.mapping.SourceID
	if sid == "" || (rf.loadedSrcID == sid && !rf.loadingCat && rf.loadCatErr == "") {
		return
	}
	if s.service == nil {
		return
	}
	rf.loadingCat = true
	rf.loadCatErr = ""
	runBG(s, func() (sources.SourceCatalog, error) {
		return s.service.BrowseSourceCatalog(sid)
	}, func(cat sources.SourceCatalog, err error) {
		rf.loadingCat = false
		if err != nil {
			rf.loadCatErr = err.Error()
			rf.catalog = sources.SourceCatalog{}
			return
		}
		rf.catalog = cat
		rf.loadedSrcID = sid
	})
}

func (s *Screen) checkFFmpegForRule() {
	rf := &s.ruleForm
	if rf.ffmpegLoaded || s.service == nil {
		return
	}
	rf.ffmpegLoaded = true
	runBG(s, func() (syncer.FFmpegStatus, error) {
		return s.service.CheckFFmpeg(), nil
	}, func(st syncer.FFmpegStatus, _ error) {
		rf.ffmpeg = &st
	})
}

func (s *Screen) ruleTabs(c *ui.Context) {
	p := pal(c)
	titles := []string{"Destination", "Content", "Layout", "Audio"}
	ui.Row(c).FillWidth().Height(39).Background(p.surface).
		BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).AlignItems(ui.Stretch).Children(func() {
		for i, title := range titles {
			selected := s.ruleForm.tab == i
			tabBtn := ui.ButtonBase(c.Key("rtab:"+title)).Label(title).
				Grow(1).Basis(0).FillHeight().Padding(0, 10).Gap(6).Center().
				Disabled(s.busy).
				OnClick(func() { s.ruleForm.tab = i })
			if i < len(titles)-1 {
				tabBtn.BorderWidth(0, 1, 0, 0).BorderColor(p.border)
			}
			fg := p.faint
			idxCol := p.faint
			if selected {
				tabBtn.Background(p.surfaceSubtle)
				tabBtn.DrawOver(func(painter *ui.Painter, r ui.Rect) {
					painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, p.live, 0)
				})
				fg = p.fgStrong
				idxCol = p.fgStrong
			} else if tabBtn.Hovered() {
				tabBtn.Background(p.surfaceSubtle)
				fg = p.fgStrong
			}
			tabBtn.Children(func() {
				ui.Text(c, fmt.Sprintf("%02d", i+1)).SingleLine().FontSize(10.5).TextColor(idxCol)
				t := ui.Text(c, title).SingleLine().FontSize(11.5).TextColor(fg)
				if selected {
					t.Bold()
				}
			})
		}
	})
}

func (s *Screen) ruleFormView(c *ui.Context, showEnabledToggle bool) {
	p := pal(c)
	rf := &s.ruleForm
	m := &rf.mapping

	clearScope := func() {
		m.FilterValues = nil
		m.FilterLabels = nil
		rf.query = ""
		rf.list = ui.ListState{}
	}

	switch rf.tab {
	case 0: // destination
		srcKeys := make([]string, len(s.Config.Sources))
		srcLabels := make([]string, len(s.Config.Sources))
		for i, src := range s.Config.Sources {
			srcKeys[i] = src.ID
			srcLabels[i] = src.Name
		}
		devKeys := make([]string, len(s.Config.Devices))
		devLabels := make([]string, len(s.Config.Devices))
		for i, dev := range s.Config.Devices {
			devKeys[i] = dev.ID
			devLabels[i] = dev.Name
		}

		dialogBand(c, bandDefault, !showEnabledToggle, func() {
			fieldRow(c, func() {
				field(c, "Music source", "", func() {
					if styledSelectKV(c, &m.SourceID, srcKeys, srcLabels).Changed() {
						rf.catalog = sources.SourceCatalog{}
						rf.loadedSrcID = ""
						clearScope()
						if m.FilterType != config.FilterAll {
							s.ensureRuleCatalog()
						}
					}
				})
			}, func() {
				field(c, "Target device", "", func() {
					styledSelectKV(c, &m.DeviceID, devKeys, devLabels)
				})
			})

			var mount string
			for _, st := range s.Statuses {
				if st.Device.ID == m.DeviceID && st.MountPath != "" {
					mount = st.MountPath
					break
				}
			}
			if mount == "" {
				for _, d := range s.Config.Devices {
					if d.ID == m.DeviceID {
						mount = d.CustomPath
						if mount == "" {
							mount = d.LastMountPath
						}
						break
					}
				}
			}
			field(c, "Target folder on device", "Multiple sources can safely share the same folder.", func() {
				inputGroupIcon(c, func() {
					styledInput(c, &m.TargetSubDir, "Music (leave blank for root)", false).FillWidth()
				}, "Browse", iconFolder, false, func() {
					run(s, func() (string, error) {
						return s.service.PickDirectoryIn("Choose target folder on device", mount)
					}, func(chosen string) {
						if chosen != "" {
							m.TargetSubDir = relativeSubDir(chosen, mount)
						}
					})
				})
			})
		})

		if showEnabledToggle {
			dialogBand(c, bandSwitches, true, func() {
				switchRow(c, &m.Enabled, "Rule enabled", "", true, true)
			})
		}

	case 1: // content
		scopeTypes := []config.SyncFilterType{config.FilterAll, config.FilterArtists, config.FilterAlbums, config.FilterPlaylists}
		scopeIdx := 0
		for i, st := range scopeTypes {
			if m.FilterType == st {
				scopeIdx = i
				break
			}
		}
		ui.Row(c).FillWidth().Height(40).Padding(0, 0, 0, 16).Background(p.bg).
			Justify(ui.SpaceBetween).AlignItems(ui.Stretch).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "What to sync").SingleLine().FontSize(12).Bold().TextColor(p.fgStrong)
			})
			if segmented(c, []string{"All", "Artists", "Albums", "Playlists"}, &scopeIdx, true).Changed() {
				m.FilterType = scopeTypes[scopeIdx]
				clearScope()
				if m.FilterType != config.FilterAll {
					s.ensureRuleCatalog()
				}
			}
		})
		hRule(c, p.navRule)

		if m.FilterType == config.FilterAll {
			emptyPane(c, iconMappings, "", "Syncs everything available from this source.", "", nil)
			return
		}

		var items []sources.CatalogItem
		switch m.FilterType {
		case config.FilterArtists:
			items = rf.catalog.Artists
		case config.FilterAlbums:
			items = rf.catalog.Albums
		case config.FilterPlaylists:
			items = rf.catalog.Playlists
		}
		q := strings.ToLower(strings.TrimSpace(rf.query))
		var visible []sources.CatalogItem
		if q == "" {
			visible = items
		} else {
			for _, it := range items {
				if strings.Contains(strings.ToLower(it.Name+" "+it.Subtitle), q) {
					visible = append(visible, it)
				}
			}
		}

		// scope
		ui.Row(c).FillWidth().Height(38).Background(p.surfaceRaised).
			BorderWidth(0, 0, 1, 0).BorderColor(p.border).AlignItems(ui.Stretch).Children(func() {
			if ui.TextInput(c, &rf.query).Placeholder("Filter "+string(m.FilterType)+"...").
				Grow(1).Basis(0).FillHeight().Padding(0, 16).Background(ui.Transparent).Border(0, ui.Transparent).Changed() {
				rf.list.ScrollTo(0, ui.Start)
			}
			vRule(c, p.border)
			cntCol := p.faint
			if len(m.FilterValues) > 0 {
				cntCol = p.fgStrong
			}
			ui.Row(c).FillHeight().Padding(0, 12).Background(p.bg).AlignItems(ui.Center).Children(func() {
				t := ui.Text(c, fmt.Sprintf("%d selected", len(m.FilterValues))).SingleLine().FontSize(11).TextColor(cntCol)
				if len(m.FilterValues) > 0 {
					t.Bold()
				}
			})
			vRule(c, p.border)
			bAll := btn(c, "Select all", btnFlush, true, func() {
				for _, it := range visible {
					if !slices.Contains(m.FilterValues, it.ID) {
						m.FilterValues = append(m.FilterValues, it.ID)
						m.FilterLabels = append(m.FilterLabels, it.Name)
					}
				}
			}).FillHeight().Padding(0, 12)
			bAll.BorderWidth(0)
			vRule(c, p.border)
			bClr := btn(c, "Clear", btnGhost, true, func() {
				m.FilterValues = nil
				m.FilterLabels = nil
			}).FillHeight().Padding(0, 12)
			bClr.BorderWidth(0)
		})

		if rf.loadingCat {
			loadingPane(c, "Loading "+string(m.FilterType)+" from source...")
			return
		}
		if rf.loadCatErr != "" {
			testBanner(c, rf.loadCatErr, "err")
			return
		}
		if len(visible) == 0 {
			emptyPane(c, iconMappings, "", "No "+string(m.FilterType)+" found in this source.", "", nil)
			return
		}

		maxShow := min(len(visible), 200)
		ui.List(c, &rf.list, maxShow).FillWidth().Height(280).Background(p.surface).
			ItemKey(func(i int) any { return visible[i].ID }).
			Rows(func(r ui.ListRow) {
				it := visible[r.Index]
				idx := slices.Index(m.FilterValues, it.ID)
				checked := idx >= 0
				rowEl := ui.CheckboxBase(r.Context, &checked).FillWidth().Padding(9, 16).Gap(10).AlignItems(ui.Center)
				rowEl.BorderWidth(0, 0, 1, 0).BorderColor(p.border)
				if r.Hovered() {
					rowEl.Background(p.surfaceSubtle)
				} else if checked {
					rowEl.Background(p.surfaceRaised)
				} else {
					rowEl.Background(p.surface)
				}
				if checked {
					rowEl.DrawOver(func(painter *ui.Painter, rect ui.Rect) {
						painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: 2, H: rect.H}, p.live, 0)
					})
				}
				rowEl.Children(func() {
					cb := ui.Box(r.Context).Size(16, 16).Center().Shrink(0).Border(1, p.borderStrong)
					if checked {
						cb.Background(p.fgStrong).Border(1, p.fgStrong).Children(func() {
							ui.Icon(r.Context, iconCheck).Size(12, 12).TextColor(p.bg)
						})
					} else {
						cb.Background(p.inputBg)
					}
					ui.Row(r.Context).Grow(1).Basis(0).Gap(4).Clip().AlignItems(ui.Center).Children(func() {
						ui.Text(r.Context, it.Name).SingleLine().FontSize(12.5).TextColor(p.fgStrong)
						if it.Subtitle != "" {
							ui.Text(r.Context, "· "+it.Subtitle).SingleLine().FontSize(11.5).TextColor(p.muted)
						}
					})
					paneCount(r.Context, fmt.Sprint(it.Count))
				})
				if rowEl.Changed() {
					if checked && idx < 0 {
						m.FilterValues = append(m.FilterValues, it.ID)
						m.FilterLabels = append(m.FilterLabels, it.Name)
					} else if !checked && idx >= 0 {
						m.FilterValues = slices.Delete(m.FilterValues, idx, idx+1)
						m.FilterLabels = slices.Delete(m.FilterLabels, idx, idx+1)
					}
				}
			})

	case 2: // layout
		modeKeys := []string{string(config.SyncMirror), string(config.SyncAdditive)}
		modeLabels := []string{"Mirror (remove deleted tracks)", "Keep all (never delete)"}
		modeVal := string(m.SyncMode)

		structKeys := []string{
			string(config.StructurePreserve),
			string(config.StructureAlbumTrack),
			string(config.StructurePlaylistTrack),
			string(config.StructureArtistAlbum),
			string(config.StructureFlat),
		}
		structLabels := []string{
			"Preserve source layout",
			"Album / ###.  Artist - Title",
			"Playlist / ###.  Artist - Title",
			"Artist / Album / ###.  Artist - Title",
			"Flat (###.  Artist - Title)",
		}
		structVal := string(m.FolderStructure)

		dialogBand(c, bandDefault, false, func() {
			field(c, "Sync mode", "", func() {
				if styledSelectKV(c, &modeVal, modeKeys, modeLabels).Changed() {
					m.SyncMode = config.SyncMode(modeVal)
				}
			})
			field(c, "Folder layout", "", func() {
				if styledSelectKV(c, &structVal, structKeys, structLabels).Changed() {
					m.FolderStructure = config.FolderStructure(structVal)
				}
			})
		})
		dialogBand(c, bandKV, true, func() {
			ui.Text(c, "Example output path").SingleLine().FontSize(11.5).Bold().TextColor(p.muted)
			ui.Text(c, layoutSamplePath(m.TargetSubDir, m.FolderStructure, m.ConvertFormat)).
				FontSize(12).TextColor(p.fgStrong).Selectable()
		})

	case 3: // audio
		fmtKeys := []string{"", "mp3", "opus", "m4a", "flac", "ogg", "wav"}
		fmtLabels := []string{"Keep original format", "MP3", "Opus", "AAC (M4A)", "FLAC (Lossless)", "OGG Vorbis", "WAV (PCM)"}
		fmtVal := string(m.ConvertFormat)

		isLossy := fmtVal == "mp3" || fmtVal == "opus" || fmtVal == "m4a" || fmtVal == "ogg"

		dialogBand(c, bandDefault, false, func() {
			field(c, "Convert audio during sync", "", func() {
				if styledSelectKV(c, &fmtVal, fmtKeys, fmtLabels).Changed() {
					m.ConvertFormat = config.AudioConvertFormat(fmtVal)
					if m.ConvertFormat != "" && m.ConvertBitrate == 0 {
						m.ConvertBitrate = 320
					}
				}
			})
			if isLossy {
				brKeys := []string{"128", "192", "256", "320"}
				brLabels := []string{"128 kbps", "192 kbps", "256 kbps", "320 kbps"}
				brVal := fmt.Sprint(m.ConvertBitrate)
				if m.ConvertBitrate == 0 {
					brVal = "320"
				}
				field(c, "Target bitrate", "", func() {
					if styledSelectKV(c, &brVal, brKeys, brLabels).Changed() {
						var n int
						fmt.Sscanf(brVal, "%d", &n)
						m.ConvertBitrate = n
					}
				})
			}
		})

		if fmtVal != "" {
			dialogBand(c, bandSwitches, false, func() {
				switchRow(c, &m.ConvertSkipMatching, "Skip if already in target format", "Copy directly without re-encoding matching files.", true, true)
			})
		}

		dialogBand(c, bandKV, true, func() {
			ui.Text(c, "Encoder").SingleLine().FontSize(11.5).Bold().TextColor(p.muted)
			if rf.ffmpeg == nil {
				hint(c, "Checking FFmpeg availability...")
			} else if rf.ffmpeg.Available {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					pill(c, "FFmpeg ready", "ok")
					hint(c, rf.ffmpeg.Path)
				})
			} else {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					pill(c, "FFmpeg missing", "warn")
					hint(c, "Install FFmpeg in PATH to enable audio conversion.")
				})
			}
		})
	}
}
