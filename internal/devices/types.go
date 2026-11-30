package devices

import (
	"encoding/json"
	"os"
	"path/filepath"

	"cymatic-sync/internal/config"
)

const markerFilename = ".syncpixel-device.json"

type DeviceMarker struct {
	MarkerID string `json:"markerId"`
	Name     string `json:"name"`
}

type DetectedVolume struct {
	MountPath    string `json:"mountPath"`
	VolumeLabel  string `json:"volumeLabel"`
	VolumeSerial string `json:"volumeSerial"`
	MarkerID     string `json:"markerId,omitempty"`
	BusType      string `json:"busType"`
	TotalBytes   uint64 `json:"totalBytes"`
	FreeBytes    uint64 `json:"freeBytes"`
	Removable    bool   `json:"removable"`
	Registered   bool   `json:"registered"`
}

type DeviceStatus struct {
	Device     config.Device `json:"device"`
	Connected  bool          `json:"connected"`
	MountPath  string        `json:"mountPath,omitempty"`
	TotalBytes uint64        `json:"totalBytes"`
	FreeBytes  uint64        `json:"freeBytes"`
}

func ReadDeviceMarker(mountPath string) (DeviceMarker, bool) {
	data, err := os.ReadFile(filepath.Join(mountPath, markerFilename))
	if err != nil {
		return DeviceMarker{}, false
	}
	var m DeviceMarker
	if err := json.Unmarshal(data, &m); err != nil || m.MarkerID == "" {
		return DeviceMarker{}, false
	}
	return m, true
}

func WriteDeviceMarker(mountPath, markerID, name string) error {
	data, err := json.MarshalIndent(DeviceMarker{MarkerID: markerID, Name: name}, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(mountPath, markerFilename)
	tmp, err := os.CreateTemp(mountPath, ".syncpixel-marker.*.tmp")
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
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	cleanup = false
	_ = hideFile(target)
	return nil
}
