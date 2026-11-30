package sources

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"cymatic-sync/internal/config"
)

type RemoteFile struct {
	ID            string    `json:"id"`
	RelPath       string    `json:"relPath"`
	Filename      string    `json:"filename"`
	Size          int64     `json:"size"`
	ModTime       time.Time `json:"modTime"`
	Checksum      string    `json:"checksum,omitempty"`
	Title         string    `json:"title,omitempty"`
	Artist        string    `json:"artist,omitempty"`
	Album         string    `json:"album,omitempty"`
	TrackNumber   int       `json:"trackNumber,omitempty"`
	DiscNumber    int       `json:"discNumber,omitempty"`
	Format        string    `json:"format,omitempty"`
	PlaylistName  string    `json:"playlistName,omitempty"`
	PlaylistIndex int       `json:"playlistIndex,omitempty"`
}

type ConnectionInfo struct {
	OK         bool   `json:"ok"`
	Message    string `json:"message"`
	ServerInfo string `json:"serverInfo,omitempty"`
	TrackCount int    `json:"trackCount,omitempty"`
}

type PlaylistOption struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type CatalogItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Subtitle string `json:"subtitle,omitempty"`
	Count    int    `json:"count"`
}

type SourceCatalog struct {
	Artists   []CatalogItem `json:"artists"`
	Albums    []CatalogItem `json:"albums"`
	Playlists []CatalogItem `json:"playlists"`
}

type Provider interface {
	TestConnection(ctx context.Context) (ConnectionInfo, error)
	ListFiles(ctx context.Context) ([]RemoteFile, error)
	OpenFile(ctx context.Context, file RemoteFile) (io.ReadCloser, int64, error)
}

type PlaylistLister interface {
	ListPlaylists(ctx context.Context) ([]PlaylistOption, error)
}

type PlaylistFilesLister interface {
	ListPlaylistFiles(ctx context.Context, playlistID string) ([]RemoteFile, string, error)
}

func NewProvider(src config.Source, audioExts []string) (Provider, error) {
	if len(audioExts) == 0 {
		audioExts = config.DefaultAudioExtensions()
	}
	switch src.Type {
	case config.SourceLocal:
		if src.Local == nil {
			return nil, fmt.Errorf("local config is missing")
		}
		return NewLocalProvider(*src.Local, audioExts), nil
	case config.SourceAudioStream:
		if src.AudioStream == nil {
			return nil, fmt.Errorf("audiostream config is missing")
		}
		return NewAudioStreamProvider(*src.AudioStream), nil
	case config.SourceSubsonic:
		if src.Subsonic == nil {
			return nil, fmt.Errorf("subsonic config is missing")
		}
		return NewSubsonicProvider(*src.Subsonic), nil
	case config.SourceJellyfin:
		if src.Jellyfin == nil {
			return nil, fmt.Errorf("jellyfin config is missing")
		}
		return NewJellyfinProvider(*src.Jellyfin), nil
	case config.SourceSMB:
		if src.SMB == nil {
			return nil, fmt.Errorf("smb config is missing")
		}
		return NewSMBProvider(*src.SMB, audioExts), nil
	default:
		return nil, fmt.Errorf("unsupported source type: %s", src.Type)
	}
}

var (
	httpClientOnce sync.Once
	httpClientInst *http.Client
)

func SharedHTTPClient() *http.Client {
	httpClientOnce.Do(func() {
		tr := &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   15 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
		httpClientInst = &http.Client{
			Transport: tr,
			Timeout:   0,
		}
	})
	return httpClientInst
}

func IsAudioExt(ext string, allowed []string) bool {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		return false
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return slices.Contains(allowed, ext)
}

func IsSidecarExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".lrc", ".jpg", ".jpeg", ".png", ".webp":
		return true
	default:
		return false
	}
}

var invalidPathReplacer = strings.NewReplacer(
	"<", "_",
	">", "_",
	":", "_",
	"\"", "_",
	"/", "_",
	"\\", "_",
	"|", "_",
	"?", "_",
	"*", "_",
)

func SanitizePathSegment(s string) string {
	s = strings.TrimSpace(s)
	s = invalidPathReplacer.Replace(s)
	s = strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(s, ". ")
	if s == "" {
		return "_"
	}
	return s
}

func SanitizeRelPath(rel string) string {
	rel = strings.ReplaceAll(rel, "\\", "/")
	parts := strings.Split(rel, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		out = append(out, SanitizePathSegment(p))
	}
	return path.Join(out...)
}

var leadingTrackNumRe = regexp.MustCompile(`^(\d{1,3})\s*(?:[.\-_)]|\s)\s*(.+)$`)

func InferMetadataFromPath(relPath string) (artist, album, title string, trackNum int) {
	relPath = strings.ReplaceAll(relPath, "\\", "/")
	parts := strings.Split(relPath, "/")
	base := parts[len(parts)-1]
	stem := strings.TrimSuffix(base, filepath.Ext(base))

	if len(parts) >= 3 {
		artist = strings.TrimSpace(parts[len(parts)-3])
		album = strings.TrimSpace(parts[len(parts)-2])
	} else if len(parts) == 2 {
		album = strings.TrimSpace(parts[0])
	}

	if m := leadingTrackNumRe.FindStringSubmatch(stem); len(m) == 3 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			trackNum = n
			stem = strings.TrimSpace(m[2])
		}
	}

	if idx := strings.Index(stem, " - "); idx > 0 {
		parsedArtist := strings.TrimSpace(stem[:idx])
		parsedTitle := strings.TrimSpace(stem[idx+3:])
		if artist == "" && parsedArtist != "" {
			artist = parsedArtist
		}
		title = parsedTitle
	} else {
		title = strings.TrimSpace(stem)
	}
	return artist, album, title, trackNum
}

