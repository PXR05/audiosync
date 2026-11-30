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

type JellyfinProvider struct {
	cfg    config.JellyfinConfig
	client *http.Client
	mu     sync.Mutex
	token  string
	userID string
}

func NewJellyfinProvider(cfg config.JellyfinConfig) *JellyfinProvider {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	return &JellyfinProvider{
		cfg:    cfg,
		client: SharedHTTPClient(),
		token:  cfg.APIKey,
		userID: cfg.UserID,
	}
}

type jfAuthResp struct {
	AccessToken string `json:"AccessToken"`
	User        struct {
		ID string `json:"Id"`
	} `json:"User"`
}

type jfSystemInfo struct {
	ServerName string `json:"ServerName"`
	Version    string `json:"Version"`
}

type jfItemsResp struct {
	TotalRecordCount int      `json:"TotalRecordCount"`
	Items            []jfItem `json:"Items"`
}

type jfItem struct {
	ID                string   `json:"Id"`
	Name              string   `json:"Name"`
	Album             string   `json:"Album"`
	AlbumArtist       string   `json:"AlbumArtist"`
	Artists           []string `json:"Artists"`
	IndexNumber       int      `json:"IndexNumber"`
	ParentIndexNumber int      `json:"ParentIndexNumber"`
	Path              string   `json:"Path"`
	DateCreated       string   `json:"DateCreated"`
	ChildCount        int      `json:"ChildCount"`
	MediaSources      []struct {
		Size      int64  `json:"Size"`
		Container string `json:"Container"`
		ETag      string `json:"ETag"`
	} `json:"MediaSources"`
}

