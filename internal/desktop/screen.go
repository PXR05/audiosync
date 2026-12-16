package desktop

import (
	"slices"
	"strings"
	"time"

	"audiosync/internal/app"
	"audiosync/internal/config"
	"audiosync/internal/devices"
	"audiosync/internal/sources"
	"audiosync/internal/syncer"
	"audiosync/internal/updater"
	"github.com/egoist/mygo/ui"
)

const (
	pageOverview = ""
	pageSources  = "Sources"
	pageDevices  = "Devices"
	pageRules    = "Sync rules"
	pageSettings = "Settings"

	modalSource    = "Source"
	modalRule      = "Sync rule"
	modalAddDevice = "Add device"
	modalDevice    = "Device"
	modalSetup     = "Setup"
	modalActivity  = "Activity"
	modalJobDetail = "Transfer"
)

type bannerMsg struct {
	text    string
	variant string // "", "ok", "err"
}

type sourceTestResult struct {
	testing bool
	ok      bool
	message string
}

type sourceFormState struct {
	source     config.Source
	nameDirty  bool
	playlists  []sources.PlaylistOption
	testBanner bannerMsg
}

type devicePickerState struct {
	folderPath     string
	folderName     string
	lastAutoName   string
	errMsg         string
	rescanning     bool
	addingFolder   bool
	registeringMnt string
}

type ruleFormState struct {
	mapping      config.SyncMapping
	tab          int
	query        string
	list         ui.ListState
	catalog      sources.SourceCatalog
	loadedSrcID  string
	loadingCat   bool
	loadCatErr   string
	preview      bannerMsg
	ffmpeg       *syncer.FFmpegStatus
	ffmpegLoaded bool
}

type wizardState struct {
	step            int // 0..3
	createdSourceID string
	createdDeviceID string
	autoSyncAttach  bool
	minimizeToTray  bool
}

type Screen struct {
	app.AppState
	service *app.SyncService
	publish func(func())

	page    string
	modal   string
	busy    bool
	confirm bool
	message string

	sourceForm   sourceFormState
	devicePicker devicePickerState
	deviceEdit   devices.DeviceStatus
	ruleForm     ruleFormState
	wizard       wizardState
	jobID        string

	settingsDraft config.AppSettings
	extensions    string

	testResults map[string]sourceTestResult
}

func (s *Screen) Init(service *app.SyncService, publish func(func()), cfg config.AppConfig, update updater.UpdateState) {
	s.service, s.publish, s.Config, s.Update = service, publish, cfg, update
	if !cfg.Settings.OnboardingCompleted && len(cfg.Sources) == 0 && len(cfg.Devices) == 0 {
		s.openOnboarding()
	}
}

func (s *Screen) CheckSourcesOnStartup() {
	s.checkAudioStreamSources()
}

func (s *Screen) AddLog(entry syncer.LogEntry) {
	s.Logs = append(s.Logs, entry)
	if len(s.Logs) > 200 {
		s.Logs = s.Logs[len(s.Logs)-200:]
	}
}

func run[T any](s *Screen, work func() (T, error), done func(T)) {
	if s.busy || s.service == nil {
		return
	}
	s.busy = true
	s.message = ""
	go func() {
		value, err := work()
		s.publish(func() {
			s.busy = false
			if err != nil {
				s.message = err.Error()
				return
			}
			done(value)
		})
	}()
}

func runBG[T any](s *Screen, work func() (T, error), done func(T, error)) {
	if s.service == nil {
		return
	}
	go func() {
		value, err := work()
		s.publish(func() {
			done(value, err)
		})
	}()
}

func (s *Screen) Refresh() {
	run(s, func() (app.AppState, error) { return s.service.GetState(), nil }, func(snapshot app.AppState) {
		s.Config, s.Statuses, s.Detected = snapshot.Config, snapshot.Statuses, snapshot.Detected
	})
}

func (s *Screen) saveAndClose(work func() error) {
	run(s, func() (app.AppState, error) {
		if err := work(); err != nil {
			return app.AppState{}, err
		}
		return s.service.GetState(), nil
	}, func(snapshot app.AppState) {
		s.Config, s.Statuses, s.Detected = snapshot.Config, snapshot.Statuses, snapshot.Detected
		s.closeModal()
	})
}

func (s *Screen) navigate(page string) {
	s.message = ""
	s.confirm = false
	s.page = page
	if page == pageSettings {
		s.settingsDraft = s.Config.Settings
		s.extensions = strings.Join(s.settingsDraft.AudioExtensions, ", ")
	}
}

func (s *Screen) closeModal() {
	s.modal = ""
	s.message = ""
	s.confirm = false
}

func (s *Screen) openSourceDialog(src *config.Source) {
	s.message = ""
	s.confirm = false
	var v config.Source
	if src != nil {
		v = *src
	} else {
		v = config.Source{
			Type:    config.SourceAudioStream,
			Name:    sourceTypeLabel(config.SourceAudioStream),
			Enabled: true,
		}
	}
	v.Local = copyOr(v.Local, config.LocalConfig{Recursive: true, AudioOnly: true})
	v.SMB = copyOr(v.SMB, config.SMBConfig{Port: 445, AudioOnly: true})
	v.Jellyfin = copyOr(v.Jellyfin, config.JellyfinConfig{})
	v.Subsonic = copyOr(v.Subsonic, config.SubsonicConfig{UseStreamFallback: true})
	v.AudioStream = copyOr(v.AudioStream, config.AudioStreamConfig{BaseURL: "http://localhost:3000"})

	s.sourceForm = sourceFormState{
		source:    v,
		nameDirty: src != nil && src.Name != "",
	}
	s.modal = modalSource
}

