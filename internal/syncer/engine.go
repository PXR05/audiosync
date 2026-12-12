package syncer

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/devices"
	"cymatic-sync/internal/sources"
	"github.com/google/uuid"
)

type JobStatus string

const (
	JobQueued    JobStatus = "queued"
	JobListing   JobStatus = "listing"
	JobSyncing   JobStatus = "syncing"
	JobCompleted JobStatus = "completed"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
)

type ActiveTransfer struct {
	ID         string `json:"id"`
	Filename   string `json:"filename"`
	RelPath    string `json:"relPath"`
	Stage      string `json:"stage"`
	BytesDone  int64  `json:"bytesDone"`
	BytesTotal int64  `json:"bytesTotal"`
	StartedAt  int64  `json:"startedAt"`
}

type SyncJob struct {
	ID              string           `json:"id"`
	DeviceID        string           `json:"deviceId"`
	DeviceName      string           `json:"deviceName"`
	MappingID       string           `json:"mappingId,omitempty"`
	Status          JobStatus        `json:"status"`
	FilesTotal      int              `json:"filesTotal"`
	FilesDone       int              `json:"filesDone"`
	FilesCopied     int              `json:"filesCopied"`
	FilesSkipped    int              `json:"filesSkipped"`
	FilesDeleted    int              `json:"filesDeleted"`
	FilesFailed     int              `json:"filesFailed"`
	BytesTotal      int64            `json:"bytesTotal"`
	BytesDone       int64            `json:"bytesDone"`
	SpeedBPS        int64            `json:"speedBps"`
	CurrentFile     string           `json:"currentFile,omitempty"`
	ActiveTransfers []ActiveTransfer `json:"activeTransfers,omitempty"`
	StartedAt       int64            `json:"startedAt"`
	FinishedAt      int64            `json:"finishedAt,omitempty"`
	Error           string           `json:"error,omitempty"`
}

type LogEntry struct {
	Timestamp int64  `json:"timestamp"`
	Level     string `json:"level"`
	DeviceID  string `json:"deviceId,omitempty"`
	Message   string `json:"message"`
}

type PreviewResult struct {
	MappingID    string   `json:"mappingId"`
	AddCount     int      `json:"addCount"`
	UpdateCount  int      `json:"updateCount"`
	DeleteCount  int      `json:"deleteCount"`
	SkipCount    int      `json:"skipCount"`
	TransferSize int64    `json:"transferSize"`
	SamplePaths  []string `json:"samplePaths"`
}

type pathLocker struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func newPathLocker() *pathLocker {
	return &pathLocker{locks: make(map[string]*sync.Mutex)}
}

func (p *pathLocker) Lock(key string) func() {
	p.mu.Lock()
	l, ok := p.locks[key]
	if !ok {
		l = &sync.Mutex{}
		p.locks[key] = l
	}
	p.mu.Unlock()
	l.Lock()
	return l.Unlock
}

type Engine struct {
	store      *config.Store
	watcher    *devices.Watcher
	onProgress func([]SyncJob)
	onLog      func(LogEntry)

	mu         sync.Mutex
	jobs       map[string]*SyncJob
	cancels    map[string]context.CancelFunc
	devActive  map[string]bool
	recentLogs []LogEntry
}

func NewEngine(
	store *config.Store,
	watcher *devices.Watcher,
	onProgress func([]SyncJob),
	onLog func(LogEntry),
) *Engine {
	return &Engine{
		store:      store,
		watcher:    watcher,
		onProgress: onProgress,
		onLog:      onLog,
		jobs:       make(map[string]*SyncJob),
		cancels:    make(map[string]context.CancelFunc),
		devActive:  make(map[string]bool),
	}
}

func (e *Engine) log(level, deviceID, msg string) {
	entry := LogEntry{
		Timestamp: time.Now().UnixMilli(),
		Level:     level,
		DeviceID:  deviceID,
		Message:   msg,
	}
	e.mu.Lock()
	e.recentLogs = append(e.recentLogs, entry)
	if len(e.recentLogs) > 200 {
		e.recentLogs = e.recentLogs[len(e.recentLogs)-200:]
	}
	e.mu.Unlock()
	if e.onLog != nil {
		e.onLog(entry)
	}
}

func (e *Engine) RecentLogs() []LogEntry {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.recentLogs)
}

func (e *Engine) Jobs() []SyncJob {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]SyncJob, 0, len(e.jobs))
	for _, j := range e.jobs {
		copyJob := *j
		copyJob.ActiveTransfers = slices.Clone(j.ActiveTransfers)
		out = append(out, copyJob)
	}
	slices.SortFunc(out, func(a, b SyncJob) int {
		if a.StartedAt > b.StartedAt {
			return -1
		}
		if a.StartedAt < b.StartedAt {
			return 1
		}
		return 0
	})
	return out
}