func SortRemoteFiles(files []RemoteFile) {
	slices.SortFunc(files, func(a, b RemoteFile) int {
		if c := strings.Compare(a.PlaylistName, b.PlaylistName); c != 0 {
			return c
		}
		if a.PlaylistIndex != b.PlaylistIndex {
			return a.PlaylistIndex - b.PlaylistIndex
		}
		if c := strings.Compare(strings.ToLower(a.Album), strings.ToLower(b.Album)); c != 0 {
			return c
		}
		if a.DiscNumber != b.DiscNumber {
			return a.DiscNumber - b.DiscNumber
		}
		if a.TrackNumber != b.TrackNumber {
			return a.TrackNumber - b.TrackNumber
		}
		if c := strings.Compare(strings.ToLower(a.Artist), strings.ToLower(b.Artist)); c != 0 {
			return c
		}
		if c := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
			return c
		}
		if c := strings.Compare(a.RelPath, b.RelPath); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
}

func FormatNumberedTrackFilename(num int, file RemoteFile) string {
	if num < 1 {
		num = 1
	}
	ext := filepath.Ext(file.Filename)
	if ext == "" && file.Format != "" {
		ext = "." + strings.ToLower(strings.TrimPrefix(file.Format, "."))
	}
	title := strings.TrimSpace(file.Title)
	if title == "" {
		base := file.Filename
		if base == "" {
			base = file.ID
		}
		title = strings.TrimSuffix(filepath.Base(base), filepath.Ext(base))
	}
	artist := strings.TrimSpace(file.Artist)
	if artist == "" {
		artist = "Unknown Artist"
	}
	return fmt.Sprintf("%03d.  %s - %s%s", num, SanitizePathSegment(artist), SanitizePathSegment(title), ext)
}

func BuildRelPath(file RemoteFile, structure config.FolderStructure) string {
	return BuildRelPathWithIndex(file, structure, 1)
}

func BuildRelPathWithIndex(file RemoteFile, structure config.FolderStructure, seqNum int) string {
	artist := strings.TrimSpace(file.Artist)
	if artist == "" {
		artist = "Unknown Artist"
	}
	album := strings.TrimSpace(file.Album)
	if album == "" {
		album = "Unknown Album"
	}
	trackNum := file.TrackNumber
	if trackNum <= 0 {
		trackNum = seqNum
	}

	switch structure {
	case config.StructureArtistAlbum:
		name := FormatNumberedTrackFilename(trackNum, file)
		return path.Join(SanitizePathSegment(artist), SanitizePathSegment(album), name)

	case config.StructureAlbumTrack:
		name := FormatNumberedTrackFilename(trackNum, file)
		return path.Join(SanitizePathSegment(album), name)

	case config.StructurePlaylistTrack:
		pl := strings.TrimSpace(file.PlaylistName)
		if pl == "" {
			if strings.TrimSpace(file.Album) != "" {
				pl = file.Album
			} else {
				pl = "Library"
			}
		}
		pNum := file.PlaylistIndex
		if pNum <= 0 {
			pNum = seqNum
		}
		name := FormatNumberedTrackFilename(pNum, file)
		return path.Join(SanitizePathSegment(pl), name)

	case config.StructureFlat:
		return FormatNumberedTrackFilename(seqNum, file)

	default:
		if file.RelPath != "" {
			return SanitizeRelPath(file.RelPath)
		}
		if file.Filename != "" {
			return SanitizeRelPath(file.Filename)
		}
		return FormatNumberedTrackFilename(seqNum, file)
	}
}

func BuildCatalog(ctx context.Context, prov Provider) (SourceCatalog, error) {
	cat := SourceCatalog{
		Artists:   []CatalogItem{},
		Albums:    []CatalogItem{},
		Playlists: []CatalogItem{},
	}

	if plLister, ok := prov.(PlaylistLister); ok {
		if pls, err := plLister.ListPlaylists(ctx); err == nil {
			for _, pl := range pls {
				cat.Playlists = append(cat.Playlists, CatalogItem{
					ID:    pl.ID,
					Name:  pl.Name,
					Count: pl.Count,
				})
			}
		}
	}

	files, err := prov.ListFiles(ctx)
	if err != nil {

		if len(cat.Playlists) > 0 {
			return cat, nil
		}
		return cat, err
	}

	artistCounts := make(map[string]int)
	albumCounts := make(map[string]int)
	albumArtist := make(map[string]string)

	for _, f := range files {
		art := strings.TrimSpace(f.Artist)
		if art == "" {
			art = "Unknown Artist"
		}
		artistCounts[art]++

		alb := strings.TrimSpace(f.Album)
		if alb == "" {
			alb = "Unknown Album"
		}
		albumCounts[alb]++
		if albumArtist[alb] == "" && f.Artist != "" {
			albumArtist[alb] = f.Artist
		}
	}

	for name, cnt := range artistCounts {
		cat.Artists = append(cat.Artists, CatalogItem{ID: name, Name: name, Count: cnt})
	}
	for name, cnt := range albumCounts {
		cat.Albums = append(cat.Albums, CatalogItem{ID: name, Name: name, Subtitle: albumArtist[name], Count: cnt})
	}

	slices.SortFunc(cat.Artists, func(a, b CatalogItem) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	slices.SortFunc(cat.Albums, func(a, b CatalogItem) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	slices.SortFunc(cat.Playlists, func(a, b CatalogItem) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return cat, nil
}
