//go:build !windows

package devices

import (
	"os"
	"path/filepath"
	"runtime"
)

func DetectVolumes() ([]DetectedVolume, error) {
	var roots []string
	switch runtime.GOOS {
	case "darwin":
		roots = []string{"/Volumes"}
	default:
		user := os.Getenv("USER")
		roots = []string{"/media", "/run/media"}
		if user != "" {
			roots = append(roots, filepath.Join("/media", user), filepath.Join("/run/media", user))
		}
	}

	var out []DetectedVolume
	seen := make(map[string]struct{})
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			full := filepath.Join(root, e.Name())
			if _, ok := seen[full]; ok {
				continue
			}
			seen[full] = struct{}{}
			markerID := ""
			if m, ok := ReadDeviceMarker(full); ok {
				markerID = m.MarkerID
			}
			out = append(out, DetectedVolume{
				MountPath:   full,
				VolumeLabel: e.Name(),
				MarkerID:    markerID,
				BusType:     "REMOVABLE",
				Removable:   true,
			})
		}
	}
	return out, nil
}

func hideFile(_ string) error {
	return nil
}