func (e *Engine) emitProgress() {
	if e.onProgress != nil {
		e.onProgress(e.Jobs())
	}
}

func (e *Engine) SyncAllConnected() []string {
	statuses := e.watcher.Statuses()
	var started []string
	for _, st := range statuses {
		if !st.Connected {
			continue
		}
		if jobID, err := e.SyncDevice(st.Device.ID); err == nil && jobID != "" {
			started = append(started, jobID)
		}
	}
	return started
}

func (e *Engine) SyncDevice(deviceID string) (string, error) {
	return e.startSync(deviceID, "")
}

func (e *Engine) SyncMapping(mappingID string) (string, error) {
	m, ok := e.store.GetMapping(mappingID)
	if !ok {
		return "", fmt.Errorf("mapping %s not found", mappingID)
	}
	return e.startSync(m.DeviceID, mappingID)
}

func (e *Engine) startSync(deviceID, onlyMappingID string) (string, error) {
	dev, ok := e.store.GetDevice(deviceID)
	if !ok {
		return "", fmt.Errorf("device %s not found", deviceID)
	}
	mountPath := e.resolveMountPath(deviceID)
	if mountPath == "" {
		return "", fmt.Errorf("device %q is not connected", dev.Name)
	}

	allMappings := e.store.Mappings()
	var targets []config.SyncMapping
	for _, m := range allMappings {
		if m.DeviceID != deviceID || !m.Enabled {
			continue
		}
		if onlyMappingID != "" && m.ID != onlyMappingID {
			continue
		}
		targets = append(targets, m)
	}
	if len(targets) == 0 {
		return "", fmt.Errorf("no enabled mappings for %q", dev.Name)
	}

	e.mu.Lock()
	if e.devActive[deviceID] {
		e.mu.Unlock()
		return "", fmt.Errorf("sync already running for %q", dev.Name)
	}
	e.devActive[deviceID] = true
	ctx, cancel := context.WithCancel(context.Background())
	jobID := uuid.NewString()
	job := &SyncJob{
		ID:         jobID,
		DeviceID:   deviceID,
		DeviceName: dev.Name,
		MappingID:  onlyMappingID,
		Status:     JobQueued,
		StartedAt:  time.Now().UnixMilli(),
	}
	e.jobs[jobID] = job
	e.cancels[jobID] = cancel

	if len(e.jobs) > 25 {
		for id, j := range e.jobs {
			if j.FinishedAt > 0 && id != jobID {
				delete(e.jobs, id)
				if len(e.jobs) <= 25 {
					break
				}
			}
		}
	}
	e.mu.Unlock()

	e.emitProgress()
	go e.runJob(ctx, job, dev, mountPath, targets)
	return jobID, nil
}

func (e *Engine) CancelJob(jobID string) {
	e.mu.Lock()
	cancel := e.cancels[jobID]
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (e *Engine) CancelAll() {
	e.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(e.cancels))
	for _, c := range e.cancels {
		cancels = append(cancels, c)
	}
	e.mu.Unlock()
	for _, c := range cancels {
		c()
	}
}

func (e *Engine) resolveMountPath(deviceID string) string {
	for _, st := range e.watcher.Statuses() {
		if st.Device.ID == deviceID && st.Connected {
			return st.MountPath
		}
	}

	if dev, ok := e.store.GetDevice(deviceID); ok && dev.CustomPath != "" {
		if info, err := os.Stat(dev.CustomPath); err == nil && info.IsDir() {
			return dev.CustomPath
		}
	}
	return ""
}

type syncTask struct {
	mapping   config.SyncMapping
	provider  sources.Provider
	file      sources.RemoteFile
	relDevice string
	destPath  string
}

