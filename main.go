package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"audiosync/internal/app"
	"audiosync/internal/cli"
	"audiosync/internal/config"
	"audiosync/internal/desktop"
	"audiosync/internal/devices"
	"audiosync/internal/syncer"
	"audiosync/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	if cli.ShouldRunCLI(os.Args[1:]) {
		cli.AttachConsoleIfNeeded()
		os.Exit(cli.Run(os.Args[1:]))
	}
	forceMinimized := cli.HasStartMinimizedFlag(os.Args[1:])

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	store, err := config.OpenStore("")
	if err != nil {
		log.Fatalf("open config store: %v", err)
	}

	var (
		winMu    sync.RWMutex
		mainWin  *mygo.Window
		quitting bool
		engine   *syncer.Engine
		watcher  *devices.Watcher
	)

	getWin := func() *mygo.Window {
		winMu.RLock()
		defer winMu.RUnlock()
		return mainWin
	}

	showMainWin := func() {
		w := getWin()
		if w == nil {
			return
		}
		w.Show()
		w.Focus()
	}

	var prevJobStatus sync.Map
	screen := &desktop.Screen{}
	publish := func(fn func()) {
		if w := getWin(); w != nil {
			w.Update(fn)
		}
	}

	watcher = devices.NewWatcher(store, 1500*time.Millisecond, func(
		statuses []devices.DeviceStatus,
		detected []devices.DetectedVolume,
		attachedIDs, _ []string,
	) {
		publish(func() { screen.Statuses, screen.Detected = statuses, detected })

		settings := store.Settings()
		if !settings.AutoSyncOnAttach || len(attachedIDs) == 0 || engine == nil {
			return
		}
		for _, devID := range attachedIDs {
			dev, ok := store.GetDevice(devID)
			if !ok || !dev.AutoSync {
				continue
			}
			delay := time.Duration(settings.AutoSyncDebounceSec) * time.Second
			go func(id string, d time.Duration) {
				if d > 0 {
					time.Sleep(d)
				}
				_, _ = engine.SyncDevice(id)
			}(devID, delay)
		}
	})

	engine = syncer.NewEngine(
		store,
		watcher,
		func(jobs []syncer.SyncJob) {
			publish(func() { screen.Jobs = jobs })

			if store.Settings().Notifications {
				for _, j := range jobs {
					prev, loaded := prevJobStatus.Load(j.ID)
					if loaded && prev == j.Status {
						continue
					}
					prevJobStatus.Store(j.ID, j.Status)
					if j.Status == syncer.JobCompleted && (j.FilesCopied > 0 || j.FilesDeleted > 0) {
						mygo.NewNotification(mygo.NotificationOptions{
							ID:    "sync-" + j.ID,
							Title: "AudioSync - " + j.DeviceName,
							Body:  fmt.Sprintf("%d copied, %d skipped, %d deleted", j.FilesCopied, j.FilesSkipped, j.FilesDeleted),
						}).Show()
					} else if j.Status == syncer.JobFailed {
						mygo.NewNotification(mygo.NotificationOptions{
							ID:    "sync-" + j.ID,
							Title: "AudioSync failed - " + j.DeviceName,
							Body:  j.Error,
						}).Show()
					}
				}
			}
		},
		func(entry syncer.LogEntry) {
			publish(func() { screen.AddLog(entry) })
		},
	)

	appCtx, appCancel := context.WithCancel(context.Background())
	upd := updater.NewManager(func(st updater.UpdateState) {
		publish(func() { screen.Update = st })
	})

	svc := app.NewSyncService(store, watcher, engine, upd, getWin)
	screen.Init(svc, publish, store.Snapshot(), upd.State())

	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if cli.HasStartMinimizedFlag(args) {
			return
		}
		showMainWin()
	})

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		winMu.Lock()
		quitting = true
		winMu.Unlock()
		appCancel()
		watcher.Stop()
		engine.CancelAll()
	})

	mygo.App.WhenReady(func() {
		settings := store.Settings()
		if !mygo.IsDev() {
			_ = mygo.App.SetOpenAtLogin(settings.OpenAtLogin)
		}
		go app.EnsureInstallDirOnUserPath()
		mygo.Updater.SetPrereleases(settings.IncludePrereleases)

		appTitle := "AudioSync"
		if mygo.IsDev() {
			appTitle = "AudioSync (Dev)"
		}
		startHidden := forceMinimized || settings.StartMinimized || mygo.App.WasOpenedAtLogin()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           appTitle,
			Width:           1120,
			Height:          760,
			MinWidth:        800,
			MinHeight:       600,
			TitleBarStyle:   mygo.TitleBarHidden,
			Hidden:          startHidden,
			BackgroundColor: "light-dark(#f3f3ef, #0e0e0e)",
			StateKey:        "main",
			Content:         ui.View(screen.View),
		})

		winMu.Lock()
		mainWin = win
		winMu.Unlock()

		screen.CheckSourcesOnStartup()

		win.OnClose(func(e *mygo.CloseEvent) {
			winMu.RLock()
			isQuitting := quitting
			winMu.RUnlock()
			if !isQuitting && store.Settings().MinimizeToTray {
				e.PreventDefault()
				win.Hide()
			}
		})

		trayMenu := mygo.NewMenu([]*mygo.MenuItem{
			{
				Label: "Open " + appTitle,
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					showMainWin()
				},
			},
			{
				Label: "Sync All Connected",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					engine.SyncAllConnected()
				},
			},
			mygo.Separator(),
			{
				Label: "Quit",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					winMu.Lock()
					quitting = true
					winMu.Unlock()
					mygo.App.Quit()
				},
			},
		})

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "audiosync-tray",
			Icon:           app.TrayIconPNG(),
			IconIsTemplate: false,
			ToolTip:        appTitle,
			Menu:           trayMenu,
		})
		if err != nil {
			log.Printf("tray init error: %v", err)
		} else {
			tray.OnClick(func() {
				if win.IsVisible() {
					win.Focus()
				} else {
					showMainWin()
				}
			})
		}

		go func() {
			watcher.Start()
			statuses, detected := watcher.Statuses(), watcher.Detected()
			publish(func() { screen.Statuses, screen.Detected = statuses, detected })
		}()

		if settings.AutoCheckUpdates {
			go func() {
				timer := time.NewTimer(5 * time.Second)
				defer timer.Stop()
				select {
				case <-appCtx.Done():
					return
				case <-timer.C:
				}

				checkCtx, cancel := context.WithTimeout(appCtx, 30*time.Second)
				defer cancel()
				st, err := upd.Check(checkCtx, store.Settings().IncludePrereleases)
				if err == nil && st.UpdateAvailable && store.Settings().Notifications {
					mygo.NewNotification(mygo.NotificationOptions{
						ID:    "update-" + st.LatestVersion,
						Title: "AudioSync v" + st.LatestVersion + " available",
						Body:  "Open Settings to review release notes and update.",
					}).Show()
				}
			}()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
