package app

import (
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"time"

	"audiosync/internal/config"
	"audiosync/internal/devices"
	"audiosync/internal/sources"
	"audiosync/internal/syncer"
	"audiosync/internal/updater"
	"github.com/egoist/mygo"
	"github.com/google/uuid"
)

type DevicesPayload struct {
	Statuses []devices.DeviceStatus   `json:"statuses"`
	Detected []devices.DetectedVolume `json:"detected"`
}

type AppState struct {
	Config   config.AppConfig         `json:"config"`
	Statuses []devices.DeviceStatus   `json:"statuses"`
	Detected []devices.DetectedVolume `json:"detected"`
	Jobs     []syncer.SyncJob         `json:"jobs"`
	Logs     []syncer.LogEntry        `json:"logs"`
	Update   updater.UpdateState      `json:"update"`
}

type SyncService struct {
	store   *config.Store
	watcher *devices.Watcher
	engine  *syncer.Engine
	updater *updater.Manager
	getWin  func() *mygo.Window
}

func NewSyncService(
	store *config.Store,
	watcher *devices.Watcher,
	engine *syncer.Engine,
	upd *updater.Manager,
	getWin func() *mygo.Window,
) *SyncService {
	return &SyncService{
		store:   store,
		watcher: watcher,
		engine:  engine,
		updater: upd,
		getWin:  getWin,
	}
}

func (s *SyncService) GetState() AppState {
	statuses, detected := s.watcher.ScanNow(false)
	var updateState updater.UpdateState
	if s.updater != nil {
		updateState = s.updater.State()
	}
	return AppState{
		Config:   s.store.Snapshot(),
		Statuses: statuses,
		Detected: detected,
		Jobs:     s.engine.Jobs(),
		Logs:     s.engine.RecentLogs(),
		Update:   updateState,
	}
}

func (s *SyncService) PickDirectory(title string) (string, error) {
	return s.PickDirectoryIn(title, "")
}

