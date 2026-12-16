package tests

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"audiosync/internal/config"
	"audiosync/internal/sources"
)

func TestAudioStreamProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Version") != "v1" {
			t.Errorf("expected X-API-Version=v1, got %q", r.Header.Get("X-API-Version"))
		}
		switch r.URL.Path {
		case "/v1/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"sessionId": "sess-123"})
		case "/v1/audio/":
			if r.Header.Get("Authorization") != "Bearer sess-123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"files": []map[string]any{
					{
						"id":         "trk1",
						"filename":   "trk1.flac",
						"size":       10,
						"updatedAt":  "2026-01-01T00:00:00Z",
						"uploadedAt": "2026-01-01T00:00:00Z",
						"metadata": map[string]any{
							"title":  "See you",
							"artist": "higma",
							"album":  "Beyond",
						},
					},
				},
				"deletedIds": []string{},
				"count":      1,
				"page":       1,
				"limit":      100,
				"totalPages": 1,
				"hasNext":    false,
				"hasPrev":    false,
			})
		case "/v1/playlist/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"playlists":  []map[string]any{{"id": "pl1", "name": "Favorites", "itemCount": 1}},
				"deletedIds": []string{},
			})
		case "/v1/audio/trk1/stream":
			_, _ = w.Write([]byte("0123456789"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov := sources.NewAudioStreamProvider(config.AudioStreamConfig{
		BaseURL:  srv.URL,
		Username: "admin",
		Password: "secret",
	})
	ctx := context.Background()

	info, err := prov.TestConnection(ctx)
	if err != nil || !info.OK || info.TrackCount != 1 {
		t.Fatalf("unexpected TestConnection: %+v, err=%v", info, err)
	}
	pls, err := prov.ListPlaylists(ctx)
	if err != nil || len(pls) != 1 || pls[0].Name != "Favorites" {
		t.Fatalf("unexpected playlists: %+v, err=%v", pls, err)
	}
	files, err := prov.ListFiles(ctx)
	if err != nil || len(files) != 1 || files[0].Title != "See you" {
		t.Fatalf("unexpected files: %+v, err=%v", files, err)
	}
	rc, size, err := prov.OpenFile(ctx, files[0])
	if err != nil || size != 10 {
		t.Fatalf("unexpected OpenFile: size=%d err=%v", size, err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if string(data) != "0123456789" {
		t.Fatalf("unexpected stream data: %q", data)
	}
}

func TestAudioStreamContractPinned(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "contracts", "audiostream", "v1", "openapi.json"))
	if err != nil {
		t.Fatalf("read vendored contract: %v", err)
	}
	var spec struct {
		OpenAPI string         `json:"openapi"`
		Paths   map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("parse vendored contract: %v", err)
	}
	if spec.OpenAPI != "3.0.3" {
		t.Fatalf("expected openapi 3.0.3, got %q", spec.OpenAPI)
	}
	for _, requiredPath := range []string{
		"/v1/capabilities",
		"/v1/auth/login",
		"/v1/audio/",
		"/v1/playlist/",
		"/v1/playlist/{id}",
		"/v1/audio/{id}/stream",
	} {
		if _, ok := spec.Paths[requiredPath]; !ok {
			t.Fatalf("vendored contract missing path %s", requiredPath)
		}
	}
}

func TestAudioStreamVersionMismatch(t *testing.T) {
	ctx := context.Background()

	// 1. Outdated server (no apiVersion/supportedVersions on /health, 404 on /v1/auth/login)
	oldSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "timestamp": "2026-01-01T00:00:00Z"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer oldSrv.Close()

	oldProv := sources.NewAudioStreamProvider(config.AudioStreamConfig{BaseURL: oldSrv.URL, Username: "u", Password: "p"})
	if err := oldProv.CheckCompatibility(ctx); err == nil {
		t.Fatal("expected compatibility error for outdated server")
	}
	info, err := oldProv.TestConnection(ctx)
	if err != nil || info.OK {
		t.Fatalf("expected TestConnection OK=false for outdated server, got %+v err=%v", info, err)
	}
	if _, err := oldProv.ListFiles(ctx); err == nil {
		t.Fatal("expected ListFiles error for outdated server")
	}

	// 2. Future v2-only server
	v2Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":            "ok",
				"apiVersion":        "v2",
				"supportedVersions": []string{"v2"},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer v2Srv.Close()

	v2Prov := sources.NewAudioStreamProvider(config.AudioStreamConfig{BaseURL: v2Srv.URL, Username: "u", Password: "p"})
	if err := v2Prov.CheckCompatibility(ctx); err == nil {
		t.Fatal("expected compatibility error for v2-only server")
	}

	// 3. Compatible v1 server
	v1Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":            "ok",
				"apiVersion":        "v1",
				"supportedVersions": []string{"v1"},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer v1Srv.Close()

	v1Prov := sources.NewAudioStreamProvider(config.AudioStreamConfig{BaseURL: v1Srv.URL, Username: "u", Password: "p"})
	if err := v1Prov.CheckCompatibility(ctx); err != nil {
		t.Fatalf("expected nil compatibility error for v1 server, got %v", err)
	}
}

func TestSubsonicProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("u") != "demo" || q.Get("t") == "" || q.Get("s") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/rest/ping.view":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subsonic-response": map[string]any{"status": "ok", "version": "1.16.1", "type": "navidrome"},
			})
		case "/rest/getAlbumList2.view":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subsonic-response": map[string]any{
					"status": "ok",
					"albumList2": map[string]any{
						"album": []map[string]any{{"id": "alb1"}},
					},
				},
			})
		case "/rest/getAlbum.view":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"subsonic-response": map[string]any{
					"status": "ok",
					"album": map[string]any{
						"song": []map[string]any{
							{"id": "s1", "title": "Echo", "artist": "Artist", "album": "Album", "size": 5, "suffix": "flac", "path": "Artist/Album/Echo.flac"},
						},
					},
				},
			})
		case "/rest/download.view":
			_, _ = w.Write([]byte("AUDIO"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov := sources.NewSubsonicProvider(config.SubsonicConfig{BaseURL: srv.URL, Username: "demo", Password: "pw"})
	ctx := context.Background()

	info, err := prov.TestConnection(ctx)
	if err != nil || !info.OK {
		t.Fatalf("TestConnection failed: %+v err=%v", info, err)
	}
	files, err := prov.ListFiles(ctx)
	if err != nil || len(files) != 1 || files[0].ID != "s1" {
		t.Fatalf("ListFiles failed: %+v err=%v", files, err)
	}
	rc, _, err := prov.OpenFile(ctx, files[0])
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	if string(b) != "AUDIO" {
		t.Fatalf("unexpected bytes: %q", b)
	}
}

func TestJellyfinProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/System/Info/Public":
			_ = json.NewEncoder(w).Encode(map[string]any{"ServerName": "MyJelly", "Version": "10.9"})
		case "/Users":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"Id": "u1"}})
		case "/Users/u1/Items":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalRecordCount": 1,
				"Items": []map[string]any{
					{
						"Id":          "jf1",
						"Name":        "Track One",
						"AlbumArtist": "Artist",
						"Album":       "LP",
						"Path":        "/music/Track One.mp3",
						"MediaSources": []map[string]any{
							{"Size": 4, "Container": "mp3", "ETag": "etag1"},
						},
					},
				},
			})
		case "/Items/jf1/Download":
			_, _ = w.Write([]byte("MP3!"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prov := sources.NewJellyfinProvider(config.JellyfinConfig{BaseURL: srv.URL, APIKey: "tok"})
	ctx := context.Background()
	info, err := prov.TestConnection(ctx)
	if err != nil || !info.OK || info.TrackCount != 1 {
		t.Fatalf("TestConnection failed: %+v err=%v", info, err)
	}
	files, err := prov.ListFiles(ctx)
	if err != nil || len(files) != 1 || files[0].ID != "jf1" {
		t.Fatalf("ListFiles failed: %+v err=%v", files, err)
	}
	rc, _, err := prov.OpenFile(ctx, files[0])
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	if string(b) != "MP3!" {
		t.Fatalf("unexpected bytes: %q", b)
	}
}

func TestLocalProviderFiltersNonAudio(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.flac"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("y"), 0o644)

	prov := sources.NewLocalProvider(config.LocalConfig{Path: dir, Recursive: true, AudioOnly: true}, config.DefaultAudioExtensions())
	files, err := prov.ListFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Filename != "a.flac" {
		t.Fatalf("unexpected local files: %+v", files)
	}
}

func TestNumberedTrackFormattingAndLayouts(t *testing.T) {
	rf := sources.RemoteFile{
		ID:            "t1",
		Filename:      "raw.flac",
		Title:         "See you",
		Artist:        "higma",
		Album:         "Beyond",
		TrackNumber:   7,
		PlaylistName:  "Night Drive",
		PlaylistIndex: 3,
		Format:        "flac",
	}

	gotAlbum := sources.BuildRelPathWithIndex(rf, config.StructureAlbumTrack, 1)
	if gotAlbum != "Beyond/007.  higma - See you.flac" {
		t.Fatalf("unexpected album-track path: %q", gotAlbum)
	}

	gotPlaylist := sources.BuildRelPathWithIndex(rf, config.StructurePlaylistTrack, 1)
	if gotPlaylist != "Night Drive/003.  higma - See you.flac" {
		t.Fatalf("unexpected playlist-track path: %q", gotPlaylist)
	}

	gotArtistAlbum := sources.BuildRelPathWithIndex(rf, config.StructureArtistAlbum, 1)
	if gotArtistAlbum != "higma/Beyond/007.  higma - See you.flac" {
		t.Fatalf("unexpected artist-album path: %q", gotArtistAlbum)
	}

	gotFlat := sources.BuildRelPathWithIndex(rf, config.StructureFlat, 12)
	if gotFlat != "012.  higma - See you.flac" {
		t.Fatalf("unexpected flat path: %q", gotFlat)
	}
}

func TestInferMetadataFromPath(t *testing.T) {
	artist, album, title, num := sources.InferMetadataFromPath("Kenshi/STRAY SHEEP/02 - Lemon.flac")
	if artist != "Kenshi" || album != "STRAY SHEEP" || title != "Lemon" || num != 2 {
		t.Fatalf("unexpected inferred metadata: artist=%q album=%q title=%q num=%d", artist, album, title, num)
	}
}
