package sources

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../contracts/audiostream/v1/openapi.json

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

	"audiosync/internal/config"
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

type asTimestamp interface {
	MarshalJSON() ([]byte, error)
}

func parseContractTime(candidates ...asTimestamp) (string, time.Time) {
	var firstRaw string
	for _, c := range candidates {
		if c == nil {
			continue
		}
		rawBytes, err := c.MarshalJSON()
		if err != nil {
			continue
		}
		var s string
		if err := json.Unmarshal(rawBytes, &s); err != nil || s == "" {
			continue
		}
		if firstRaw == "" {
			firstRaw = s
		}
		if t := parseAudioStreamTime(s); !t.IsZero() {
			return s, t
		}
	}
	return firstRaw, time.Time{}
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefInt(p *float32) int {
	if p == nil {
		return 0
	}
	return int(*p)
}

func (p *AudioStreamProvider) CheckCompatibility(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.BaseURL+"/health", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("X-API-Version", "v1")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var body struct {
		Status            string   `json:"status"`
		APIVersion        string   `json:"apiVersion"`
		ContractVersion   string   `json:"contractVersion"`
		SupportedVersions []string `json:"supportedVersions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil
	}

	apiVersion := body.APIVersion
	if apiVersion == "" {
		apiVersion = resp.Header.Get("X-API-Version")
	}

	hasV1 := apiVersion == "v1"
	for _, v := range body.SupportedVersions {
		if v == "v1" {
			hasV1 = true
			break
		}
	}
	if hasV1 {
		return nil
	}
	if len(body.SupportedVersions) > 0 {
		return fmt.Errorf("AudioSync (API v1) is incompatible with server (supports %s) — update AudioSync", strings.Join(body.SupportedVersions, ", "))
	}
	if body.Status == "ok" {
		return fmt.Errorf("AudioStream server is outdated (API v1 required) — update the server")
	}
	return nil
}

func (p *AudioStreamProvider) login(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.loginLocked(ctx)
}

func (p *AudioStreamProvider) loginLocked(ctx context.Context) (string, error) {
	payload, _ := json.Marshal(LoginRequest{
		Username: p.cfg.Username,
		Password: p.cfg.Password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/v1/auth/login", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Version", "v1")
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("audiostream login read: %w", err)
	}
	if resp.StatusCode >= 400 {
		if resp.StatusCode == http.StatusNotFound {
			if compatErr := p.CheckCompatibility(ctx); compatErr != nil {
				return "", compatErr
			}
		}
		var errResp ErrorResponse
		_ = json.Unmarshal(bodyBytes, &errResp)
		msg := errResp.Error
		if msg == "" {
			msg = derefString(errResp.Message)
		}
		if msg == "" {
			msg = resp.Status
		}
		return "", fmt.Errorf("audiostream login failed: %s", msg)
	}

	var out AuthResponse
	if err := json.Unmarshal(bodyBytes, &out); err != nil {
		return "", fmt.Errorf("audiostream login decode: %w", err)
	}
	if out.SessionId == "" {
		return "", fmt.Errorf("audiostream login failed: empty sessionId")
	}
	p.sessionID = out.SessionId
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
	req.Header.Set("X-API-Version", "v1")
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
		req2.Header.Set("X-API-Version", "v1")
		return p.client.Do(req2)
	}
	return resp, nil
}

func (p *AudioStreamProvider) TestConnection(ctx context.Context) (ConnectionInfo, error) {
	if err := p.CheckCompatibility(ctx); err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	if _, err := p.login(ctx); err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	resp, err := p.doAuthed(ctx, http.MethodGet, p.cfg.BaseURL+"/v1/audio/?page=1&limit=1")
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return ConnectionInfo{OK: false, Message: fmt.Sprintf("HTTP %d", resp.StatusCode)}, nil
	}
	var list AudioListResponse
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	return ConnectionInfo{
		OK:         true,
		Message:    fmt.Sprintf("Connected (%d tracks)", int(list.Count)),
		ServerInfo: p.cfg.BaseURL,
		TrackCount: int(list.Count),
	}, nil
}

func (p *AudioStreamProvider) ListPlaylists(ctx context.Context) ([]PlaylistOption, error) {
	resp, err := p.doAuthed(ctx, http.MethodGet, p.cfg.BaseURL+"/v1/playlist/")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("audiostream playlists HTTP %d", resp.StatusCode)
	}
	var out PlaylistListResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	opts := make([]PlaylistOption, 0, len(out.Playlists))
	for _, pl := range out.Playlists {
		opts = append(opts, PlaylistOption{
			ID:    pl.Id,
			Name:  pl.Name,
			Count: derefInt(pl.ItemCount),
		})
	}
	return opts, nil
}

func (p *AudioStreamProvider) ListPlaylistFiles(ctx context.Context, playlistID string) ([]RemoteFile, string, error) {
	u := fmt.Sprintf("%s/v1/playlist/%s", p.cfg.BaseURL, url.PathEscape(playlistID))
	resp, err := p.doAuthed(ctx, http.MethodGet, u)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("audiostream playlist HTTP %d", resp.StatusCode)
	}
	var detail PlaylistDetailResponse
	if err := json.NewDecoder(resp.Body).Decode(&detail); err != nil {
		return nil, "", err
	}
	files := make([]RemoteFile, 0, len(detail.Playlist.Items))
	for idx, item := range detail.Playlist.Items {
		var title, artist, album, format string
		if item.Audio.Metadata != nil {
			title = derefString(item.Audio.Metadata.Title)
			artist = derefString(item.Audio.Metadata.Artist)
			album = derefString(item.Audio.Metadata.Album)
			format = derefString(item.Audio.Metadata.Format)
		}
		updatedStr, modTime := parseContractTime(&item.Audio.UploadedAt)
		rf := buildAudioStreamRemoteFile(
			item.Audio.Id,
			item.Audio.Filename,
			int64(item.Audio.Size),
			updatedStr,
			modTime,
			title,
			artist,
			album,
			format,
			0,
			0,
		)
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
		u := fmt.Sprintf("%s/v1/audio/?page=%d&limit=100&sortBy=uploadedAt&sortOrder=desc", p.cfg.BaseURL, page)
		resp, err := p.doAuthed(ctx, http.MethodGet, u)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 400 {
			resp.Body.Close()
			return nil, fmt.Errorf("audiostream list HTTP %d", resp.StatusCode)
		}
		var list AudioListResponse
		err = json.NewDecoder(resp.Body).Decode(&list)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, f := range list.Files {
			var title, artist, album, format string
			var trackNo, discNo int
			if f.Metadata != nil {
				title = derefString(f.Metadata.Title)
				artist = derefString(f.Metadata.AlbumArtist)
				if artist == "" {
					artist = derefString(f.Metadata.Artist)
				}
				album = derefString(f.Metadata.Album)
				trackNo = derefInt(f.Metadata.TrackNumber)
				discNo = derefInt(f.Metadata.DiscNumber)
				format = derefString(f.Metadata.Format)
			}
			updatedStr, modTime := parseContractTime(&f.UpdatedAt, &f.UploadedAt)
			all = append(all, buildAudioStreamRemoteFile(
				f.Id,
				f.Filename,
				int64(f.Size),
				updatedStr,
				modTime,
				title,
				artist,
				album,
				format,
				trackNo,
				discNo,
			))
		}
		if !list.HasNext || len(list.Files) == 0 {
			break
		}
		if page > 1 && int(list.Page) > 0 && int(list.Page) < page {
			break
		}
		page++
	}
	return all, nil
}

func buildAudioStreamRemoteFile(
	id, filename string,
	size int64,
	updatedAt string,
	modTime time.Time,
	title, artist, album, format string,
	trackNo, discNo int,
) RemoteFile {
	ext := filepath.Ext(filename)
	if ext == "" && format != "" {
		ext = "." + strings.ToLower(format)
	}
	displayName := filename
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
	checksum := fmt.Sprintf("%s:%s:%d", id, updatedAt, size)

	return RemoteFile{
		ID:          id,
		RelPath:     relPath,
		Filename:    displayName,
		Size:        size,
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
	u := fmt.Sprintf("%s/v1/audio/%s/stream", p.cfg.BaseURL, url.PathEscape(file.ID))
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