func (e *Engine) runJob(
	ctx context.Context,
	job *SyncJob,
	dev config.Device,
	mountPath string,
	mappings []config.SyncMapping,
) {
	defer func() {
		e.mu.Lock()
		delete(e.devActive, dev.ID)
		delete(e.cancels, job.ID)
		e.mu.Unlock()
		e.emitProgress()
	}()

	settings := e.store.Settings()
	e.log("info", dev.ID, fmt.Sprintf("[%s] Starting sync (%d mapping(s)) -> %s", dev.Name, len(mappings), mountPath))

	if err := SweepStaleTempFilesCtx(ctx, mountPath); err != nil && ctx.Err() != nil {
		e.finishJob(job, JobCancelled, "cancelled")
		return
	}

	manifest, err := LoadDeviceManifest(e.store.Dir(), dev.ID)
	if err != nil {
		e.finishJob(job, JobFailed, err.Error())
		return
	}

	e.setJobStatus(job, JobListing, "")

	type listedMapping struct {
		mapping  config.SyncMapping
		provider sources.Provider
		files    []sources.RemoteFile
		err      error
	}

	listed := make([]listedMapping, len(mappings))
	var listWG sync.WaitGroup
	for i, m := range mappings {
		listWG.Add(1)
		go func(idx int, mp config.SyncMapping) {
			defer listWG.Done()
			src, ok := e.store.GetSource(mp.SourceID)
			if !ok || !src.Enabled {
				listed[idx] = listedMapping{mapping: mp, err: fmt.Errorf("source unavailable or disabled")}
				return
			}
			prov, err := sources.NewProvider(src, settings.AudioExtensions)
			if err != nil {
				listed[idx] = listedMapping{mapping: mp, err: err}
				return
			}
			files, err := listFilesForMapping(ctx, prov, mp)
			listed[idx] = listedMapping{mapping: mp, provider: prov, files: files, err: err}
		}(i, m)
	}
	listWG.Wait()

	if ctx.Err() != nil {
		e.finishJob(job, JobCancelled, "cancelled")
		return
	}

	var tasks []syncTask
	var renameOps []renameOp
	desiredByMapping := make(map[string]map[string]sources.RemoteFile)
	claimedByAny := make(map[string]struct{})
	plannedByMapping := make(map[string][]plannedFile)
	claimedOwners := make(map[string]map[string]struct{})
	var totalBytes int64
	var skippedInitial int
	var deletedCount int

	for _, lm := range listed {
		if lm.err != nil {
			e.log("error", dev.ID, fmt.Sprintf("[%s] Listing failed for mapping %s: %v", dev.Name, lm.mapping.ID, lm.err))
			e.mu.Lock()
			job.FilesFailed++
			e.mu.Unlock()
			continue
		}
		planned := assignRelPaths(lm.files, lm.mapping, settings.AudioExtensions)
		plannedByMapping[lm.mapping.ID] = planned
		desired := make(map[string]sources.RemoteFile, len(planned))
		for _, p := range planned {
			desired[p.relDevice] = p.file
			claimedByAny[p.relDevice] = struct{}{}
			if claimedOwners[p.relDevice] == nil {
				claimedOwners[p.relDevice] = make(map[string]struct{})
			}
			claimedOwners[p.relDevice][lm.mapping.ID] = struct{}{}
		}
		desiredByMapping[lm.mapping.ID] = desired
	}

	for _, lm := range listed {
		if ctx.Err() != nil {
			_ = manifest.Save()
			e.finishJob(job, JobCancelled, "cancelled")
			return
		}
		if lm.err != nil {
			continue
		}
		tracked := manifest.MappingFiles(lm.mapping.ID)
		isOwnedByOther := func(rel string) bool {
			if manifest.IsOwnedByOther(lm.mapping.ID, rel) {
				return true
			}
			for ownerID := range claimedOwners[rel] {
				if ownerID != lm.mapping.ID {
					return true
				}
			}
			return false
		}
		plan := planMappingSync(ctx, mountPath, lm.mapping, lm.provider, plannedByMapping[lm.mapping.ID], tracked, isOwnedByOther)
		for relDevice, entry := range plan.skipped {
			manifest.SetEntry(lm.mapping.ID, relDevice, entry)
		}
		if ctx.Err() != nil {
			_ = manifest.Save()
			e.finishJob(job, JobCancelled, "cancelled")
			return
		}
		skippedInitial += len(plan.skipped)
		renameOps = append(renameOps, plan.renames...)
		for _, t := range plan.tasks {
			totalBytes += t.file.Size
			tasks = append(tasks, t)
		}
	}

	renamedCount, fallbackTasks := executeRenames(ctx, mountPath, renameOps, manifest, func(level, msg string) {
		e.log(level, dev.ID, fmt.Sprintf("[%s] %s", dev.Name, msg))
	})
	if ctx.Err() != nil {
		_ = manifest.Save()
		e.finishJob(job, JobCancelled, "cancelled")
		return
	}
	skippedInitial += renamedCount
	for _, ft := range fallbackTasks {
		totalBytes += ft.file.Size
		tasks = append(tasks, ft)
	}
	if renamedCount > 0 {
		e.log("info", dev.ID, fmt.Sprintf("[%s] Renamed %d moved file(s) in place", dev.Name, renamedCount))
	}

	for _, lm := range listed {
		if ctx.Err() != nil {
			_ = manifest.Save()
			e.finishJob(job, JobCancelled, "cancelled")
			return
		}
		if lm.err != nil || lm.mapping.SyncMode != config.SyncMirror {
			continue
		}
		tracked := manifest.MappingFiles(lm.mapping.ID)
		desired := desiredByMapping[lm.mapping.ID]
		for relDevice := range tracked {
			if ctx.Err() != nil {
				_ = manifest.Save()
				e.finishJob(job, JobCancelled, "cancelled")
				return
			}
			if _, keep := desired[relDevice]; keep {
				continue
			}
			if _, claimed := claimedByAny[relDevice]; claimed {
				manifest.RemoveEntry(lm.mapping.ID, relDevice)
				continue
			}
			if manifest.IsOwnedByOther(lm.mapping.ID, relDevice) {
				manifest.RemoveEntry(lm.mapping.ID, relDevice)
				continue
			}
			fullPath := filepath.Join(mountPath, filepath.FromSlash(relDevice))
			if err := os.Remove(fullPath); err == nil || os.IsNotExist(err) {
				if err == nil {
					deletedCount++
				}
				manifest.RemoveEntry(lm.mapping.ID, relDevice)
				pruneEmptyParents(filepath.Dir(fullPath), filepath.Clean(mountPath))
			}
		}
	}

	e.mu.Lock()
	job.Status = JobSyncing
	job.FilesTotal = len(tasks) + skippedInitial
	job.FilesDone = skippedInitial
	job.FilesSkipped = skippedInitial
	job.FilesDeleted = deletedCount
	job.BytesTotal = totalBytes
	e.mu.Unlock()
	e.emitProgress()

	type liveTransfer struct {
		id         string
		filename   string
		relPath    string
		bytesTotal int64
		startedAt  int64
		bytesDone  atomic.Int64
		mu         sync.Mutex
		stage      string
	}

	var activeMu sync.Mutex
	activeMap := make(map[string]*liveTransfer)
	snapshotActive := func() []ActiveTransfer {
		activeMu.Lock()
		defer activeMu.Unlock()
		if len(activeMap) == 0 {
			return nil
		}
		res := make([]ActiveTransfer, 0, len(activeMap))
		for _, lt := range activeMap {
			lt.mu.Lock()
			st := lt.stage
			lt.mu.Unlock()
			res = append(res, ActiveTransfer{
				ID:         lt.id,
				Filename:   lt.filename,
				RelPath:    lt.relPath,
				Stage:      st,
				BytesDone:  lt.bytesDone.Load(),
				BytesTotal: lt.bytesTotal,
				StartedAt:  lt.startedAt,
			})
		}
		slices.SortFunc(res, func(a, b ActiveTransfer) int {
			if a.StartedAt < b.StartedAt {
				return -1
			}
			if a.StartedAt > b.StartedAt {
				return 1
			}
			return strings.Compare(a.ID, b.ID)
		})
		return res
	}

	var bytesDoneAtomic atomic.Int64
	stopTicker := make(chan struct{})
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		start := time.Now()
		for {
			select {
			case <-stopTicker:
				return
			case <-ticker.C:
				bd := bytesDoneAtomic.Load()
				elapsed := time.Since(start).Seconds()
				var bps int64
				if elapsed > 0.1 {
					bps = int64(float64(bd) / elapsed)
				}
				snap := snapshotActive()
				e.mu.Lock()
				job.BytesDone = bd
				job.SpeedBPS = bps
				job.ActiveTransfers = snap
				e.mu.Unlock()
				e.emitProgress()
			}
		}
	}()

	workers := settings.Concurrency
	if workers < 1 {
		workers = 1
	}
	if len(tasks) > 0 && workers > len(tasks) {
		workers = len(tasks)
	}

	taskCh := make(chan syncTask, len(tasks))
	for _, t := range tasks {
		taskCh <- t
	}
	close(taskCh)

	locker := newPathLocker()
	mappingStats := make(map[string]struct {
		count int
		bytes int64
	})
	var statsMu sync.Mutex

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range taskCh {
				if ctx.Err() != nil {
					return
				}
				needsConvert := ShouldConvert(t.file, t.mapping, settings.AudioExtensions)
				initialStage := "downloading"
				if _, isLocal := t.provider.(*sources.LocalProvider); isLocal {
					if needsConvert {
						initialStage = "converting"
					} else {
						initialStage = "writing"
					}
				}
				lt := &liveTransfer{
					id:         t.mapping.ID + ":" + t.relDevice,
					filename:   t.file.Filename,
					relPath:    t.relDevice,
					bytesTotal: t.file.Size,
					startedAt:  time.Now().UnixMilli(),
					stage:      initialStage,
				}
				activeMu.Lock()
				activeMap[lt.id] = lt
				activeMu.Unlock()

				e.mu.Lock()
				job.CurrentFile = t.file.Filename
				e.mu.Unlock()

				unlock := locker.Lock(t.destPath)
				var written int64
				var transferErr error
				convSpec := ""
				if needsConvert {
					convSpec = ConvertSpec(t.mapping)
					if lp, ok := t.provider.(*sources.LocalProvider); ok {
						written, transferErr = AtomicConvertFile(
							ctx,
							settings.FFmpegPath,
							lp.LocalFilePath(t.file),
							t.destPath,
							t.mapping.ConvertFormat,
							t.mapping.ConvertBitrate,
							t.file.ModTime,
						)
						if transferErr == nil {
							lt.bytesDone.Store(t.file.Size)
							bytesDoneAtomic.Add(t.file.Size)
						}
					} else {
						rc, size, openErr := t.provider.OpenFile(ctx, t.file)
						if openErr != nil {
							transferErr = openErr
						} else {
							stageFile, stageErr := os.CreateTemp("", "audiosync-stage-*"+filepath.Ext(t.file.Filename))
							if stageErr != nil {
								_ = rc.Close()
								transferErr = stageErr
							} else {
								stagePath := stageFile.Name()
								_ = stageFile.Close()
								_, copyErr := AtomicWriteStream(ctx, stagePath, rc, size, t.file.ModTime, func(n int64) {
									lt.bytesDone.Add(n)
									bytesDoneAtomic.Add(n)
								})
								_ = rc.Close()
								if copyErr != nil {
									transferErr = copyErr
								} else {
									lt.mu.Lock()
									lt.stage = "converting"
									lt.mu.Unlock()
									written, transferErr = AtomicConvertFile(
										ctx,
										settings.FFmpegPath,
										stagePath,
										t.destPath,
										t.mapping.ConvertFormat,
										t.mapping.ConvertBitrate,
										t.file.ModTime,
									)
								}
								_ = os.Remove(stagePath)
							}
						}
					}
				} else {
					rc, size, openErr := t.provider.OpenFile(ctx, t.file)
					if openErr != nil {
						transferErr = openErr
					} else {
						written, transferErr = AtomicWriteStream(ctx, t.destPath, rc, size, t.file.ModTime, func(n int64) {
							lt.bytesDone.Add(n)
							bytesDoneAtomic.Add(n)
						})
						_ = rc.Close()
					}
				}
				unlock()

				activeMu.Lock()
				delete(activeMap, lt.id)
				activeMu.Unlock()

				if transferErr != nil {
					if ctx.Err() == nil {
						e.log("error", dev.ID, fmt.Sprintf("[%s] Failed %s: %v", dev.Name, t.relDevice, transferErr))
						e.mu.Lock()
						job.FilesFailed++
						job.FilesDone++
						e.mu.Unlock()
					}
					continue
				}

				manifest.SetEntry(t.mapping.ID, t.relDevice, SyncedFileEntry{
					SourceFileID: t.file.ID,
					Size:         written,
					SourceSize:   t.file.Size,
					ModTimeUnix:  t.file.ModTime.Unix(),
					Checksum:     t.file.Checksum,
					ConvertSpec:  convSpec,
				})

				statsMu.Lock()
				st := mappingStats[t.mapping.ID]
				st.count++
				st.bytes += written
				mappingStats[t.mapping.ID] = st
				statsMu.Unlock()

				e.mu.Lock()
				job.FilesCopied++
				job.FilesDone++
				e.mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(stopTicker)

	_ = manifest.Save()

	now := time.Now().UnixMilli()
	for _, lm := range listed {
		if lm.err != nil {
			continue
		}
		st := mappingStats[lm.mapping.ID]
		_ = e.store.RecordMappingSync(lm.mapping.ID, now, len(lm.files), st.bytes)
	}

	e.mu.Lock()
	job.BytesDone = bytesDoneAtomic.Load()
	job.CurrentFile = ""
	job.ActiveTransfers = nil
	failed := job.FilesFailed
	copied := job.FilesCopied
	skipped := job.FilesSkipped
	deleted := job.FilesDeleted
	e.mu.Unlock()

	if ctx.Err() != nil {
		e.finishJob(job, JobCancelled, "cancelled by user")
		e.log("warn", dev.ID, fmt.Sprintf("[%s] Sync cancelled", dev.Name))
		return
	}
	if failed > 0 && copied == 0 && skipped == 0 {
		e.finishJob(job, JobFailed, fmt.Sprintf("%d file(s) failed", failed))
		return
	}

	e.finishJob(job, JobCompleted, "")
	e.log("info", dev.ID, fmt.Sprintf("[%s] Sync complete: %d copied, %d skipped, %d deleted, %d failed", dev.Name, copied, skipped, deleted, failed))
}

