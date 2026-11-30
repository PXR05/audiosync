package syncer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type SyncedFileEntry struct {
	SourceFileID string `json:"sourceFileId"`
	Size         int64  `json:"size"`
	SourceSize   int64  `json:"sourceSize,omitempty"`
	ModTimeUnix  int64  `json:"modTimeUnix"`
	Checksum     string `json:"checksum,omitempty"`
	ConvertSpec  string `json:"convertSpec,omitempty"`
}

type DeviceManifest struct {
	mu       sync.Mutex
	path     string
	DeviceID string                                `json:"deviceId"`
	Mappings map[string]map[string]SyncedFileEntry `json:"mappings"`
}

func LoadDeviceManifest(configDir, deviceID string) (*DeviceManifest, error) {
	dir := filepath.Join(configDir, "manifests")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	p := filepath.Join(dir, deviceID+".json")
	m := &DeviceManifest{
		path:     p,
		DeviceID: deviceID,
		Mappings: make(map[string]map[string]SyncedFileEntry),
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return m, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, err
	}
	if m.Mappings == nil {
		m.Mappings = make(map[string]map[string]SyncedFileEntry)
	}
	m.path = p
	m.DeviceID = deviceID
	return m, nil
}

func (m *DeviceManifest) Save() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(m.path)
	tmp, err := os.CreateTemp(dir, ".manifest.*.tmp")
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
	if err := atomicReplace(tmpPath, m.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (m *DeviceManifest) MappingFiles(mappingID string) map[string]SyncedFileEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	src := m.Mappings[mappingID]
	out := make(map[string]SyncedFileEntry, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func (m *DeviceManifest) SetEntry(mappingID, relDevicePath string, entry SyncedFileEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Mappings[mappingID] == nil {
		m.Mappings[mappingID] = make(map[string]SyncedFileEntry)
	}
	m.Mappings[mappingID][relDevicePath] = entry
}

func (m *DeviceManifest) RemoveEntry(mappingID, relDevicePath string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Mappings[mappingID] != nil {
		delete(m.Mappings[mappingID], relDevicePath)
	}
}

func (m *DeviceManifest) IsOwnedByOther(mappingID, relDevicePath string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, files := range m.Mappings {
		if id == mappingID {
			continue
		}
		if _, ok := files[relDevicePath]; ok {
			return true
		}
	}
	return false
}
