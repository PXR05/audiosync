package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/google/uuid"
)

type Store struct {
	mu   sync.RWMutex
	dir  string
	path string
	cfg  AppConfig
}

func DefaultConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if mygo.IsDev() {
		return filepath.Join(base, "AudioSync-Dev"), nil
	}
	dir := filepath.Join(base, "AudioSync")

	newCfg := filepath.Join(dir, "config.json")
	if _, err := os.Stat(newCfg); errors.Is(err, os.ErrNotExist) {
		legacyCfg := filepath.Join(base, "CymaticSync", "config.json")
		if data, rErr := os.ReadFile(legacyCfg); rErr == nil {
			_ = os.MkdirAll(dir, 0o755)
			_ = os.WriteFile(newCfg, data, 0o644)
		}
	}
	return dir, nil
}

func OpenStore(configDir string) (*Store, error) {
	if configDir == "" {
		var err error
		configDir, err = DefaultConfigDir()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, err
	}
	cfgPath := filepath.Join(configDir, "config.json")
	s := &Store{
		dir:  configDir,
		path: cfgPath,
		cfg:  DefaultConfig(),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s.saveLocked()
		}
		return err
	}
	loaded := DefaultConfig()
	if err := json.Unmarshal(data, &loaded); err != nil {
		return err
	}
	s.cfg = normalizeConfig(loaded)
	return nil
}

func normalizeConfig(c AppConfig) AppConfig {
	if c.Version == 0 {
		c.Version = 1
	}
	if c.Settings.Concurrency <= 0 {
		c.Settings.Concurrency = 4
	}
	if c.Settings.Concurrency > 16 {
		c.Settings.Concurrency = 16
	}
	if c.Settings.AutoSyncDebounceSec < 0 {
		c.Settings.AutoSyncDebounceSec = 2
	}
	if c.Settings.Theme == "" {
		c.Settings.Theme = "system"
	}
	if c.Settings.FontSize == "" {
		c.Settings.FontSize = "medium"
	}
	if len(c.Settings.AudioExtensions) == 0 {
		c.Settings.AudioExtensions = DefaultAudioExtensions()
	}
	if c.Sources == nil {
		c.Sources = []Source{}
	}
	if c.Devices == nil {
		c.Devices = []Device{}
	}
	if c.Mappings == nil {
		c.Mappings = []SyncMapping{}
	}
	return c
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, "config.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (s *Store) Snapshot() AppConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

func cloneConfig(c AppConfig) AppConfig {
	out := c
	out.Settings.AudioExtensions = slices.Clone(c.Settings.AudioExtensions)
	out.Sources = make([]Source, len(c.Sources))
	for i, src := range c.Sources {
		out.Sources[i] = cloneSource(src)
	}
	out.Devices = slices.Clone(c.Devices)
	out.Mappings = make([]SyncMapping, len(c.Mappings))
	for i, m := range c.Mappings {
		m.FilterValues = slices.Clone(m.FilterValues)
		m.FilterLabels = slices.Clone(m.FilterLabels)
		out.Mappings[i] = m
	}
	return out
}

func cloneSource(src Source) Source {
	if src.Local != nil {
		v := *src.Local
		src.Local = &v
	}
	if src.AudioStream != nil {
		v := *src.AudioStream
		src.AudioStream = &v
	}
	if src.Subsonic != nil {
		v := *src.Subsonic
		src.Subsonic = &v
	}
	if src.Jellyfin != nil {
		v := *src.Jellyfin
		src.Jellyfin = &v
	}
	if src.SMB != nil {
		v := *src.SMB
		src.SMB = &v
	}
	return src
}

func (s *Store) Settings() AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := s.cfg.Settings
	st.AudioExtensions = slices.Clone(st.AudioExtensions)
	return st
}

func (s *Store) UpdateSettings(st AppSettings) (AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if st.Concurrency < 1 {
		st.Concurrency = 1
	} else if st.Concurrency > 16 {
		st.Concurrency = 16
	}
	if st.AutoSyncDebounceSec < 0 {
		st.AutoSyncDebounceSec = 0
	}
	if st.Theme != "dark" && st.Theme != "light" && st.Theme != "system" {
		st.Theme = "system"
	}
	if st.FontSize != "small" && st.FontSize != "medium" && st.FontSize != "large" && st.FontSize != "xlarge" {
		st.FontSize = "medium"
	}
	exts := make([]string, 0, len(st.AudioExtensions))
	for _, e := range st.AudioExtensions {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		if !slices.Contains(exts, e) {
			exts = append(exts, e)
		}
	}
	if len(exts) == 0 {
		exts = DefaultAudioExtensions()
	}
	st.AudioExtensions = exts

	s.cfg.Settings = st
	if err := s.saveLocked(); err != nil {
		return AppSettings{}, err
	}
	return st, nil
}

func (s *Store) Sources() []Source {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Source, len(s.cfg.Sources))
	for i, src := range s.cfg.Sources {
		out[i] = cloneSource(src)
	}
	return out
}

func (s *Store) GetSource(id string) (Source, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, src := range s.cfg.Sources {
		if src.ID == id {
			return cloneSource(src), true
		}
	}
	return Source{}, false
}

