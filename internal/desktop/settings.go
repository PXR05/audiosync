package desktop

import (
	"fmt"
	"strings"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/updater"

	"github.com/egoist/mygo/ui"
)

const (
	defaultRepoURL     = "https://github.com/PXR05/audiosync"
	defaultReleasesURL = "https://github.com/PXR05/audiosync/releases"
)

func (s *Screen) persistSettings() {
	next := s.settingsDraft
	exts := strings.FieldsFunc(s.extensions, func(r rune) bool {
		return r == ',' || r == ';'
	})
	var cleaned []string
	for _, e := range exts {
		if t := strings.TrimSpace(e); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) == 0 {
		return
	}
	next.AudioExtensions = cleaned
	s.Config.Settings = next
	if s.service == nil {
		return
	}
	runBG(s, func() (config.AppSettings, error) {
		return s.service.UpdateSettings(next)
	}, func(saved config.AppSettings, err error) {
		if err != nil {
			s.message = err.Error()
			return
		}
		s.Config.Settings = saved
	})
}

func (s *Screen) settingsView(c *ui.Context) {
	p := pal(c)
	pageHead(c, "Settings", func() { s.navigate(pageOverview) }, func() {
		vRule(c, p.border)
		b1 := btn(c, "Setup guide", btnFlush, true, s.openOnboarding).FillHeight().Padding(0, 16)
		b1.BorderWidth(0)
		vRule(c, p.border)
		b2 := btnIcons(c, "Config folder", btnFlush, true, iconFolder, nil, func() {
			runBG(s, func() (bool, error) { return true, s.service.OpenConfigDir() }, func(bool, error) {})
		}).FillHeight().Padding(0, 16)
		b2.BorderWidth(0)
	})

	ui.Scroll(c.Key("subview:settings")).FillWidth().Grow(1).Basis(0).Background(p.bg).Children(func() {
		w, _ := c.Size()
		cols := 2
		if w*fontScale(s.Config.Settings.FontSize) <= 820 {
			cols = 1
		}
		ui.Grid(c).FillWidth().Columns(cols).Background(p.bg).Children(func() {
			s.settingsGeneralCell(c, cols == 1)
			s.settingsSyncCell(c)
			s.settingsAppearanceCell(c, cols)
			s.settingsUpdatesCell(c, cols)
		})
	})
}

func settingsCell(c *ui.Context, title string, span int, rightBorder bool, fn func()) {
	p := pal(c)
	col := ui.Column(c.Key("scell:"+title)).FillWidth().Padding(24, 28).Gap(14).Background(p.surface).
		BorderWidth(0, boolToFloat(rightBorder), 1, 0).BorderColor(p.border)
	if span > 1 {
		col.ColumnSpan(span)
	}
	col.Children(func() {
		ui.Text(c, title).SingleLine().FontSize(11.5).Bold().TextColor(p.muted)
		fn()
	})
}

func boolToFloat(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

func (s *Screen) settingsGeneralCell(c *ui.Context, singleCol bool) {
	st := &s.settingsDraft
	settingsCell(c, "General", 1, !singleCol, func() {
		ui.Column(c).FillWidth().Children(func() {
			if switchRow(c, &st.OpenAtLogin, "Launch at login", "", true, false).Changed() {
				s.persistSettings()
			}
			if switchRow(c, &st.StartMinimized, "Start minimized to tray", "", false, false).Changed() {
				s.persistSettings()
			}
			if switchRow(c, &st.MinimizeToTray, "Minimize to tray on close", "", false, true).Changed() {
				s.persistSettings()
			}
		})
	})
}

func (s *Screen) settingsSyncCell(c *ui.Context) {
	p := pal(c)
	st := &s.settingsDraft
	settingsCell(c, "Sync", 1, false, func() {
		ui.Column(c).FillWidth().Children(func() {
			if switchRow(c, &st.AutoSyncOnAttach, "Auto-sync on device attach", "", true, false).Changed() {
				s.persistSettings()
			}
			if switchRow(c, &st.Notifications, "Desktop notifications", "", false, false).Changed() {
				s.persistSettings()
			}
			ui.Row(c).FillWidth().Padding(12, 0).Justify(ui.SpaceBetween).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
				ui.Text(c, "Attach delay").FontSize(13).TextColor(p.fgStrong)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					styledNumber(c, &st.AutoSyncDebounceSec, 0, 30, 76, s.persistSettings)
					hint(c, "s")
				})
			})
			ui.Row(c).FillWidth().Padding(12, 0, 0, 0).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Concurrent transfers").FontSize(13).TextColor(p.fgStrong)
				styledNumber(c, &st.Concurrency, 1, 16, 76, s.persistSettings)
			})
		})
	})
}

