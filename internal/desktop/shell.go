package desktop

import (
	"fmt"
	"time"

	"audiosync/internal/syncer"
	"audiosync/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var easePanel = ui.CubicBezier(0.22, 1, 0.36, 1)

func enterTransition(c *ui.Context, d time.Duration) ui.ElementTransition {
	y := float32(6)
	if c.Preferences().ReduceMotion {
		d = 100 * time.Millisecond
		y = 0
	}
	return ui.ElementTransition{Duration: d, Ease: easePanel, Enter: &ui.Motion{Y: y}}
}

func (s *Screen) globalNotice(c *ui.Context) {
	p := pal(c)
	row(c).Padding(8, 16).Gap(10).Background(p.surface).BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
		ui.Text(c, s.message).FontSize(12).TextColor(p.fgStrong).Grow(1).Basis(0).MaxLines(4).Selectable()
		btn(c, "Dismiss", btnDefault, true, func() { s.message = "" })
	})
}

func (s *Screen) titlebar(c *ui.Context) {
	p := pal(c)
	bar := c.TitleBar()
	h := max(bar.Height, 32)
	ui.Row(c).FillWidth().Height(h+1).Background(p.bg).
		Padding(0, bar.Right, 0, bar.Left).
		BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).
		AlignItems(ui.Stretch).Children(func() {
		isSettings := s.page == pageSettings
		hasUpdate := s.Update.UpdateAvailable || s.Update.Status == updater.StatusReady
		tip := "Settings"
		if hasUpdate {
			tip = "Settings — Update available"
		}

		brand := ui.ButtonBase(c).Label("AudioSync — Settings").Tooltip(tip).
			FillHeight().Padding(0, 16).Gap(8).AlignItems(ui.Center).
			Disabled(s.busy).
			OnClick(func() {
				if isSettings {
					s.navigate(pageOverview)
				} else {
					s.navigate(pageSettings)
				}
			})
		if isSettings || brand.Hovered() {
			brand.Background(p.surfaceSubtle)
		}
		brand.Children(func() {
			dotBorder := ui.RGBA(0, 0, 0, 0.2)
			if p.dark {
				dotBorder = ui.Transparent
			}
			ui.Box(c).Size(12, 12).Radius(6).Background(ui.Hex("#ffffff")).Border(1, dotBorder).Shrink(0)
			ui.Text(c, "AUDIOSYNC").SingleLine().FontSize(11).Bold().LetterSpacing(1.1).TextColor(p.fgStrong)
			if mygo.IsDev() {
				ui.Row(c).Padding(2, 6).Margin(0, 0, 0, 2).Background(p.warnSoft).Border(1, p.warn).Children(func() {
					ui.Text(c, "DEV").SingleLine().FontSize(9.5).Bold().LetterSpacing(0.6).TextColor(p.warn)
				})
			}
			if hasUpdate {
				ui.Row(c).Padding(2, 6).Margin(0, 0, 0, 2).Background(p.liveSoft).Border(1, p.live).Children(func() {
					ui.Text(c, "UPDATE").SingleLine().FontSize(9.5).Bold().LetterSpacing(0.6).TextColor(p.live)
				})
			}
		})
		vRule(c, p.border)
		ui.Box(c).Grow(1).FillHeight().DragWindow()
		if s.busy {
			hint(c, "Working…").AlignSelf(ui.Center).Margin(0, 16, 0, 0)
		}
	})
}

func (s *Screen) transfersBanner(c *ui.Context, jobs []syncer.SyncJob) {
	if len(jobs) == 0 {
		return
	}
	p := pal(c)
	ui.Column(c).FillWidth().Background(p.bg).BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).Children(func() {
		ui.Row(c).FillWidth().Height(36).Padding(0, 0, 0, 16).Background(p.bg).
			BorderWidth(0, 0, 1, 0).BorderColor(p.border).AlignItems(ui.Stretch).Children(func() {
			ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "In progress").SingleLine().FontSize(11.5).Bold().TextColor(p.muted)
			})
			ui.Row(c).FillHeight().Padding(0, 14).Background(p.liveSoft).BorderWidth(0, 0, 0, 1).BorderColor(p.border).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%d active", len(jobs))).SingleLine().FontSize(11).Bold().TextColor(p.live)
			})
		})

		w, _ := c.Size()
		cols := max(1, int(w/300))
		if cols > len(jobs) {
			cols = len(jobs)
		}
		ui.Grid(c).FillWidth().Columns(cols).Gap(1).Background(p.border).Children(func() {
			for _, j := range jobs {
				job := j
				cell := ui.ButtonBase(c.Key("job-cell:"+job.ID)).
					Label("Transfer details — "+job.DeviceName).
					Column().FillWidth().Gap(8).Padding(12, 16).AlignItems(ui.Stretch).
					OnClick(func() { s.openJobDetailDialog(job.ID) })
				if cell.Hovered() {
					cell.Background(p.surfaceSubtle)
				} else {
					surfaceSheen(cell, p)
				}
				cell.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
						ui.Row(c).Grow(1).Basis(0).Gap(10).AlignItems(ui.Center).Children(func() {
							statusDot(c, "live")
							ui.Column(c).Grow(1).Basis(0).Gap(2).Clip().Children(func() {
								label(c, job.DeviceName).Bold()
								hint(c, jobSubtitle(job))
							})
						})
						btn(c, "Cancel", btnDanger, true, func() {
							if s.service != nil {
								s.service.CancelJob(job.ID)
							}
						})
					})
					progressBar(c, jobProgress(job), "live")
				})
			}
		})
	})
}