func (e *Engine) setJobStatus(job *SyncJob, status JobStatus, errMsg string) {
	e.mu.Lock()
	job.Status = status
	job.Error = errMsg
	e.mu.Unlock()
	e.emitProgress()
}

func (e *Engine) finishJob(job *SyncJob, status JobStatus, errMsg string) {
	e.mu.Lock()
	job.Status = status
	job.Error = errMsg
	job.FinishedAt = time.Now().UnixMilli()
	e.mu.Unlock()
	e.emitProgress()
}

func (e *Engine) PreviewMapping(ctx context.Context, mappingID string) (PreviewResult, error) {
	m, ok := e.store.GetMapping(mappingID)
	if !ok {
		return PreviewResult{}, fmt.Errorf("mapping %s not found", mappingID)
	}
	src, ok := e.store.GetSource(m.SourceID)
	if !ok {
		return PreviewResult{}, fmt.Errorf("source %s not found", m.SourceID)
	}
	mountPath := e.resolveMountPath(m.DeviceID)
	if mountPath == "" {
		return PreviewResult{}, fmt.Errorf("target device is offline")
	}

	settings := e.store.Settings()
	prov, err := sources.NewProvider(src, settings.AudioExtensions)
	if err != nil {
		return PreviewResult{}, err
	}
	files, err := listFilesForMapping(ctx, prov, m)
	if err != nil {
		return PreviewResult{}, err
	}
	manifest, err := LoadDeviceManifest(e.store.Dir(), m.DeviceID)
	if err != nil {
		return PreviewResult{}, err
	}
	tracked := manifest.MappingFiles(m.ID)
	planned := assignRelPaths(files, m, settings.AudioExtensions)
	desired := make(map[string]struct{}, len(planned))
	for _, p := range planned {
		desired[p.relDevice] = struct{}{}
	}

	plan := planMappingSync(ctx, mountPath, m, prov, planned, tracked, func(rel string) bool {
		return manifest.IsOwnedByOther(m.ID, rel)
	})
	if ctx.Err() != nil {
		return PreviewResult{}, ctx.Err()
	}

	res := PreviewResult{
		MappingID: mappingID,
		SkipCount: len(plan.skipped) + len(plan.renames),
	}
	for _, t := range plan.tasks {
		_, consumed := plan.consumedOldRels[t.relDevice]
		if _, statErr := os.Stat(t.destPath); statErr == nil && !consumed {
			res.UpdateCount++
			if len(res.SamplePaths) < 8 {
				res.SamplePaths = append(res.SamplePaths, "~ "+t.relDevice)
			}
		} else {
			res.AddCount++
			if len(res.SamplePaths) < 8 {
				res.SamplePaths = append(res.SamplePaths, "+ "+t.relDevice)
			}
		}
		res.TransferSize += t.file.Size
	}

	if m.SyncMode == config.SyncMirror {
		for relDevice := range tracked {
			if _, keep := desired[relDevice]; keep {
				continue
			}
			if _, moved := plan.consumedOldRels[relDevice]; moved {
				continue
			}
			if manifest.IsOwnedByOther(m.ID, relDevice) {
				continue
			}
			res.DeleteCount++
			if len(res.SamplePaths) < 8 {
				res.SamplePaths = append(res.SamplePaths, "- "+relDevice)
			}
		}
	}
	return res, nil
}