func (s *Screen) openAddDeviceDialog() {
	s.message = ""
	s.confirm = false
	s.devicePicker = devicePickerState{}
	s.modal = modalAddDevice
}

func (s *Screen) openDeviceDialog(st devices.DeviceStatus) {
	s.message = ""
	s.confirm = false
	s.deviceEdit = st
	s.modal = modalDevice
}

func (s *Screen) openRuleDialog(m *config.SyncMapping) {
	s.message = ""
	s.confirm = false
	var v config.SyncMapping
	if m != nil {
		v = *m
	} else {
		srcID, devID := "", ""
		if len(s.Config.Sources) > 0 {
			srcID = s.Config.Sources[0].ID
		}
		if len(s.Config.Devices) > 0 {
			devID = s.Config.Devices[0].ID
		}
		v = config.SyncMapping{
			SourceID:            srcID,
			DeviceID:            devID,
			Enabled:             true,
			TargetSubDir:        "Music",
			SyncMode:            config.SyncMirror,
			FolderStructure:     config.StructurePreserve,
			FilterType:          config.FilterAll,
			ConvertSkipMatching: true,
		}
	}
	s.initRuleForm(v)
	s.modal = modalRule
}

func (s *Screen) initRuleForm(v config.SyncMapping) {
	v.FilterValues = slices.Clone(v.FilterValues)
	v.FilterLabels = slices.Clone(v.FilterLabels)
	for len(v.FilterLabels) < len(v.FilterValues) {
		v.FilterLabels = append(v.FilterLabels, v.FilterValues[len(v.FilterLabels)])
	}
	if v.FilterType == "" {
		v.FilterType = config.FilterAll
	}
	if v.SyncMode == "" {
		v.SyncMode = config.SyncMirror
	}
	if v.FolderStructure == "" {
		v.FolderStructure = config.StructurePreserve
	}
	s.ruleForm = ruleFormState{mapping: v}
	if v.FilterType != config.FilterAll && v.SourceID != "" {
		s.ensureRuleCatalog()
	}
	s.checkFFmpegForRule()
}

func (s *Screen) openOnboarding() {
	s.message = ""
	s.confirm = false
	srcID, devID := "", ""
	if len(s.Config.Sources) > 0 {
		srcID = s.Config.Sources[0].ID
	}
	if len(s.Config.Devices) > 0 {
		devID = s.Config.Devices[0].ID
	}
	s.wizard = wizardState{
		step:            0,
		createdSourceID: srcID,
		createdDeviceID: devID,
		autoSyncAttach:  s.Config.Settings.AutoSyncOnAttach,
		minimizeToTray:  s.Config.Settings.MinimizeToTray,
	}
	s.modal = modalSetup
}

func (s *Screen) openActivityDialog() {
	s.message = ""
	s.confirm = false
	s.modal = modalActivity
}

func (s *Screen) openJobDetailDialog(jobID string) {
	s.message = ""
	s.confirm = false
	s.jobID = jobID
	s.modal = modalJobDetail
}

func (s *Screen) activeJobs() []syncer.SyncJob {
	var jobs []syncer.SyncJob
	for _, j := range s.Jobs {
		if isActiveJob(j) {
			jobs = append(jobs, j)
		}
	}
	return jobs
}

func (s *Screen) View(c *ui.Context) {
	st := s.Config.Settings
	dark := st.Theme == "dark" || (st.Theme != "light" && c.Theme().Dark)
	c.SetTheme(makeTheme(dark))
	c.SetZoom(fontScale(st.FontSize))

	p := pal(c)
	root := ui.Column(c).Fill().Background(p.bg)
	var blur float32
	if s.modal != "" && !c.Preferences().ReduceTransparency {
		blur = 4
	}
	root.Blur(root.Animate("dialog-blur", blur, 180*time.Millisecond)).Children(func() {
		s.titlebar(c)
		if s.modal == "" && s.message != "" {
			s.globalNotice(c)
		}
		page := ui.Column(c.Key("page:"+s.page)).FillWidth().Grow(1).Basis(0).Disabled(s.busy && s.modal == "")
		page.Transition(enterTransition(c, 200*time.Millisecond)).Children(func() {
			switch s.page {
			case pageSources:
				s.sourcesView(c)
			case pageDevices:
				s.devicesView(c)
			case pageRules:
				s.rulesView(c)
			case pageSettings:
				s.settingsView(c)
			default:
				s.overviewView(c)
			}
		})
		s.footer(c, s.activeJobs())
	})
	s.renderDialog(c)
}

func copyOr[T any](p *T, fallback T) *T {
	if p != nil {
		fallback = *p
	}
	return &fallback
}
