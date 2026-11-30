package sources

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"cymatic-sync/internal/config"
)

type LocalProvider struct {
	cfg       config.LocalConfig
	audioExts []string
}

func NewLocalProvider(cfg config.LocalConfig, audioExts []string) *LocalProvider {
	return &LocalProvider{cfg: cfg, audioExts: audioExts}
}

func (p *LocalProvider) TestConnection(ctx context.Context) (ConnectionInfo, error) {
	if strings.TrimSpace(p.cfg.Path) == "" {
		return ConnectionInfo{OK: false, Message: "Directory path is required"}, nil
	}
	info, err := os.Stat(p.cfg.Path)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	if !info.IsDir() {
		return ConnectionInfo{OK: false, Message: "Path is not a directory"}, nil
	}
	files, err := p.ListFiles(ctx)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	return ConnectionInfo{
		OK:         true,
		Message:    fmt.Sprintf("Ready (%d tracks)", len(files)),
		ServerInfo: p.cfg.Path,
		TrackCount: len(files),
	}, nil
}

func (p *LocalProvider) ListFiles(ctx context.Context) ([]RemoteFile, error) {
	root := filepath.Clean(p.cfg.Path)
	var files []RemoteFile

	err := filepath.WalkDir(root, func(fullPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if fullPath != root && !p.cfg.Recursive {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if p.cfg.AudioOnly {
			if !IsAudioExt(ext, p.audioExts) && !(p.cfg.IncludeSidecars && IsSidecarExt(ext)) {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, fullPath)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		artist, album, title, trackNum := InferMetadataFromPath(relSlash)
		files = append(files, RemoteFile{
			ID:          relSlash,
			RelPath:     relSlash,
			Filename:    d.Name(),
			Size:        info.Size(),
			ModTime:     info.ModTime(),
			Title:       title,
			Artist:      artist,
			Album:       album,
			TrackNumber: trackNum,
			Format:      strings.TrimPrefix(ext, "."),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func (p *LocalProvider) LocalFilePath(file RemoteFile) string {
	return filepath.Join(p.cfg.Path, filepath.FromSlash(file.ID))
}

func (p *LocalProvider) OpenFile(_ context.Context, file RemoteFile) (io.ReadCloser, int64, error) {
	fullPath := p.LocalFilePath(file)
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	return f, info.Size(), nil
}
