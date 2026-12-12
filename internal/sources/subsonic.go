package sources

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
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

type SubsonicProvider struct {
	cfg    config.SubsonicConfig
	client *http.Client
}

func NewSubsonicProvider(cfg config.SubsonicConfig) *SubsonicProvider {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	return &SubsonicProvider{
		cfg:    cfg,
		client: SharedHTTPClient(),
	}
}

type subsonicEnvelope struct {
	SubsonicResponse struct {
		Status        string `json:"status"`
		Version       string `json:"version"`
		Type          string `json:"type"`
		ServerVersion string `json:"serverVersion"`
		Error         *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Playlists *struct {
			Playlist []struct {
				ID        string `json:"id"`
				Name      string `json:"name"`
				SongCount int    `json:"songCount"`
			} `json:"playlist"`
		} `json:"playlists"`
		Playlist *struct {
			ID    string         `json:"id"`
			Name  string         `json:"name"`
			Entry []subsonicSong `json:"entry"`
		} `json:"playlist"`
		AlbumList2 *struct {
			Album []struct {
				ID string `json:"id"`
			} `json:"album"`
		} `json:"albumList2"`
		Album *struct {
			Song []subsonicSong `json:"song"`
		} `json:"album"`
		Indexes *struct {
			Index []struct {
				Artist []struct {
					ID string `json:"id"`
				} `json:"artist"`
			} `json:"index"`
		} `json:"indexes"`
		Directory *struct {
			Child []subsonicSong `json:"child"`
		} `json:"directory"`
	} `json:"subsonic-response"`
}

type subsonicSong struct {
	ID         string `json:"id"`
	IsDir      bool   `json:"isDir"`
	Title      string `json:"title"`
	Album      string `json:"album"`
	Artist     string `json:"artist"`
	Track      int    `json:"track"`
	DiscNumber int    `json:"discNumber"`
	Size       int64  `json:"size"`
	Suffix     string `json:"suffix"`
	Path       string `json:"path"`
	Created    string `json:"created"`
}

func randomSalt() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (p *SubsonicProvider) buildURL(endpoint string, extra url.Values) string {
	q := url.Values{}
	q.Set("u", p.cfg.Username)
	q.Set("v", "1.16.1")
	q.Set("c", "AudioSync")
	q.Set("f", "json")
	if p.cfg.LegacyAuth {
		q.Set("p", "enc:"+hex.EncodeToString([]byte(p.cfg.Password)))
	} else {
		salt := randomSalt()
		sum := md5.Sum([]byte(p.cfg.Password + salt))
		q.Set("t", hex.EncodeToString(sum[:]))
		q.Set("s", salt)
	}
	for k, vals := range extra {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	return fmt.Sprintf("%s/rest/%s?%s", p.cfg.BaseURL, endpoint, q.Encode())
}

func (p *SubsonicProvider) getJSON(ctx context.Context, endpoint string, extra url.Values) (*subsonicEnvelope, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.buildURL(endpoint, extra), nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("subsonic %s HTTP %d", endpoint, resp.StatusCode)
	}
	var env subsonicEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return nil, err
	}
	if env.SubsonicResponse.Status != "ok" {
		if env.SubsonicResponse.Error != nil {
			return nil, fmt.Errorf("subsonic error %d: %s", env.SubsonicResponse.Error.Code, env.SubsonicResponse.Error.Message)
		}
		return nil, fmt.Errorf("subsonic %s returned status %q", endpoint, env.SubsonicResponse.Status)
	}
	return &env, nil
}

func (p *SubsonicProvider) TestConnection(ctx context.Context) (ConnectionInfo, error) {
	env, err := p.getJSON(ctx, "ping.view", nil)
	if err != nil {
		return ConnectionInfo{OK: false, Message: err.Error()}, nil
	}
	srv := env.SubsonicResponse.Type
	if env.SubsonicResponse.ServerVersion != "" {
		srv = strings.TrimSpace(srv + " " + env.SubsonicResponse.ServerVersion)
	}
	if srv == "" {
		srv = "OpenSubsonic " + env.SubsonicResponse.Version
	}
	return ConnectionInfo{
		OK:         true,
		Message:    "Connected to " + srv,
		ServerInfo: srv,
	}, nil
}

