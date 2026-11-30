package sources

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net"
	"path"
	"path/filepath"
	"strings"
	"time"

	"cymatic-sync/internal/config"
	"github.com/hirochachacha/go-smb2"
)

type SMBProvider struct {
	cfg       config.SMBConfig
	audioExts []string
}

func NewSMBProvider(cfg config.SMBConfig, audioExts []string) *SMBProvider {
	if cfg.Port <= 0 {
		cfg.Port = 445
	}
	cfg.SubPath = strings.Trim(strings.ReplaceAll(cfg.SubPath, "\\", "/"), "/")
	return &SMBProvider{cfg: cfg, audioExts: audioExts}
}

func (p *SMBProvider) dialAndMount(ctx context.Context) (*smb2.Session, *smb2.Share, error) {
	addr := net.JoinHostPort(strings.TrimSpace(p.cfg.Host), fmt.Sprintf("%d", p.cfg.Port))
	d := net.Dialer{Timeout: 12 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	dialer := &smb2.Dialer{
		Initiator: &smb2.NTLMInitiator{
			User:     p.cfg.Username,
			Password: p.cfg.Password,
			Domain:   p.cfg.Domain,
		},
	}
	sess, err := dialer.DialContext(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	share, err := sess.Mount(p.cfg.Share)
	if err != nil {
		_ = sess.Logoff()
		return nil, nil, err
	}
	return sess, share, nil
}

func (p *SMBProvider) TestConnection(ctx context.Context) (ConnectionInfo, error) {
	sess, share, err := p.dialAndMount(ctx)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	defer sess.Logoff()
	defer share.Umount()

	target := "."
	if p.cfg.SubPath != "" {
		target = p.cfg.SubPath
	}
	info, err := share.Stat(target)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	if !info.IsDir() {
		return ConnectionInfo{OK: false, Message: "SMB subPath is not a directory"}, nil
	}
	return ConnectionInfo{
		OK:         true,
		Message:    fmt.Sprintf("Connected to \\\\%s\\%s", p.cfg.Host, p.cfg.Share),
		ServerInfo: fmt.Sprintf("%s:%d/%s", p.cfg.Host, p.cfg.Port, p.cfg.Share),
	}, nil
}

func (p *SMBProvider) ListFiles(ctx context.Context) ([]RemoteFile, error) {
	sess, share, err := p.dialAndMount(ctx)
	if err != nil {
		return nil, err
	}
	defer sess.Logoff()
	defer share.Umount()

	fsys := share.DirFS(".")
	walkRoot := "."
	if p.cfg.SubPath != "" {
		walkRoot = p.cfg.SubPath
	}

	var files []RemoteFile
	err = fs.WalkDir(fsys, walkRoot, func(entryPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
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
		rel := entryPath
		if p.cfg.SubPath != "" {
			rel = strings.TrimPrefix(entryPath, p.cfg.SubPath+"/")
		}
		rel = strings.TrimPrefix(rel, "./")
		artist, album, title, trackNum := InferMetadataFromPath(rel)
		files = append(files, RemoteFile{
			ID:          entryPath,
			RelPath:     rel,
			Filename:    path.Base(rel),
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

type smbReadCloser struct {
	file  *smb2.File
	share *smb2.Share
	sess  *smb2.Session
}

func (s *smbReadCloser) Read(b []byte) (int, error) {
	return s.file.Read(b)
}

func (s *smbReadCloser) Close() error {
	err1 := s.file.Close()
	err2 := s.share.Umount()
	err3 := s.sess.Logoff()
	if err1 != nil {
		return err1
	}
	if err2 != nil {
		return err2
	}
	return err3
}

func (p *SMBProvider) OpenFile(ctx context.Context, file RemoteFile) (io.ReadCloser, int64, error) {
	sess, share, err := p.dialAndMount(ctx)
	if err != nil {
		return nil, 0, err
	}
	f, err := share.Open(file.ID)
	if err != nil {
		_ = share.Umount()
		_ = sess.Logoff()
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		_ = share.Umount()
		_ = sess.Logoff()
		return nil, 0, err
	}
	return &smbReadCloser{file: f, share: share, sess: sess}, info.Size(), nil
}