func (p *JellyfinProvider) ensureAuth(ctx context.Context) (string, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.token == "" {
		payload, _ := json.Marshal(map[string]string{
			"Username": p.cfg.Username,
			"Pw":       p.cfg.Password,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/Users/AuthenticateByName", bytes.NewReader(payload))
		if err != nil {
			return "", "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", `MediaBrowser Client="AudioSync", Device="Desktop", DeviceId="audiosync", Version="1.0.0"`)
		resp, err := p.client.Do(req)
		if err != nil {
			return "", "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return "", "", fmt.Errorf("jellyfin auth HTTP %d", resp.StatusCode)
		}
		var out jfAuthResp
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return "", "", err
		}
		p.token = out.AccessToken
		if p.userID == "" {
			p.userID = out.User.ID
		}
	}

	if p.userID == "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.BaseURL+"/Users", nil)
		if err != nil {
			return "", "", err
		}
		req.Header.Set("X-Emby-Token", p.token)
		resp, err := p.client.Do(req)
		if err != nil {
			return "", "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return "", "", fmt.Errorf("jellyfin users HTTP %d", resp.StatusCode)
		}
		var users []struct {
			ID string `json:"Id"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
			return "", "", err
		}
		if len(users) == 0 {
			return "", "", fmt.Errorf("jellyfin: no users returned")
		}
		p.userID = users[0].ID
	}

	return p.token, p.userID, nil
}

func (p *JellyfinProvider) TestConnection(ctx context.Context) (ConnectionInfo, error) {
	token, userID, err := p.ensureAuth(ctx)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	reqInfo, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.BaseURL+"/System/Info/Public", nil)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	respInfo, err := p.client.Do(reqInfo)
	srv := "Jellyfin"
	if err == nil {
		var info jfSystemInfo
		if json.NewDecoder(respInfo.Body).Decode(&info) == nil && info.ServerName != "" {
			srv = strings.TrimSpace(info.ServerName + " " + info.Version)
		}
		respInfo.Body.Close()
	}

	u := fmt.Sprintf("%s/Users/%s/Items?IncludeItemTypes=Audio&Recursive=true&Limit=1", p.cfg.BaseURL, url.PathEscape(userID))
	reqItems, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	reqItems.Header.Set("X-Emby-Token", token)
	respItems, err := p.client.Do(reqItems)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	defer respItems.Body.Close()
	if respItems.StatusCode >= 400 {
		return ConnectionInfo{OK: false, Message: fmt.Sprintf("HTTP %d", respItems.StatusCode)}, nil
	}
	var items jfItemsResp
	if err := json.NewDecoder(respItems.Body).Decode(&items); err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	return ConnectionInfo{
		OK:         true,
		Message:    fmt.Sprintf("Connected to %s (%d tracks)", srv, items.TotalRecordCount),
		ServerInfo: srv,
		TrackCount: items.TotalRecordCount,
	}, nil
}

func (p *JellyfinProvider) ListPlaylists(ctx context.Context) ([]PlaylistOption, error) {
	token, userID, err := p.ensureAuth(ctx)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/Users/%s/Items?IncludeItemTypes=Playlist&Recursive=true", p.cfg.BaseURL, url.PathEscape(userID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Emby-Token", token)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("jellyfin playlists HTTP %d", resp.StatusCode)
	}
	var out jfItemsResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	opts := make([]PlaylistOption, 0, len(out.Items))
	for _, it := range out.Items {
		opts = append(opts, PlaylistOption{ID: it.ID, Name: it.Name, Count: it.ChildCount})
	}
	return opts, nil
}

func (p *JellyfinProvider) ListPlaylistFiles(ctx context.Context, playlistID string) ([]RemoteFile, string, error) {
	plName := playlistID
	if pls, err := p.ListPlaylists(ctx); err == nil {
		for _, pl := range pls {
			if pl.ID == playlistID {
				plName = pl.Name
				break
			}
		}
	}
	files, err := p.listItemsWithParent(ctx, playlistID)
	if err != nil {
		return nil, "", err
	}
	for i := range files {
		files[i].PlaylistName = plName
		files[i].PlaylistIndex = i + 1
	}
	return files, plName, nil
}

func (p *JellyfinProvider) ListFiles(ctx context.Context) ([]RemoteFile, error) {
	if p.cfg.PlaylistID != "" {
		files, _, err := p.ListPlaylistFiles(ctx, p.cfg.PlaylistID)
		return files, err
	}
	return p.listItemsWithParent(ctx, p.cfg.LibraryID)
}

func (p *JellyfinProvider) listItemsWithParent(ctx context.Context, parentID string) ([]RemoteFile, error) {
	token, userID, err := p.ensureAuth(ctx)
	if err != nil {
		return nil, err
	}

	var all []RemoteFile
	startIndex := 0
	const limit = 500
	for {
		q := url.Values{
			"IncludeItemTypes": {"Audio"},
			"Recursive":        {"true"},
			"Fields":           {"Path,MediaSources,DateCreated"},
			"Limit":            {fmt.Sprintf("%d", limit)},
			"StartIndex":       {fmt.Sprintf("%d", startIndex)},
		}
		if parentID != "" {
			q.Set("ParentId", parentID)
		}
		u := fmt.Sprintf("%s/Users/%s/Items?%s", p.cfg.BaseURL, url.PathEscape(userID), q.Encode())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Emby-Token", token)
		resp, err := p.client.Do(req)
		if err != nil {
			return nil, err
		}
		var page jfItemsResp
		err = json.NewDecoder(resp.Body).Decode(&page)
		statusCode := resp.StatusCode
		resp.Body.Close()
		if statusCode >= 400 {
			return nil, fmt.Errorf("jellyfin items HTTP %d", statusCode)
		}
		if err != nil {
			return nil, err
		}
		for _, it := range page.Items {
			all = append(all, jfItemToRemote(it))
		}
		startIndex += len(page.Items)
		if len(page.Items) < limit || startIndex >= page.TotalRecordCount {
			break
		}
	}
	return all, nil
}

func jfItemToRemote(it jfItem) RemoteFile {
	var size int64
	var container, etag string
	if len(it.MediaSources) > 0 {
		size = it.MediaSources[0].Size
		container = it.MediaSources[0].Container
		etag = it.MediaSources[0].ETag
	}
	ext := filepath.Ext(it.Path)
	if ext == "" && container != "" {
		ext = "." + strings.ToLower(container)
	}
	artist := it.AlbumArtist
	if artist == "" && len(it.Artists) > 0 {
		artist = it.Artists[0]
	}
	filename := filepath.Base(it.Path)
	if filename == "" || filename == "." {
		filename = SanitizePathSegment(it.Name) + ext
	}
	relPath := path.Join(SanitizePathSegment(artist), SanitizePathSegment(it.Album), SanitizePathSegment(filename))
	var modTime time.Time
	if it.DateCreated != "" {
		if t, err := time.Parse(time.RFC3339Nano, it.DateCreated); err == nil {
			modTime = t
		}
	}
	checksum := etag
	if checksum == "" {
		checksum = fmt.Sprintf("%s:%d", it.ID, size)
	}
	return RemoteFile{
		ID:          it.ID,
		RelPath:     relPath,
		Filename:    filename,
		Size:        size,
		ModTime:     modTime,
		Checksum:    checksum,
		Title:       it.Name,
		Artist:      artist,
		Album:       it.Album,
		TrackNumber: it.IndexNumber,
		DiscNumber:  it.ParentIndexNumber,
		Format:      strings.TrimPrefix(ext, "."),
	}
}

func (p *JellyfinProvider) OpenFile(ctx context.Context, file RemoteFile) (io.ReadCloser, int64, error) {
	token, _, err := p.ensureAuth(ctx)
	if err != nil {
		return nil, 0, err
	}
	dlURL := fmt.Sprintf("%s/Items/%s/Download", p.cfg.BaseURL, url.PathEscape(file.ID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("X-Emby-Token", token)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode < 400 {
		size := resp.ContentLength
		if size <= 0 {
			size = file.Size
		}
		return resp.Body, size, nil
	}
	resp.Body.Close()

	streamURL := fmt.Sprintf("%s/Audio/%s/stream?static=true", p.cfg.BaseURL, url.PathEscape(file.ID))
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, streamURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req2.Header.Set("X-Emby-Token", token)
	resp2, err := p.client.Do(req2)
	if err != nil {
		return nil, 0, err
	}
	if resp2.StatusCode >= 400 {
		resp2.Body.Close()
		return nil, 0, fmt.Errorf("jellyfin stream HTTP %d", resp2.StatusCode)
	}
	size := resp2.ContentLength
	if size <= 0 {
		size = file.Size
	}
	return resp2.Body, size, nil
}