func (s *Screen) footer(c *ui.Context, jobs []syncer.SyncJob) {
	p := pal(c)
	online, rules := 0, 0
	for _, d := range s.Statuses {
		if d.Connected {
			online++
		}
	}
	for _, m := range s.Config.Mappings {
		if m.Enabled {
			rules++
		}
	}

	dotState := ""
	if online > 0 {
		dotState = "online"
	}
	devWord := "devices"
	if online == 1 {
		devWord = "device"
	}
	ruleWord := "rules"
	if rules == 1 {
		ruleWord = "rule"
	}
	text := fmt.Sprintf("%d %s online · %d active %s", online, devWord, rules, ruleWord)

	if len(jobs) > 0 {
		dotState = "live"
		who := jobs[0].DeviceName
		if len(jobs) > 1 {
			who = fmt.Sprintf("%d devices", len(jobs))
		}
		var done, total int
		var speed int64
		for _, j := range jobs {
			done += j.FilesDone
			total += j.FilesTotal
			speed += j.SpeedBPS
		}
		text = fmt.Sprintf("Syncing %s · %d/%d files · %s", who, done, total, fmtSpeed(speed))
	}

	ui.Row(c).FillWidth().Height(36).Background(p.bg).
		BorderWidth(1, 0, 0, 0).BorderColor(p.navRule).
		AlignItems(ui.Stretch).Children(func() {
		infoBtn := ui.ButtonBase(c).Label("Activity & logs").Tooltip("Activity & logs").
			Grow(1).Basis(0).FillHeight().Padding(0, 16).Gap(10).AlignItems(ui.Center).Justify(ui.Start).
			Disabled(s.busy).OnClick(s.openActivityDialog)
		infoCol := p.faint
		if infoBtn.Hovered() {
			infoCol = p.fgStrong
		}
		infoBtn.Children(func() {
			statusDot(c, dotState)
			ui.Text(c, text).SingleLine().FontSize(11).TextColor(infoCol)
		})

		if len(jobs) > 0 {
			stopBtn := ui.ButtonBase(c).Label("Stop").FillHeight().Padding(0, 20).Gap(6).
				Background(p.dangerSoft).BorderWidth(0, 0, 0, 1).BorderColor(p.danger).
				AlignItems(ui.Center).OnClick(func() {
				if s.service != nil {
					s.service.CancelAll()
				}
			})
			stopBtn.Children(func() {
				ui.Icon(c, iconStop).Size(13, 13).TextColor(p.danger)
				ui.Text(c, "Stop").SingleLine().FontSize(11.5).Bold().TextColor(p.danger)
			})
		} else {
			disabled := s.busy || online == 0 || len(s.Config.Mappings) == 0
			syncBtn := ui.ButtonBase(c).Label("Sync now").FillHeight().Padding(0, 20).Gap(6).
				Background(p.primaryBg).BorderWidth(0, 0, 0, 1).BorderColor(p.navRule).
				AlignItems(ui.Center).Disabled(disabled).
				OnClick(func() {
					run(s, func() ([]string, error) { return s.service.SyncAll(), nil }, func(ids []string) {
						if len(ids) == 0 {
							s.message = "No eligible devices to sync."
						}
					})
				})
			if disabled {
				syncBtn.Opacity(0.38)
			} else if syncBtn.Hovered() {
				syncBtn.Opacity(0.88)
			}
			syncBtn.Children(func() {
				ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.primaryFg)
				ui.Text(c, "Sync now").SingleLine().FontSize(11.5).Bold().TextColor(p.primaryFg)
			})
		}
	})
}