func (s *Store) SaveSource(src Source) (Source, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if src.ID == "" {
		src.ID = uuid.NewString()
		src.CreatedAt = now
	}
	src.UpdatedAt = now
	if src.SMB != nil && src.SMB.Port <= 0 {
		src.SMB.Port = 445
	}

	idx := slices.IndexFunc(s.cfg.Sources, func(x Source) bool { return x.ID == src.ID })
	if idx >= 0 {
		if src.CreatedAt == 0 {
			src.CreatedAt = s.cfg.Sources[idx].CreatedAt
		}
		s.cfg.Sources[idx] = cloneSource(src)
	} else {
		if src.CreatedAt == 0 {
			src.CreatedAt = now
		}
		s.cfg.Sources = append(s.cfg.Sources, cloneSource(src))
	}
	if err := s.saveLocked(); err != nil {
		return Source{}, err
	}
	return cloneSource(src), nil
}

func (s *Store) DeleteSource(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cfg.Sources = slices.DeleteFunc(s.cfg.Sources, func(x Source) bool { return x.ID == id })
	s.cfg.Mappings = slices.DeleteFunc(s.cfg.Mappings, func(m SyncMapping) bool { return m.SourceID == id })
	return s.saveLocked()
}

func (s *Store) Devices() []Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.cfg.Devices)
}

func (s *Store) GetDevice(id string) (Device, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.cfg.Devices {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

func (s *Store) SaveDevice(dev Device) (Device, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if dev.ID == "" {
		dev.ID = uuid.NewString()
	}
	if dev.CreatedAt == 0 {
		dev.CreatedAt = time.Now().UnixMilli()
	}

	idx := slices.IndexFunc(s.cfg.Devices, func(x Device) bool { return x.ID == dev.ID })
	if idx >= 0 {
		s.cfg.Devices[idx] = dev
	} else {
		s.cfg.Devices = append(s.cfg.Devices, dev)
	}
	if err := s.saveLocked(); err != nil {
		return Device{}, err
	}
	return dev, nil
}

func (s *Store) UpdateDeviceMount(id, mountPath, label string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := slices.IndexFunc(s.cfg.Devices, func(x Device) bool { return x.ID == id })
	if idx < 0 {
		return nil
	}
	changed := false
	if mountPath != "" && s.cfg.Devices[idx].LastMountPath != mountPath {
		s.cfg.Devices[idx].LastMountPath = mountPath
		changed = true
	}
	if label != "" && s.cfg.Devices[idx].VolumeLabel != label {
		s.cfg.Devices[idx].VolumeLabel = label
		changed = true
	}
	if !changed {
		return nil
	}
	return s.saveLocked()
}

func (s *Store) DeleteDevice(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cfg.Devices = slices.DeleteFunc(s.cfg.Devices, func(x Device) bool { return x.ID == id })
	s.cfg.Mappings = slices.DeleteFunc(s.cfg.Mappings, func(m SyncMapping) bool { return m.DeviceID == id })
	return s.saveLocked()
}

func (s *Store) Mappings() []SyncMapping {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.cfg.Mappings)
}

func (s *Store) GetMapping(id string) (SyncMapping, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, m := range s.cfg.Mappings {
		if m.ID == id {
			return m, true
		}
	}
	return SyncMapping{}, false
}

func (s *Store) SaveMapping(m SyncMapping) (SyncMapping, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	if m.SyncMode == "" {
		m.SyncMode = SyncMirror
	}
	if m.FolderStructure == "" {
		m.FolderStructure = StructurePreserve
	}
	if m.FilterType == "" {
		m.FilterType = FilterAll
	}
	m.FilterValues = slices.Clone(m.FilterValues)
	m.FilterLabels = slices.Clone(m.FilterLabels)
	m.TargetSubDir = strings.Trim(strings.ReplaceAll(m.TargetSubDir, "\\", "/"), "/")

	idx := slices.IndexFunc(s.cfg.Mappings, func(x SyncMapping) bool { return x.ID == m.ID })
	if idx >= 0 {
		if m.LastSyncedAt == 0 {
			m.LastSyncedAt = s.cfg.Mappings[idx].LastSyncedAt
			m.LastFileCount = s.cfg.Mappings[idx].LastFileCount
			m.LastBytesSynced = s.cfg.Mappings[idx].LastBytesSynced
		}
		s.cfg.Mappings[idx] = m
	} else {
		s.cfg.Mappings = append(s.cfg.Mappings, m)
	}
	if err := s.saveLocked(); err != nil {
		return SyncMapping{}, err
	}
	return m, nil
}

func (s *Store) RecordMappingSync(id string, syncedAt int64, fileCount int, bytesSynced int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := slices.IndexFunc(s.cfg.Mappings, func(x SyncMapping) bool { return x.ID == id })
	if idx < 0 {
		return nil
	}
	s.cfg.Mappings[idx].LastSyncedAt = syncedAt
	s.cfg.Mappings[idx].LastFileCount = fileCount
	s.cfg.Mappings[idx].LastBytesSynced = bytesSynced
	return s.saveLocked()
}

func (s *Store) DeleteMapping(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cfg.Mappings = slices.DeleteFunc(s.cfg.Mappings, func(m SyncMapping) bool { return m.ID == id })
	return s.saveLocked()
}
