package syncer

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"cymatic-sync/internal/config"
	"cymatic-sync/internal/sources"
)

type FFmpegStatus struct {
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
}

func DetectFFmpeg(customPath string) FFmpegStatus {
	bin := strings.TrimSpace(customPath)
	if bin == "" {
		found, err := exec.LookPath("ffmpeg")
		if err != nil {
			return FFmpegStatus{Available: false}
		}
		bin = found
	} else {
		if _, err := os.Stat(bin); err != nil {
			return FFmpegStatus{Available: false, Path: bin}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-version")
	HideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return FFmpegStatus{Available: false, Path: bin}
	}
	firstLine := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	return FFmpegStatus{
		Available: true,
		Path:      bin,
		Version:   firstLine,
	}
}

func ShouldConvert(rf sources.RemoteFile, m config.SyncMapping, audioExts []string) bool {
	if m.ConvertFormat == config.ConvertNone {
		return false
	}
	ext := strings.ToLower(filepath.Ext(rf.Filename))
	if ext == "" && rf.Format != "" {
		ext = "." + strings.ToLower(strings.TrimPrefix(rf.Format, "."))
	}
	if !sources.IsAudioExt(ext, audioExts) {
		return false
	}
	if m.ConvertSkipMatching && strings.TrimPrefix(ext, ".") == string(m.ConvertFormat) {
		return false
	}
	return true
}

func ConvertSpec(m config.SyncMapping) string {
	if m.ConvertFormat == config.ConvertNone {
		return ""
	}
	kbps := effectiveBitrate(m.ConvertFormat, m.ConvertBitrate)
	if kbps > 0 {
		return fmt.Sprintf("%s:%d", m.ConvertFormat, kbps)
	}
	return string(m.ConvertFormat)
}

func effectiveBitrate(format config.AudioConvertFormat, bitrate int) int {
	switch format {
	case config.ConvertFLAC, config.ConvertWAV, config.ConvertNone:
		return 0
	case config.ConvertOpus, config.ConvertOGG:
		if bitrate > 0 {
			return bitrate
		}
		return 192
	default:
		if bitrate > 0 {
			return bitrate
		}
		return 320
	}
}

func SwapExtension(relPath string, newExt string) string {
	newExt = "." + strings.TrimPrefix(strings.ToLower(newExt), ".")
	oldExt := filepath.Ext(relPath)
	if oldExt == "" {
		return relPath + newExt
	}
	return strings.TrimSuffix(relPath, oldExt) + newExt
}

func isOggContainer(path string) bool {
	if f, err := os.Open(path); err == nil {
		var hdr [4]byte
		n, _ := f.Read(hdr[:])
		_ = f.Close()
		if n == 4 && string(hdr[:]) == "OggS" {
			return true
		}
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".opus", ".ogg", ".oga", ".spx":
		return true
	default:
		return false
	}
}

func AtomicConvertFile(
	ctx context.Context,
	ffmpegPath string,
	srcPath string,
	destPath string,
	format config.AudioConvertFormat,
	bitrate int,
	modTime time.Time,
) (int64, error) {
	bin := strings.TrimSpace(ffmpegPath)
	if bin == "" {
		found, err := exec.LookPath("ffmpeg")
		if err != nil {
			return 0, fmt.Errorf("ffmpeg not found in PATH")
		}
		bin = found
	}

	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}

	ext := "." + string(format)
	tmp, err := os.CreateTemp(dir, ".conv.*.syncpixel"+ext)
	if err != nil {
		return 0, err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	kbps := effectiveBitrate(format, bitrate)
	oggSrc := isOggContainer(srcPath)
	runFFmpeg := func(includeVideo bool) error {
		args := []string{
			"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
			"-i", srcPath,
			"-map", "0:a:0",
		}
		if oggSrc {
			args = append(args, "-map_metadata", "0:s:a:0")
		}
		args = append(args, "-map_metadata", "0")
		if includeVideo && format == config.ConvertMP3 {
			args = append(args, "-map", "0:v:0?", "-c:v", "copy")
		} else {
			args = append(args, "-vn")
		}
		switch format {
		case config.ConvertMP3:
			args = append(args, "-c:a", "libmp3lame", "-b:a", fmt.Sprintf("%dk", kbps), "-id3v2_version", "3")
		case config.ConvertOpus:
			args = append(args, "-c:a", "libopus", "-b:a", fmt.Sprintf("%dk", kbps))
		case config.ConvertAAC:
			args = append(args, "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", kbps), "-movflags", "+faststart")
		case config.ConvertOGG:
			args = append(args, "-c:a", "libvorbis", "-b:a", fmt.Sprintf("%dk", kbps))
		case config.ConvertFLAC:
			args = append(args, "-c:a", "flac")
		case config.ConvertWAV:
			args = append(args, "-c:a", "pcm_s16le")
		default:
			return fmt.Errorf("unsupported convert format: %s", format)
		}
		args = append(args, tmpPath)

		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, bin, args...)
		HideCommandWindow(cmd)
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("ffmpeg: %s", msg)
			}
			return err
		}
		return nil
	}

	if err := runFFmpeg(format == config.ConvertMP3); err != nil {
		if format == config.ConvertMP3 && ctx.Err() == nil {
			if err2 := runFFmpeg(false); err2 != nil {
				return 0, err2
			}
		} else {
			return 0, err
		}
	}

	f, err := os.OpenFile(tmpPath, os.O_RDONLY, 0)
	if err != nil {
		return 0, err
	}
	info, statErr := f.Stat()
	_ = f.Sync()
	_ = f.Close()
	if statErr != nil {
		return 0, statErr
	}
	if info.Size() == 0 {
		return 0, fmt.Errorf("ffmpeg produced empty output")
	}

	if !modTime.IsZero() {
		_ = os.Chtimes(tmpPath, modTime, modTime)
	}
	if err := atomicReplace(tmpPath, destPath); err != nil {
		return 0, err
	}
	cleanup = false
	return info.Size(), nil
}