func (s *Screen) settingsAppearanceCell(c *ui.Context, cols int) {
	p := pal(c)
	st := &s.settingsDraft
	settingsCell(c, "Appearance & formats", cols, false, func() {
		ui.Column(c).FillWidth().Children(func() {
			sysLabel := "System (Light)"
			if p.dark && st.Theme == "system" {
				sysLabel = "System (Dark)"
			}
			themeIdx := 0
			switch st.Theme {
			case "light":
				themeIdx = 1
			case "dark":
				themeIdx = 2
			}
			ui.Row(c).FillWidth().Padding(0, 0, 12, 0).Justify(ui.SpaceBetween).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
				ui.Text(c, "Theme").FontSize(13).TextColor(p.fgStrong)
				if segmented(c, []string{sysLabel, "Light", "Dark"}, &themeIdx, false).Changed() {
					st.Theme = []string{"system", "light", "dark"}[themeIdx]
					s.persistSettings()
				}
			})

			fontIdx := 1
			switch st.FontSize {
			case "small":
				fontIdx = 0
			case "large":
				fontIdx = 2
			case "xlarge":
				fontIdx = 3
			}
			ui.Row(c).FillWidth().Padding(12, 0).Justify(ui.SpaceBetween).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
				ui.Text(c, "Text size").FontSize(13).TextColor(p.fgStrong)
				if segmented(c, []string{"Small", "Default", "Large", "XL"}, &fontIdx, false).Changed() {
					st.FontSize = []string{"small", "medium", "large", "xlarge"}[fontIdx]
					s.persistSettings()
				}
			})

			ui.Column(c).FillWidth().Padding(13, 0, 0, 0).Gap(8).Children(func() {
				ui.Text(c, "Audio extensions").FontSize(13).TextColor(p.fgStrong)
				if styledInput(c, &s.extensions, ".flac, .mp3, .m4a", false).FillWidth().Changed() {
					s.persistSettings()
				}
			})
		})
	})
}

func updateBadge(u updater.UpdateState) (string, string) {
	switch u.Status {
	case updater.StatusChecking:
		return "Checking...", "accent"
	case updater.StatusAvailable:
		return fmt.Sprintf("v%s available", u.LatestVersion), "live"
	case updater.StatusDownloading:
		return fmt.Sprintf("Downloading %d%%", u.ProgressPct), "live"
	case updater.StatusReady:
		return "Ready to restart", "ok"
	case updater.StatusUpToDate:
		return "Up to date", "ok"
	case updater.StatusError:
		return "Check failed", "danger"
	default:
		return "Not checked", ""
	}
}

func updateDesc(u updater.UpdateState) string {
	checked := ""
	if u.CheckedAt > 0 {
		checked = "Last checked " + fmtRelative(u.CheckedAt)
	}
	switch u.Status {
	case updater.StatusChecking:
		return "Checking GitHub Releases..."
	case updater.StatusAvailable:
		if u.CanAutoInstall {
			return fmt.Sprintf("v%s ready to install", u.LatestVersion)
		}
		return fmt.Sprintf("v%s available on GitHub", u.LatestVersion)
	case updater.StatusDownloading:
		return fmt.Sprintf("Downloading v%s...", u.LatestVersion)
	case updater.StatusReady:
		return "Restart to finish updating."
	case updater.StatusUpToDate:
		return checked
	case updater.StatusError:
		if checked != "" {
			return checked
		}
		return "Could not check for updates."
	default:
		return ""
	}
}

