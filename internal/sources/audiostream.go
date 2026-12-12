package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cymatic-sync/internal/config"
)

type AudioStreamProvider struct {
	cfg       config.AudioStreamConfig
	client    *http.Client
	mu        sync.Mutex
	sessionID string
}

func NewAudioStreamProvider(cfg config.AudioStreamConfig) *AudioStreamProvider {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	return &AudioStreamProvider{
		cfg:    cfg,
		client: SharedHTTPClient(),
	}
}

type asLoginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type asLoginResp struct {
	SessionID string `json:"sessionId"`
	Error     string `json:"error"`
	Message   string `json:"message"`
}

type asAudioMetadata struct {
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	AlbumArtist string `json:"albumArtist"`
	Album       string `json:"album"`
	TrackNumber int    `json:"trackNumber"`
	DiscNumber  int    `json:"discNumber"`
	Format      string `json:"format"`
}

type asAudioFile struct {
	ID         string           `json:"id"`
	Filename   string           `json:"filename"`
	Size       int64            `json:"size"`
	UpdatedAt  string           `json:"updatedAt"`
	UploadedAt string           `json:"uploadedAt"`
	Metadata   *asAudioMetadata `json:"metadata"`
}

type asAudioListResp struct {
	Files   []asAudioFile `json:"files"`
	Count   int           `json:"count"`
	Page    int           `json:"page"`
	HasNext bool          `json:"hasNext"`
}

type asPlaylistsResp struct {
	Playlists []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ItemCount int    `json:"itemCount"`
	} `json:"playlists"`
}

type asPlaylistDetailResp struct {
	Playlist struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Items []struct {
			ID    string      `json:"id"`
			Audio asAudioFile `json:"audio"`
		} `json:"items"`
	} `json:"playlist"`
}

func (p *AudioStreamProvider) login(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.loginLocked(ctx)
}

func (p *AudioStreamProvider) loginLocked(ctx context.Context) (string, error) {
	payload, _ := json.Marshal(asLoginReq{
		Username: p.cfg.Username,
		Password: p.cfg.Password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/auth/login", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var out asLoginResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("audiostream login decode: %w", err)
	}
	if resp.StatusCode >= 400 || out.SessionID == "" {
		msg := out.Error
		if msg == "" {
			msg = out.Message
		}
		if msg == "" {
			msg = resp.Status
		}
		return "", fmt.Errorf("audiostream login failed: %s", msg)
	}
	p.sessionID = out.SessionID
	return p.sessionID, nil
}

func (p *AudioStreamProvider) ensureSession(ctx context.Context) (string, error) {
	p.mu.Lock()
	sid := p.sessionID
	p.mu.Unlock()
	if sid != "" {
		return sid, nil
	}
	return p.login(ctx)
}

func (p *AudioStreamProvider) doAuthed(ctx context.Context, method, fullURL string) (*http.Response, error) {
	sid, err := p.ensureSession(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+sid)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		sid, err = p.login(ctx)
		if err != nil {
			return nil, err
		}
		req2, err := http.NewRequestWithContext(ctx, method, fullURL, nil)
		if err != nil {
			return nil, err
		}
		req2.Header.Set("Authorization", "Bearer "+sid)
		return p.client.Do(req2)
	}
	return resp, nil
}

func (p *AudioStreamProvider) TestConnection(ctx context.Context) (ConnectionInfo, error) {
	if _, err := p.login(ctx); err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	resp, err := p.doAuthed(ctx, http.MethodGet, p.cfg.BaseURL+"/audio/?page=1&limit=1")
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return ConnectionInfo{OK: false, Message: fmt.Sprintf("HTTP %d", resp.StatusCode)}, nil
	}
	var list asAudioListResp
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	return ConnectionInfo{
		OK:         true,
		Message:    fmt.Sprintf("Connected (%d tracks)", list.Count),
		ServerInfo: p.cfg.BaseURL,
		TrackCount: list.Count,
	}, nil
}

func (p *AudioStreamProvider) ListPlaylists(ctx context.Context) ([]PlaylistOption, error) {
	resp, err := p.doAuthed(ctx, http.MethodGet, p.cfg.BaseURL+"/playlist/")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("audiostream playlists HTTP %d", resp.StatusCode)
	}
	var out asPlaylistsResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	opts := make([]PlaylistOption, 0, len(out.Playlists))
	for _, pl := range out.Playlists {
		opts = append(opts, PlaylistOption{
			ID:    pl.ID,
			Name:  pl.Name,
			Count: pl.ItemCount,
		})
	}
	return opts, nil
}