func ShouldSkip(destPath string, rf sources.RemoteFile, entry SyncedFileEntry, convSpec string) bool {
	info, err := os.Stat(destPath)
	if err != nil || info.IsDir() {
		return false
	}
	if convSpec != "" {
		if entry.ConvertSpec != convSpec || entry.SourceFileID != rf.ID {
			return false
		}
		if entry.Size > 0 && info.Size() != entry.Size {
			return false
		}
		if rf.Size > 0 && entry.SourceSize > 0 && entry.SourceSize != rf.Size {
			return false
		}
		if rf.Checksum != "" && entry.Checksum != "" {
			return rf.Checksum == entry.Checksum
		}
		if !rf.ModTime.IsZero() {
			return absInt64(entry.ModTimeUnix-rf.ModTime.Unix()) <= 2
		}
		return true
	}

	if entry.ConvertSpec != "" {
		return false
	}
	if entry.SourceFileID != "" && rf.ID != "" && entry.SourceFileID != rf.ID {
		return false
	}
	if entry.SourceFileID != "" && entry.SourceFileID == rf.ID {
		if entry.Size > 0 && info.Size() != entry.Size {
			return false
		}
		prevSourceSize := entry.SourceSize
		if prevSourceSize == 0 {
			prevSourceSize = entry.Size
		}
		if rf.Size > 0 && prevSourceSize > 0 && prevSourceSize != rf.Size {
			return false
		}
		if rf.Checksum != "" && entry.Checksum != "" {
			return rf.Checksum == entry.Checksum
		}
		if !rf.ModTime.IsZero() {
			return absInt64(entry.ModTimeUnix-rf.ModTime.Unix()) <= 2
		}
		return true
	}
	if rf.Size > 0 && info.Size() != rf.Size {
		return false
	}
	if rf.Size > 0 && !rf.ModTime.IsZero() {
		diff := info.ModTime().Sub(rf.ModTime)
		if diff < 0 {
			diff = -diff
		}
		if diff <= 2*time.Second {
			return true
		}
	}
	return false
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

type renameOp struct {
	mapping     config.SyncMapping
	provider    sources.Provider
	file        sources.RemoteFile
	oldRel      string
	newRel      string
	oldFullPath string
	newFullPath string
	entry       SyncedFileEntry
	convSpec    string
}

type mappingPlan struct {
	skipped         map[string]SyncedFileEntry
	renames         []renameOp
	tasks           []syncTask
	consumedOldRels map[string]struct{}
}

func planMappingSync(
	ctx context.Context,
	mountPath string,
	m config.SyncMapping,
	prov sources.Provider,
	planned []plannedFile,
	tracked map[string]SyncedFileEntry,
	isOwnedByOther func(rel string) bool,
) mappingPlan {
	plan := mappingPlan{
		skipped:         make(map[string]SyncedFileEntry),
		consumedOldRels: make(map[string]struct{}),
	}

	retainedInPlace := make(map[string]struct{})
	var pending []plannedFile

	for _, p := range planned {
		if ctx.Err() != nil {
			return plan
		}
		rf := p.file
		relDevice := p.relDevice
		destPath := filepath.Join(mountPath, filepath.FromSlash(relDevice))
		convSpec := ""
		if p.convert {
			convSpec = ConvertSpec(m)
		}
		if ShouldSkip(destPath, rf, tracked[relDevice], convSpec) {
			retainedInPlace[relDevice] = struct{}{}
			plan.skipped[relDevice] = SyncedFileEntry{
				SourceFileID: rf.ID,
				Size:         tracked[relDevice].Size,
				SourceSize:   rf.Size,
				ModTimeUnix:  rf.ModTime.Unix(),
				Checksum:     rf.Checksum,
				ConvertSpec:  convSpec,
			}
			continue
		}
		pending = append(pending, p)
	}

	candidatesByID := make(map[string][]string)
	for oldRel, entry := range tracked {
		if entry.SourceFileID == "" {
			continue
		}
		if _, retained := retainedInPlace[oldRel]; retained {
			continue
		}
		if isOwnedByOther != nil && isOwnedByOther(oldRel) {
			continue
		}
		candidatesByID[entry.SourceFileID] = append(candidatesByID[entry.SourceFileID], oldRel)
	}
	for id := range candidatesByID {
		slices.Sort(candidatesByID[id])
	}

	for _, p := range pending {
		if ctx.Err() != nil {
			return plan
		}
		rf := p.file
		destPath := filepath.Join(mountPath, filepath.FromSlash(p.relDevice))
		convSpec := ""
		if p.convert {
			convSpec = ConvertSpec(m)
		}

		matched := false
		if rf.ID != "" {
			for _, oldRel := range candidatesByID[rf.ID] {
				if oldRel == p.relDevice {
					continue
				}
				if _, used := plan.consumedOldRels[oldRel]; used {
					continue
				}
				oldFullPath := filepath.Join(mountPath, filepath.FromSlash(oldRel))
				if ShouldSkip(oldFullPath, rf, tracked[oldRel], convSpec) {
					plan.consumedOldRels[oldRel] = struct{}{}
					plan.renames = append(plan.renames, renameOp{
						mapping:     m,
						provider:    prov,
						file:        rf,
						oldRel:      oldRel,
						newRel:      p.relDevice,
						oldFullPath: oldFullPath,
						newFullPath: destPath,
						entry:       tracked[oldRel],
						convSpec:    convSpec,
					})
					matched = true
					break
				}
			}
		}
		if !matched {
			plan.tasks = append(plan.tasks, syncTask{
				mapping:   m,
				provider:  prov,
				file:      rf,
				relDevice: p.relDevice,
				destPath:  destPath,
			})
		}
	}

	return plan
}

func executeRenames(
	ctx context.Context,
	mountPath string,
	ops []renameOp,
	manifest *DeviceManifest,
	logFn func(level, msg string),
) (int, []syncTask) {
	if len(ops) == 0 || ctx.Err() != nil {
		return 0, nil
	}

	type stagedOp struct {
		op        renameOp
		stagePath string
	}

	staged := make([]stagedOp, 0, len(ops))
	var fallback []syncTask

	toTask := func(op renameOp) syncTask {
		return syncTask{
			mapping:   op.mapping,
			provider:  op.provider,
			file:      op.file,
			relDevice: op.newRel,
			destPath:  op.newFullPath,
		}
	}

	for _, op := range ops {
		if ctx.Err() != nil {
			break
		}
		destDir := filepath.Dir(op.newFullPath)
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			if logFn != nil {
				logFn("warn", fmt.Sprintf("Rename mkdir failed for %s -> %s: %v; redownloading", op.oldRel, op.newRel, err))
			}
			fallback = append(fallback, toTask(op))
			continue
		}
		stageName := "." + filepath.Base(op.newFullPath) + "." + uuid.NewString()[:8] + TempSuffix
		stagePath := filepath.Join(destDir, stageName)
		if err := os.Rename(op.oldFullPath, stagePath); err != nil {
			if logFn != nil {
				logFn("warn", fmt.Sprintf("Rename stage failed for %s -> %s: %v; redownloading", op.oldRel, op.newRel, err))
			}
			fallback = append(fallback, toTask(op))
			continue
		}
		staged = append(staged, stagedOp{op: op, stagePath: stagePath})
	}

	succeeded := make([]renameOp, 0, len(staged))
	for _, st := range staged {
		if err := atomicReplace(st.stagePath, st.op.newFullPath); err != nil {
			if rErr := os.Rename(st.stagePath, st.op.oldFullPath); rErr != nil {
				_ = os.Remove(st.stagePath)
			}
			if logFn != nil {
				logFn("warn", fmt.Sprintf("Rename commit failed for %s -> %s: %v; redownloading", st.op.oldRel, st.op.newRel, err))
			}
			fallback = append(fallback, toTask(st.op))
			continue
		}
		succeeded = append(succeeded, st.op)
	}

	for _, op := range succeeded {
		manifest.RemoveEntry(op.mapping.ID, op.oldRel)
	}
	for _, op := range succeeded {
		manifest.SetEntry(op.mapping.ID, op.newRel, SyncedFileEntry{
			SourceFileID: op.file.ID,
			Size:         op.entry.Size,
			SourceSize:   op.file.Size,
			ModTimeUnix:  op.file.ModTime.Unix(),
			Checksum:     op.file.Checksum,
			ConvertSpec:  op.convSpec,
		})
	}

	stopRoot := filepath.Clean(mountPath)
	for _, op := range succeeded {
		pruneEmptyParents(filepath.Dir(op.oldFullPath), stopRoot)
	}

	return len(succeeded), fallback
}