func (p *SubsonicProvider) ListPlaylists(ctx context.Context) ([]PlaylistOption, error) {
	env, err := p.getJSON(ctx, "getPlaylists.view", nil)
	if err != nil {
		return nil, err
	}
	if env.SubsonicResponse.Playlists == nil {
		return []PlaylistOption{}, nil
	}
	out := make([]PlaylistOption, 0, len(env.SubsonicResponse.Playlists.Playlist))
	for _, pl := range env.SubsonicResponse.Playlists.Playlist {
		out = append(out, PlaylistOption{ID: pl.ID, Name: pl.Name, Count: pl.SongCount})
	}
	return out, nil
}

func (p *SubsonicProvider) ListPlaylistFiles(ctx context.Context, playlistID string) ([]RemoteFile, string, error) {
	extra := url.Values{"id": {playlistID}}
	env, err := p.getJSON(ctx, "getPlaylist.view", extra)
	if err != nil {
		return nil, "", err
	}
	if env.SubsonicResponse.Playlist == nil {
		return []RemoteFile{}, "", nil
	}
	plName := env.SubsonicResponse.Playlist.Name
	files := songsToRemote(env.SubsonicResponse.Playlist.Entry)
	for i := range files {
		files[i].PlaylistName = plName
		files[i].PlaylistIndex = i + 1
	}
	return files, plName, nil
}

func (p *SubsonicProvider) ListFiles(ctx context.Context) ([]RemoteFile, error) {
	if p.cfg.PlaylistID != "" {
		files, _, err := p.ListPlaylistFiles(ctx, p.cfg.PlaylistID)
		return files, err
	}

	var albumIDs []string
	offset := 0
	const pageSize = 500
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		extra := url.Values{
			"type":   {"alphabeticalByName"},
			"size":   {fmt.Sprintf("%d", pageSize)},
			"offset": {fmt.Sprintf("%d", offset)},
		}
		if p.cfg.MusicFolderID != "" {
			extra.Set("musicFolderId", p.cfg.MusicFolderID)
		}
		env, err := p.getJSON(ctx, "getAlbumList2.view", extra)
		if err != nil {
			return nil, err
		}
		if env.SubsonicResponse.AlbumList2 == nil || len(env.SubsonicResponse.AlbumList2.Album) == 0 {
			break
		}
		for _, a := range env.SubsonicResponse.AlbumList2.Album {
			albumIDs = append(albumIDs, a.ID)
		}
		if len(env.SubsonicResponse.AlbumList2.Album) < pageSize {
			break
		}
		offset += pageSize
	}

	if len(albumIDs) == 0 {
		return p.listViaIndexes(ctx)
	}

	type albumRes struct {
		songs []subsonicSong
		err   error
	}
	jobs := make(chan string, len(albumIDs))
	results := make(chan albumRes, len(albumIDs))
	workers := 8
	if len(albumIDs) < workers {
		workers = len(albumIDs)
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				if ctx.Err() != nil {
					return
				}
				env, err := p.getJSON(ctx, "getAlbum.view", url.Values{"id": {id}})
				if err != nil {
					results <- albumRes{err: err}
					continue
				}
				var songs []subsonicSong
				if env.SubsonicResponse.Album != nil {
					songs = env.SubsonicResponse.Album.Song
				}
				results <- albumRes{songs: songs}
			}
		}()
	}
	for _, id := range albumIDs {
		jobs <- id
	}
	close(jobs)
	wg.Wait()
	close(results)

	var allSongs []subsonicSong
	seen := make(map[string]struct{})
	for res := range results {
		if res.err != nil {
			return nil, res.err
		}
		for _, s := range res.songs {
			if _, ok := seen[s.ID]; ok {
				continue
			}
			seen[s.ID] = struct{}{}
			allSongs = append(allSongs, s)
		}
	}
	return songsToRemote(allSongs), nil
}

