package devices

import (
	"os"
	"slices"
	"sync"
	"time"

	"cymatic-sync/internal/config"
)

type ChangeCallback func(statuses []DeviceStatus, detected []DetectedVolume, attachedIDs, detachedIDs []string)

type Watcher struct {
	store    *config.Store
	interval time.Duration
	onChange ChangeCallback

	mu            sync.RWMutex
	lastStatuses  []DeviceStatus
	lastDetected  []DetectedVolume
	lastConnected map[string]bool
	stopCh        chan struct{}
}

func NewWatcher(store *config.Store, interval time.Duration, onChange ChangeCallback) *Watcher {
	if interval <= 0 {
		interval = 1500 * time.Millisecond
	}
	return &Watcher{
		store:         store,
		interval:      interval,
		onChange:      onChange,
		lastConnected: make(map[string]bool),
		stopCh:        make(chan struct{}),
	}
}

func (w *Watcher) Start() {
	_, _ = w.ScanNow(false)
	go func() {
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-w.stopCh:
				return
			case <-ticker.C:
				_, _ = w.ScanNow(true)
			}
		}
	}()
}

func (w *Watcher) Stop() {
	select {
	case <-w.stopCh:
	default:
		close(w.stopCh)
	}
}

func (w *Watcher) Statuses() []DeviceStatus {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return slices.Clone(w.lastStatuses)
}

func (w *Watcher) Detected() []DetectedVolume {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return slices.Clone(w.lastDetected)
}

func (w *Watcher) ScanNow(notify bool) ([]DeviceStatus, []DetectedVolume) {
	vols, err := DetectVolumes()
	if err != nil {
		vols = nil
	}
	registered := w.store.Devices()

	statuses := make([]DeviceStatus, 0, len(registered))
	nowConnected := make(map[string]bool, len(registered))

	for i := range vols {
		vols[i].Registered = false
	}

	for _, dev := range registered {
		st := DeviceStatus{Device: dev}
		if dev.CustomPath != "" {
			if info, err := os.Stat(dev.CustomPath); err == nil && info.IsDir() {
				st.Connected = true
				st.MountPath = dev.CustomPath
			}
		} else {
			for vi := range vols {
				v := &vols[vi]
				matched := (dev.MarkerID != "" && v.MarkerID == dev.MarkerID) ||
					(dev.VolumeSerial != "" && v.VolumeSerial == dev.VolumeSerial)
				if matched {
					v.Registered = true
					st.Connected = true
					st.MountPath = v.MountPath
					st.TotalBytes = v.TotalBytes
					st.FreeBytes = v.FreeBytes
					if v.MountPath != dev.LastMountPath || (v.VolumeLabel != "" && v.VolumeLabel != dev.VolumeLabel) {
						_ = w.store.UpdateDeviceMount(dev.ID, v.MountPath, v.VolumeLabel)
						st.Device.LastMountPath = v.MountPath
						if v.VolumeLabel != "" {
							st.Device.VolumeLabel = v.VolumeLabel
						}
					}
					break
				}
			}
		}
		statuses = append(statuses, st)
		nowConnected[dev.ID] = st.Connected
	}

	w.mu.Lock()
	var attached, detached []string
	changed := len(statuses) != len(w.lastStatuses) || len(vols) != len(w.lastDetected)
	for id, conn := range nowConnected {
		prev, existed := w.lastConnected[id]
		if conn && !prev {
			attached = append(attached, id)
			changed = true
		} else if existed && !conn && prev {
			detached = append(detached, id)
			changed = true
		}
	}
	if !changed {
		for i := range vols {
			if vols[i].MountPath != w.lastDetected[i].MountPath ||
				vols[i].Registered != w.lastDetected[i].Registered ||
				vols[i].MarkerID != w.lastDetected[i].MarkerID {
				changed = true
				break
			}
		}
	}
	w.lastStatuses = statuses
	w.lastDetected = vols
	w.lastConnected = nowConnected
	w.mu.Unlock()

	if notify && changed && w.onChange != nil {
		w.onChange(slices.Clone(statuses), slices.Clone(vols), attached, detached)
	}
	return statuses, vols
}