type plannedFile struct {
	file      sources.RemoteFile
	relDevice string
	convert   bool
}

func listFilesForMapping(ctx context.Context, prov sources.Provider, m config.SyncMapping) ([]sources.RemoteFile, error) {
	if m.FilterType == config.FilterPlaylists && len(m.FilterValues) > 0 {
		if plLister, ok := prov.(sources.PlaylistFilesLister); ok {
			var combined []sources.RemoteFile
			for _, pid := range m.FilterValues {
				plFiles, _, err := plLister.ListPlaylistFiles(ctx, pid)
				if err != nil {
					return nil, err
				}
				combined = append(combined, plFiles...)
			}
			return combined, nil
		}
	}

	files, err := prov.ListFiles(ctx)
	if err != nil {
		return nil, err
	}
	if len(m.FilterValues) == 0 || m.FilterType == "" || m.FilterType == config.FilterAll {
		return files, nil
	}

	selected := make(map[string]struct{}, len(m.FilterValues))
	for _, v := range m.FilterValues {
		selected[strings.ToLower(strings.TrimSpace(v))] = struct{}{}
	}

	filtered := make([]sources.RemoteFile, 0, len(files))
	for _, f := range files {
		switch m.FilterType {
		case config.FilterArtists:
			art := strings.ToLower(strings.TrimSpace(f.Artist))
			if art == "" {
				art = "unknown artist"
			}
			if _, ok := selected[art]; ok {
				filtered = append(filtered, f)
			}
		case config.FilterAlbums:
			alb := strings.ToLower(strings.TrimSpace(f.Album))
			if alb == "" {
				alb = "unknown album"
			}
			if _, ok := selected[alb]; ok {
				filtered = append(filtered, f)
			}
		case config.FilterPlaylists:
			pl := strings.ToLower(strings.TrimSpace(f.PlaylistName))
			if _, ok := selected[pl]; ok {
				filtered = append(filtered, f)
			}
		default:
			filtered = append(filtered, f)
		}
	}
	return filtered, nil
}