func (s *SyncService) PickDirectoryIn(title, defaultPath string) (string, error) {
	if title == "" {
		title = "Select Folder"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            s.getWin(),
		Title:             title,
		DefaultPath:       defaultPath,
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

func (s *SyncService) BrowseSourceCatalog(sourceID string) (sources.SourceCatalog, error) {
	src, ok := s.store.GetSource(sourceID)
	if !ok {
		return sources.SourceCatalog{}, fmt.Errorf("source %s not found", sourceID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	prov, err := sources.NewProvider(src, s.store.Settings().AudioExtensions)
	if err != nil {
		return sources.SourceCatalog{}, err
	}
	return sources.BuildCatalog(ctx, prov)
}

func (s *SyncService) SaveSource(src config.Source) (config.Source, error) {
	return s.store.SaveSource(src)
}

func (s *SyncService) DeleteSource(id string) error {
	return s.store.DeleteSource(id)
}

func (s *SyncService) TestSource(src config.Source) (sources.ConnectionInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	prov, err := sources.NewProvider(src, s.store.Settings().AudioExtensions)
	if err != nil {
		return sources.ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	return prov.TestConnection(ctx)
}

func (s *SyncService) CheckSourceCompatibility(src config.Source) string {
	if !src.Enabled || src.Type != config.SourceAudioStream || src.AudioStream == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	prov := sources.NewAudioStreamProvider(*src.AudioStream)
	if err := prov.CheckCompatibility(ctx); err != nil {
		return err.Error()
	}
	return ""
}

func (s *SyncService) FetchSourcePlaylists(src config.Source) ([]sources.PlaylistOption, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	prov, err := sources.NewProvider(src, s.store.Settings().AudioExtensions)
	if err != nil {
		return nil, err
	}
	lister, ok := prov.(sources.PlaylistLister)
	if !ok {
		return []sources.PlaylistOption{}, nil
	}
	return lister.ListPlaylists(ctx)
}

func (s *SyncService) RefreshDevices() DevicesPayload {
	statuses, detected := s.watcher.ScanNow(true)
	return DevicesPayload{Statuses: statuses, Detected: detected}
}

func (s *SyncService) RegisterDevice(mountPath, name string) (config.Device, error) {
	_, detected := s.watcher.ScanNow(false)
	var found *devices.DetectedVolume
	for i := range detected {
		if detected[i].MountPath == mountPath {
			found = &detected[i]
			break
		}
	}
	if found == nil {
		return config.Device{}, fmt.Errorf("volume %s not found", mountPath)
	}
	markerID := found.MarkerID
	if markerID == "" {
		markerID = uuid.NewString()
	}
	if name == "" {
		if found.VolumeLabel != "" {
			name = found.VolumeLabel
		} else {
			name = fmt.Sprintf("USB Drive (%s)", found.MountPath)
		}
	}
	_ = devices.WriteDeviceMarker(found.MountPath, markerID, name)

	dev, err := s.store.SaveDevice(config.Device{
		Name:          name,
		VolumeSerial:  found.VolumeSerial,
		VolumeLabel:   found.VolumeLabel,
		MarkerID:      markerID,
		LastMountPath: found.MountPath,
		AutoSync:      true,
	})
	if err != nil {
		return config.Device{}, err
	}
	s.watcher.ScanNow(true)
	return dev, nil
}

func (s *SyncService) AddFolderDevice(folderPath, name string) (config.Device, error) {
	if folderPath == "" {
		return config.Device{}, fmt.Errorf("folder path is required")
	}
	if name == "" {
		name = folderPath
	}
	dev, err := s.store.SaveDevice(config.Device{
		Name:          name,
		CustomPath:    folderPath,
		LastMountPath: folderPath,
		AutoSync:      true,
	})
	if err != nil {
		return config.Device{}, err
	}
	s.watcher.ScanNow(true)
	return dev, nil
}

func (s *SyncService) UpdateDevice(dev config.Device) (config.Device, error) {
	saved, err := s.store.SaveDevice(dev)
	if err != nil {
		return config.Device{}, err
	}
	s.watcher.ScanNow(true)
	return saved, nil
}

func (s *SyncService) DeleteDevice(id string) error {
	if err := s.store.DeleteDevice(id); err != nil {
		return err
	}
	s.watcher.ScanNow(true)
	return nil
}

func (s *SyncService) SaveMapping(m config.SyncMapping) (config.SyncMapping, error) {
	return s.store.SaveMapping(m)
}

func (s *SyncService) DeleteMapping(id string) error {
	return s.store.DeleteMapping(id)
}

func (s *SyncService) PreviewMapping(id string) (syncer.PreviewResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return s.engine.PreviewMapping(ctx, id)
}

func (s *SyncService) SyncDevice(deviceID string) (string, error) {
	return s.engine.SyncDevice(deviceID)
}

func (s *SyncService) SyncMapping(mappingID string) (string, error) {
	return s.engine.SyncMapping(mappingID)
}

func (s *SyncService) SyncAll() []string {
	return s.engine.SyncAllConnected()
}

func (s *SyncService) CancelJob(jobID string) {
	s.engine.CancelJob(jobID)
}

func (s *SyncService) CancelAll() {
	s.engine.CancelAll()
}

func (s *SyncService) UpdateSettings(st config.AppSettings) (config.AppSettings, error) {
	saved, err := s.store.UpdateSettings(st)
	if err != nil {
		return config.AppSettings{}, err
	}
	_ = mygo.App.SetOpenAtLogin(saved.OpenAtLogin)
	mygo.Updater.SetPrereleases(saved.IncludePrereleases)
	return saved, nil
}

func (s *SyncService) CheckForUpdates() (updater.UpdateState, error) {
	if s.updater == nil {
		return updater.UpdateState{}, fmt.Errorf("updater not initialized")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.updater.Check(ctx, s.store.Settings().IncludePrereleases)
}

func (s *SyncService) InstallUpdate() (updater.UpdateState, error) {
	if s.updater == nil {
		return updater.UpdateState{}, fmt.Errorf("updater not initialized")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return s.updater.Install(ctx)
}

func (s *SyncService) RelaunchApp() {
	if s.updater != nil {
		s.updater.Relaunch()
	}
}

func (s *SyncService) OpenExternalURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("unsupported url: %s", rawURL)
	}
	return mygo.Shell.OpenExternal(rawURL)
}

func (s *SyncService) CheckFFmpeg() syncer.FFmpegStatus {
	return syncer.DetectFFmpeg(s.store.Settings().FFmpegPath)
}

func (s *SyncService) OpenConfigDir() error {
	dir := s.store.Dir()
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", dir).Start()
	case "darwin":
		return exec.Command("open", dir).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}