func (p *AudioStreamProvider) ListPlaylistFiles(ctx context.Context, playlistID string) ([]RemoteFile, string, error) {
	u := fmt.Sprintf("%s/playlist/%s", p.cfg.BaseURL, url.PathEscape(playlistID))
	resp, err := p.doAuthed(ctx, http.MethodGet, u)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("audiostream playlist HTTP %d", resp.StatusCode)
	}
	var detail asPlaylistDetailResp
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		return nil, "", err
	}
	files := make([]RemoteFile, 0, len(detail.Playlist.Items))
	for idx, item := range detail.Playlist.Items {
		rf := asFileToRemote(item.Audio)
		rf.PlaylistName = detail.Playlist.Name
		rf.PlaylistIndex = idx + 1
		files = append(files, rf)
	}
	return files, detail.Playlist.Name, nil
}

func (p *AudioStreamProvider) ListFiles(ctx context.Context) ([]RemoteFile, error) {
	if p.cfg.PlaylistID != "" {
		files, _, err := p.ListPlaylistFiles(ctx, p.cfg.PlaylistID)
		return files, err
	}

	var all []RemoteFile
	page := 1
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		u := fmt.Sprintf("%s/audio/?page=%d&limit=100&sortBy=uploadedAt&sortOrder=desc", p.cfg.BaseURL, page)
		resp, err := p.doAuthed(ctx, http.MethodGet, u)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 400 {
			resp.Body.Close()
			return nil, fmt.Errorf("audiostream list HTTP %d", resp.StatusCode)
		}
		var list asAudioListResp
		err = json.NewDecoder(resp.Body).Decode(&list)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, f := range list.Files {
			all = append(all, asFileToRemote(f))
		}
		if !list.HasNext || len(list.Files) == 0 {
			break
		}
		if page > 1 && list.Page > 0 && list.Page < page {
			break
		}
		page++
	}
	return all, nil
}

func asFileToRemote(f asAudioFile) RemoteFile {
	ext := filepath.Ext(f.Filename)
	var title, artist, album, format string
	var trackNo, discNo int
	if f.Metadata != nil {
		title = f.Metadata.Title
		artist = f.Metadata.AlbumArtist
		if artist == "" {
			artist = f.Metadata.Artist
		}
		album = f.Metadata.Album
		trackNo = f.Metadata.TrackNumber
		discNo = f.Metadata.DiscNumber
		format = f.Metadata.Format
	}
	if ext == "" && format != "" {
		ext = "." + strings.ToLower(format)
	}
	displayName := f.Filename
	if title != "" {
		if artist != "" {
			displayName = fmt.Sprintf("%s - %s%s", SanitizePathSegment(artist), SanitizePathSegment(title), ext)
		} else {
			displayName = SanitizePathSegment(title) + ext
		}
	}
	relPath := displayName
	if artist != "" && album != "" {
		relPath = path.Join(SanitizePathSegment(artist), SanitizePathSegment(album), displayName)
	}
	modTime := parseAudioStreamTime(f.UpdatedAt, f.UploadedAt)
	checksum := fmt.Sprintf("%s:%s:%d", f.ID, f.UpdatedAt, f.Size)

	return RemoteFile{
		ID:          f.ID,
		RelPath:     relPath,
		Filename:    displayName,
		Size:        f.Size,
		ModTime:     modTime,
		Checksum:    checksum,
		Title:       title,
		Artist:      artist,
		Album:       album,
		TrackNumber: trackNo,
		DiscNumber:  discNo,
		Format:      strings.TrimPrefix(ext, "."),
	}
}

func parseAudioStreamTime(candidates ...string) time.Time {
	for _, s := range candidates {
		if s == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (p *AudioStreamProvider) OpenFile(ctx context.Context, file RemoteFile) (io.ReadCloser, int64, error) {
	u := fmt.Sprintf("%s/audio/%s/stream", p.cfg.BaseURL, url.PathEscape(file.ID))
	resp, err := p.doAuthed(ctx, http.MethodGet, u)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, 0, fmt.Errorf("audiostream stream HTTP %d", resp.StatusCode)
	}
	size := resp.ContentLength
	if size <= 0 {
		size = file.Size
	}
	return resp.Body, size, nil
}