func assignRelPaths(files []sources.RemoteFile, m config.SyncMapping, audioExts []string) []plannedFile {
	sorted := slices.Clone(files)
	sources.SortRemoteFiles(sorted)

	groupSeq := make(map[string]int)
	out := make([]plannedFile, 0, len(sorted))
	for _, rf := range sorted {
		groupKey := ""
		switch m.FolderStructure {
		case config.StructureAlbumTrack, config.StructureArtistAlbum:
			groupKey = strings.ToLower(strings.TrimSpace(rf.Album))
		case config.StructurePlaylistTrack:
			groupKey = strings.ToLower(strings.TrimSpace(rf.PlaylistName))
		}
		groupSeq[groupKey]++
		seq := groupSeq[groupKey]

		relWithin := sources.BuildRelPathWithIndex(rf, m.FolderStructure, seq)
		conv := ShouldConvert(rf, m, audioExts)
		if conv {
			relWithin = SwapExtension(relWithin, string(m.ConvertFormat))
		}
		relDevice := relWithin
		if m.TargetSubDir != "" {
			relDevice = path.Join(m.TargetSubDir, relWithin)
		}
		relDevice = path.Clean(relDevice)
		out = append(out, plannedFile{file: rf, relDevice: relDevice, convert: conv})
	}
	return out
}

func pruneEmptyParents(dir, stopRoot string) {
	dir = filepath.Clean(dir)
	stopRoot = filepath.Clean(stopRoot)
	for dir != stopRoot && strings.HasPrefix(dir, stopRoot) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}
