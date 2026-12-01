package config

type SourceType string

const (
	SourceLocal       SourceType = "local"
	SourceAudioStream SourceType = "audiostream"
	SourceSubsonic    SourceType = "subsonic"
	SourceJellyfin    SourceType = "jellyfin"
	SourceSMB         SourceType = "smb"
)

type SyncMode string

const (
	SyncMirror   SyncMode = "mirror"
	SyncAdditive SyncMode = "additive"
)

type FolderStructure string

const (
	StructurePreserve      FolderStructure = "preserve"
	StructureArtistAlbum   FolderStructure = "artist-album"
	StructureAlbumTrack    FolderStructure = "album-track"
	StructurePlaylistTrack FolderStructure = "playlist-track"
	StructureFlat          FolderStructure = "flat"
)

type SyncFilterType string

const (
	FilterAll       SyncFilterType = "all"
	FilterArtists   SyncFilterType = "artists"
	FilterAlbums    SyncFilterType = "albums"
	FilterPlaylists SyncFilterType = "playlists"
)

type AudioConvertFormat string

const (
	ConvertNone AudioConvertFormat = ""
	ConvertMP3  AudioConvertFormat = "mp3"
	ConvertOpus AudioConvertFormat = "opus"
	ConvertAAC  AudioConvertFormat = "m4a"
	ConvertFLAC AudioConvertFormat = "flac"
	ConvertOGG  AudioConvertFormat = "ogg"
	ConvertWAV  AudioConvertFormat = "wav"
)

type LocalConfig struct {
	Path            string `json:"path"`
	Recursive       bool   `json:"recursive"`
	AudioOnly       bool   `json:"audioOnly"`
	IncludeSidecars bool   `json:"includeSidecars"`
}

type AudioStreamConfig struct {
	BaseURL      string `json:"baseUrl"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	PlaylistID   string `json:"playlistId,omitempty"`
	PlaylistName string `json:"playlistName,omitempty"`
}

type SubsonicConfig struct {
	BaseURL           string `json:"baseUrl"`
	Username          string `json:"username"`
	Password          string `json:"password"`
	LegacyAuth        bool   `json:"legacyAuth"`
	MusicFolderID     string `json:"musicFolderId,omitempty"`
	PlaylistID        string `json:"playlistId,omitempty"`
	PlaylistName      string `json:"playlistName,omitempty"`
	UseStreamFallback bool   `json:"useStreamFallback"`
}

type JellyfinConfig struct {
	BaseURL      string `json:"baseUrl"`
	APIKey       string `json:"apiKey,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	UserID       string `json:"userId,omitempty"`
	LibraryID    string `json:"libraryId,omitempty"`
	PlaylistID   string `json:"playlistId,omitempty"`
	PlaylistName string `json:"playlistName,omitempty"`
}

type SMBConfig struct {
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Share           string `json:"share"`
	SubPath         string `json:"subPath,omitempty"`
	Username        string `json:"username"`
	Password        string `json:"password"`
	Domain          string `json:"domain,omitempty"`
	AudioOnly       bool   `json:"audioOnly"`
	IncludeSidecars bool   `json:"includeSidecars"`
}

type Source struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Type        SourceType         `json:"type"`
	Enabled     bool               `json:"enabled"`
	Local       *LocalConfig       `json:"local,omitempty"`
	AudioStream *AudioStreamConfig `json:"audiostream,omitempty"`
	Subsonic    *SubsonicConfig    `json:"subsonic,omitempty"`
	Jellyfin    *JellyfinConfig    `json:"jellyfin,omitempty"`
	SMB         *SMBConfig         `json:"smb,omitempty"`
	CreatedAt   int64              `json:"createdAt"`
	UpdatedAt   int64              `json:"updatedAt"`
}

type Device struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	VolumeSerial  string `json:"volumeSerial,omitempty"`
	VolumeLabel   string `json:"volumeLabel,omitempty"`
	MarkerID      string `json:"markerId,omitempty"`
	LastMountPath string `json:"lastMountPath,omitempty"`
	CustomPath    string `json:"customPath,omitempty"`
	AutoSync      bool   `json:"autoSync"`
	CreatedAt     int64  `json:"createdAt"`
}

type SyncMapping struct {
	ID                  string             `json:"id"`
	SourceID            string             `json:"sourceId"`
	DeviceID            string             `json:"deviceId"`
	TargetSubDir        string             `json:"targetSubDir"`
	SyncMode            SyncMode           `json:"syncMode"`
	FolderStructure     FolderStructure    `json:"folderStructure"`
	FilterType          SyncFilterType     `json:"filterType,omitempty"`
	FilterValues        []string           `json:"filterValues,omitempty"`
	FilterLabels        []string           `json:"filterLabels,omitempty"`
	ConvertFormat       AudioConvertFormat `json:"convertFormat,omitempty"`
	ConvertBitrate      int                `json:"convertBitrate,omitempty"`
	ConvertSkipMatching bool               `json:"convertSkipMatching,omitempty"`
	Enabled             bool               `json:"enabled"`
	LastSyncedAt        int64              `json:"lastSyncedAt"`
	LastFileCount       int                `json:"lastFileCount"`
	LastBytesSynced     int64              `json:"lastBytesSynced"`
}

type AppSettings struct {
	OpenAtLogin         bool     `json:"openAtLogin"`
	StartMinimized      bool     `json:"startMinimized"`
	MinimizeToTray      bool     `json:"minimizeToTray"`
	AutoSyncOnAttach    bool     `json:"autoSyncOnAttach"`
	AutoSyncDebounceSec int      `json:"autoSyncDebounceSec"`
	Notifications       bool     `json:"notifications"`
	Concurrency         int      `json:"concurrency"`
	Theme               string   `json:"theme"`
	FontSize            string   `json:"fontSize"`
	OnboardingCompleted bool     `json:"onboardingCompleted"`
	AutoCheckUpdates    bool     `json:"autoCheckUpdates"`
	IncludePrereleases  bool     `json:"includePrereleases"`
	FFmpegPath          string   `json:"ffmpegPath,omitempty"`
	AudioExtensions     []string `json:"audioExtensions"`
}

type AppConfig struct {
	Version  int           `json:"version"`
	Settings AppSettings   `json:"settings"`
	Sources  []Source      `json:"sources"`
	Devices  []Device      `json:"devices"`
	Mappings []SyncMapping `json:"mappings"`
}

func DefaultAudioExtensions() []string {
	return []string{
		".mp3", ".flac", ".alac", ".m4a", ".aac",
		".ogg", ".opus", ".wav", ".aiff", ".aif",
		".wma", ".dsf", ".dff", ".wv", ".ape",
	}
}

func DefaultSettings() AppSettings {
	return AppSettings{
		OpenAtLogin:         false,
		StartMinimized:      false,
		MinimizeToTray:      true,
		AutoSyncOnAttach:    true,
		AutoSyncDebounceSec: 2,
		Notifications:       true,
		Concurrency:         4,
		Theme:               "system",
		FontSize:            "medium",
		OnboardingCompleted: false,
		AutoCheckUpdates:    true,
		IncludePrereleases:  false,
		AudioExtensions:     DefaultAudioExtensions(),
	}
}

func DefaultConfig() AppConfig {
	return AppConfig{
		Version:  1,
		Settings: DefaultSettings(),
		Sources:  []Source{},
		Devices:  []Device{},
		Mappings: []SyncMapping{},
	}
}