func (p *SubsonicProvider) listViaIndexes(ctx context.Context) ([]RemoteFile, error) {
	extra := url.Values{}
	if p.cfg.MusicFolderID != "" {
		extra.Set("musicFolderId", p.cfg.MusicFolderID)
	}
	env, err := p.getJSON(ctx, "getIndexes.view", extra)
	if err != nil {
		return nil, err
	}
	if env.SubsonicResponse.Indexes == nil {
		return []RemoteFile{}, nil
	}
	var queue []string
	for _, idx := range env.SubsonicResponse.Indexes.Index {
		for _, art := range idx.Artist {
			queue = append(queue, art.ID)
		}
	}
	var songs []subsonicSong
	for len(queue) > 0 {
		dirID := queue[0]
		queue = queue[1:]
		dEnv, err := p.getJSON(ctx, "getMusicDirectory.view", url.Values{"id": {dirID}})
		if err != nil {
			return nil, err
		}
		if dEnv.SubsonicResponse.Directory == nil {
			continue
		}
		for _, ch := range dEnv.SubsonicResponse.Directory.Child {
			if ch.IsDir {
				queue = append(queue, ch.ID)
			} else {
				songs = append(songs, ch)
			}
		}
	}
	return songsToRemote(songs), nil
}

func songsToRemote(songs []subsonicSong) []RemoteFile {
	out := make([]RemoteFile, 0, len(songs))
	for _, s := range songs {
		ext := ""
		if s.Path != "" {
			ext = filepath.Ext(s.Path)
		}
		if ext == "" && s.Suffix != "" {
			ext = "." + strings.ToLower(s.Suffix)
		}
		filename := filepath.Base(s.Path)
		if filename == "" || filename == "." {
			if s.Title != "" {
				filename = SanitizePathSegment(s.Title) + ext
			} else {
				filename = s.ID + ext
			}
		}
		relPath := strings.ReplaceAll(s.Path, "\\", "/")
		if relPath == "" {
			relPath = path.Join(SanitizePathSegment(s.Artist), SanitizePathSegment(s.Album), filename)
		}
		var modTime time.Time
		if s.Created != "" {
			if t, err := time.Parse(time.RFC3339, s.Created); err == nil {
				modTime = t
			}
		}
		out = append(out, RemoteFile{
			ID:          s.ID,
			RelPath:     relPath,
			Filename:    filename,
			Size:        s.Size,
			ModTime:     modTime,
			Checksum:    fmt.Sprintf("%s:%d", s.ID, s.Size),
			Title:       s.Title,
			Artist:      s.Artist,
			Album:       s.Album,
			TrackNumber: s.Track,
			DiscNumber:  s.DiscNumber,
			Format:      strings.TrimPrefix(ext, "."),
		})
	}
	return out
}

func (p *SubsonicProvider) OpenFile(ctx context.Context, file RemoteFile) (io.ReadCloser, int64, error) {
	dlURL := p.buildURL("download.view", url.Values{"id": {file.ID}})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	isErrorResp := resp.StatusCode >= 400 || strings.Contains(ct, "application/json") || strings.Contains(ct, "text/xml") || strings.Contains(ct, "application/xml")
	if !isErrorResp {
		size := resp.ContentLength
		if size <= 0 {
			size = file.Size
		}
		return resp.Body, size, nil
	}
	resp.Body.Close()

	if !p.cfg.UseStreamFallback && resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		return nil, 0, fmt.Errorf("subsonic download HTTP %d", resp.StatusCode)
	}

	streamURL := p.buildURL("stream.view", url.Values{"id": {file.ID}, "format": {"raw"}})
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, streamURL, nil)
	if err != nil {
		return nil, 0, err
	}
	resp2, err := p.client.Do(req2)
	if err != nil {
		return nil, 0, err
	}
	if resp2.StatusCode >= 400 {
		resp2.Body.Close()
		return nil, 0, fmt.Errorf("subsonic stream HTTP %d", resp2.StatusCode)
	}
	size := resp2.ContentLength
	if size <= 0 {
		size = file.Size
	}
	return resp2.Body, size, nil
}