func (s *Screen) settingsUpdatesCell(c *ui.Context, cols int) {
	p := pal(c)
	st := &s.settingsDraft
	u := s.Update
	curVer := u.CurrentVersion
	if curVer == "" {
		curVer = "0.2.4"
	}
	repoURL := u.RepoURL
	if repoURL == "" {
		repoURL = defaultRepoURL
	}
	relURL := u.ReleasesURL
	if relURL == "" {
		relURL = defaultReleasesURL
	}

	settingsCell(c, "Updates", cols, false, func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(16).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "AudioSync").FontSize(13).TextColor(p.fgStrong)
					pill(c, "v"+curVer, "accent")
					lbl, variant := updateBadge(u)
					pill(c, lbl, variant)
				})
				if desc := updateDesc(u); desc != "" {
					ui.Text(c, desc).FontSize(12).TextColor(p.muted)
				}
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				switch u.Status {
				case updater.StatusChecking:
					btnIcons(c, "Checking...", btnDefault, true, iconRefresh, nil, nil).Disabled(true)
				case updater.StatusDownloading:
					btnIcons(c, "Downloading...", btnDefault, true, iconDownload, nil, nil).Disabled(true)
				case updater.StatusReady:
					btnIcons(c, "Restart to update", btnPrimary, true, iconRefresh, nil, func() { s.service.RelaunchApp() })
				case updater.StatusAvailable:
					btnIcons(c, "Check again", btnDefault, true, iconRefresh, nil, func() {
						runBG(s, s.service.CheckForUpdates, func(v updater.UpdateState, _ error) { s.Update = v })
					})
					if u.CanAutoInstall {
						btnIcons(c, "Install v"+u.LatestVersion, btnPrimary, true, iconDownload, nil, func() {
							runBG(s, s.service.InstallUpdate, func(v updater.UpdateState, _ error) { s.Update = v })
						})
					} else {
						btnIcons(c, "Download v"+u.LatestVersion, btnPrimary, true, iconDownload, nil, func() {
							href := u.DownloadURL
							if href == "" {
								href = u.ReleaseURL
							}
							if href == "" {
								href = relURL
							}
							_ = s.service.OpenExternalURL(href)
						})
					}
				default:
					btnIcons(c, "Check for updates", btnDefault, true, iconRefresh, nil, func() {
						runBG(s, s.service.CheckForUpdates, func(v updater.UpdateState, _ error) { s.Update = v })
					})
				}
			})
		})

		if u.Status == updater.StatusDownloading {
			pct := min(100, max(0, u.ProgressPct))
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				progressBar(c, float32(pct)/100, "live")
				lbl := fmt.Sprintf("%d%%", pct)
				if u.TotalBytes > 0 {
					lbl = fmt.Sprintf("%s / %s (%d%%)", fmtBytes(uint64(u.DownloadedBytes)), fmtBytes(uint64(u.TotalBytes)), pct)
				}
				hint(c, lbl)
			})
		} else if (u.Status == updater.StatusAvailable || u.Status == updater.StatusReady) && (u.ReleaseNotes != "" || u.AssetName != "") {
			ui.Column(c).FillWidth().Padding(14, 16).Gap(10).Background(p.bg).Border(1, p.border).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					label(c, "Release v"+u.LatestVersion).Bold()
					href := u.ReleaseURL
					if href == "" {
						href = relURL
					}
					btnIcons(c, "View release notes", btnDefault, true, nil, iconExternalLink, func() {
						_ = s.service.OpenExternalURL(href)
					})
				})
				if u.ReleaseNotes != "" {
					ui.Scroll(c.Key("relnotes")).FillWidth().MaxHeight(180).Children(func() {
						ui.Text(c, u.ReleaseNotes).FontSize(11.5).TextColor(p.muted).Selectable()
					})
				}
			})
		} else if u.Status == updater.StatusError && u.Error != "" {
			ui.Row(c).FillWidth().Padding(10, 12).Background(p.dangerSoft).Border(1, p.border).Children(func() {
				ui.Text(c, u.Error).FontSize(12).TextColor(p.danger).Selectable()
			})
		}

		ui.Column(c).FillWidth().Children(func() {
			if switchRow(c, &st.AutoCheckUpdates, "Auto-check for updates", "", true, false).Changed() {
				s.persistSettings()
			}
			if switchRow(c, &st.IncludePrereleases, "Include pre-releases", "", false, true).Changed() {
				s.persistSettings()
			}
		})

		ui.Row(c).FillWidth().Padding(13, 0, 0, 0).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(p.border).Children(func() {
			btnIcons(c, "GitHub", btnDefault, true, iconGithub, iconExternalLink, func() { _ = s.service.OpenExternalURL(repoURL) })
			btnIcons(c, "Releases", btnDefault, true, iconTag, iconExternalLink, func() { _ = s.service.OpenExternalURL(relURL) })
		})
	})
}
