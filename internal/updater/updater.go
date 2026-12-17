package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

const (
	RepoOwner       = "PXR05"
	RepoName        = "audiosync"
	GitHubURL       = "https://github.com/PXR05/audiosync"
	ReleasesURL     = "https://github.com/PXR05/audiosync/releases"
	FallbackVersion = "0.2.4"
)

var BuildVersion string

type Status string

const (
	StatusIdle        Status = "idle"
	StatusChecking    Status = "checking"
	StatusUpToDate    Status = "up-to-date"
	StatusAvailable   Status = "available"
	StatusDownloading Status = "downloading"
	StatusReady       Status = "ready"
	StatusError       Status = "error"
)

type UpdateState struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	Status          Status `json:"status"`
	UpdateAvailable bool   `json:"updateAvailable"`
	CanAutoInstall  bool   `json:"canAutoInstall"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	DownloadURL     string `json:"downloadUrl,omitempty"`
	AssetName       string `json:"assetName,omitempty"`
	ReleaseNotes    string `json:"releaseNotes,omitempty"`
	PublishedAt     string `json:"publishedAt,omitempty"`
	CheckedAt       int64  `json:"checkedAt,omitempty"`
	DownloadedBytes int64  `json:"downloadedBytes,omitempty"`
	TotalBytes      int64  `json:"totalBytes,omitempty"`
	ProgressPct     int    `json:"progressPct,omitempty"`
	Error           string `json:"error,omitempty"`
	RepoURL         string `json:"repoUrl"`
	ReleasesURL     string `json:"releasesUrl"`
}

type ReleaseAsset struct {
	Name        string
	DownloadURL string
}

func CurrentVersion() string {
	if v := NormalizeVersion(mygo.App.Version()); v != "" {
		return v
	}
	if v := NormalizeVersion(BuildVersion); v != "" {
		return v
	}
	return FallbackVersion
}

func SelectAsset(assets []ReleaseAsset, goos, goarch string) (ReleaseAsset, bool) {
	if len(assets) == 0 {
		return ReleaseAsset{}, false
	}
	arch := strings.ToLower(goarch)

	match := func(preds ...func(name string) bool) (ReleaseAsset, bool) {
		for _, pred := range preds {
			for _, a := range assets {
				if pred(strings.ToLower(a.Name)) {
					return a, true
				}
			}
		}
		return ReleaseAsset{}, false
	}

	switch strings.ToLower(goos) {
	case "windows":
		return match(
			func(n string) bool { return strings.Contains(n, "setup") && strings.Contains(n, arch) && strings.HasSuffix(n, ".exe") },
			func(n string) bool { return strings.Contains(n, arch) && strings.HasSuffix(n, ".exe") },
			func(n string) bool { return strings.HasSuffix(n, ".exe") },
		)
	case "darwin":
		return match(
			func(n string) bool { return strings.Contains(n, "universal") && strings.HasSuffix(n, ".dmg") },
			func(n string) bool { return strings.Contains(n, arch) && strings.HasSuffix(n, ".dmg") },
			func(n string) bool { return strings.HasSuffix(n, ".dmg") },
		)
	case "linux":
		return match(
			func(n string) bool { return strings.Contains(n, arch) && strings.HasSuffix(n, ".deb") },
			func(n string) bool { return strings.Contains(n, "linux") && strings.Contains(n, arch) && strings.HasSuffix(n, ".tar.gz") },
			func(n string) bool { return strings.Contains(n, arch) && strings.HasSuffix(n, ".rpm") },
			func(n string) bool { return strings.Contains(n, "linux") && strings.HasSuffix(n, ".tar.gz") },
			func(n string) bool { return strings.HasSuffix(n, ".deb") },
		)
	default:
		return ReleaseAsset{}, false
	}
}

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type Manager struct {
	mu               sync.Mutex
	state            UpdateState
	pending          *mygo.Update
	onChange         func(UpdateState)
	client           *http.Client
	downloadClient   *http.Client
	apiBaseURL       string
	webBaseURL       string
	currentVersionFn func() string
	goos             string
	goarch           string
	nativeEnabledFn  func() bool
	nativeCheckFn    func(context.Context) (*mygo.Update, error)
	relaunchFn       func()
}

type ManagerOptions struct {
	OnChange         func(UpdateState)
	APIBaseURL       string
	WebBaseURL       string
	CurrentVersionFn func() string
	GOOS             string
	GOARCH           string
	NativeEnabledFn  func() bool
}

func NewManager(onChange func(UpdateState)) *Manager {
	return NewManagerWithOptions(ManagerOptions{OnChange: onChange})
}

func NewManagerWithOptions(opts ManagerOptions) *Manager {
	curFn := opts.CurrentVersionFn
	if curFn == nil {
		curFn = CurrentVersion
	}
	apiBase := opts.APIBaseURL
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	webBase := opts.WebBaseURL
	if webBase == "" {
		webBase = defaultWebBaseURL
	}
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	nativeEnabledFn := opts.NativeEnabledFn
	if nativeEnabledFn == nil {
		nativeEnabledFn = mygo.Updater.Enabled
	}

	metaTransport := netproxy.Transport().Clone()
	dlTransport := netproxy.Transport().Clone()
	dlTransport.ResponseHeaderTimeout = 30 * time.Second

	cur := curFn()
	return &Manager{
		state: UpdateState{
			CurrentVersion: cur,
			Status:         StatusIdle,
			CanAutoInstall: nativeEnabledFn(),
			RepoURL:        GitHubURL,
			ReleasesURL:    ReleasesURL,
		},
		onChange:         opts.OnChange,
		client:           &http.Client{Transport: metaTransport, Timeout: 15 * time.Second},
		downloadClient:   &http.Client{Transport: dlTransport},
		apiBaseURL:       apiBase,
		webBaseURL:       webBase,
		currentVersionFn: curFn,
		goos:             goos,
		goarch:           goarch,
		nativeEnabledFn:  nativeEnabledFn,
		nativeCheckFn:    mygo.Updater.Check,
		relaunchFn:       func() { mygo.App.Relaunch() },
	}
}

func (m *Manager) State() UpdateState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *Manager) emit(st UpdateState) {
	if m.onChange != nil {
		m.onChange(st)
	}
}

func (m *Manager) Check(ctx context.Context, includePrereleases bool) (UpdateState, error) {
	m.mu.Lock()
	if m.state.Status == StatusChecking || m.state.Status == StatusDownloading {
		st := m.state
		m.mu.Unlock()
		return st, nil
	}
	current := m.currentVersionFn()
	m.state.CurrentVersion = current
	m.state.Status = StatusChecking
	m.state.Error = ""
	checkingState := m.state
	nativeEnabled := m.nativeEnabledFn()
	nativeCheck := m.nativeCheckFn
	apiBase := m.apiBaseURL
	goos := m.goos
	goarch := m.goarch
	m.mu.Unlock()

	m.emit(checkingState)
	mygo.Updater.SetPrereleases(includePrereleases)

	var nativeErr error
	if nativeEnabled && nativeCheck != nil {
		if includePrereleases {
			mygo.Updater.SetSource(NewPrereleaseSource(m.webBaseURL, goos, goarch, current, m.client, m.downloadClient))
		} else {
			mygo.Updater.SetSource(nil)
		}
		up, err := nativeCheck(ctx)
		if err == nil {
			m.mu.Lock()
			m.pending = up
			m.state.CurrentVersion = current
			m.state.CheckedAt = time.Now().UnixMilli()
			m.state.CanAutoInstall = true
			m.state.Error = ""
			m.state.DownloadedBytes = 0
			m.state.TotalBytes = 0
			m.state.ProgressPct = 0
			if up != nil {
				latest := NormalizeVersion(up.Version)
				m.state.Status = StatusAvailable
				m.state.UpdateAvailable = true
				m.state.LatestVersion = latest
				m.state.ReleaseNotes = strings.TrimSpace(up.Notes)
				m.state.ReleaseURL = fmt.Sprintf("%s/tag/v%s", ReleasesURL, latest)
				m.state.DownloadURL = m.state.ReleaseURL
				m.state.AssetName = ""
				if !up.Date.IsZero() {
					m.state.PublishedAt = up.Date.UTC().Format(time.RFC3339)
				} else {
					m.state.PublishedAt = ""
				}
			} else {
				m.state.Status = StatusUpToDate
				m.state.UpdateAvailable = false
				m.state.LatestVersion = current
				m.state.ReleaseNotes = ""
				m.state.ReleaseURL = ""
				m.state.DownloadURL = ""
				m.state.AssetName = ""
				m.state.PublishedAt = ""
			}
			st := m.state
			m.mu.Unlock()
			m.emit(st)
			return st, nil
		}
		nativeErr = err
	}

	rel, found, err := m.fetchGitHubRelease(ctx, apiBase, current, includePrereleases)
	if err != nil {
		if nativeErr != nil && ctx.Err() == nil {
			err = fmt.Errorf("%w (native check: %v)", err, nativeErr)
		}
		m.mu.Lock()
		m.pending = nil
		m.state.CurrentVersion = current
		m.state.Status = StatusError
		m.state.Error = err.Error()
		m.state.CheckedAt = time.Now().UnixMilli()
		st := m.state
		m.mu.Unlock()
		m.emit(st)
		return st, err
	}

	m.mu.Lock()
	m.pending = nil
	m.state.CurrentVersion = current
	m.state.CanAutoInstall = false
	m.state.CheckedAt = time.Now().UnixMilli()
	m.state.Error = ""
	m.state.DownloadedBytes = 0
	m.state.TotalBytes = 0
	m.state.ProgressPct = 0

	if !found {
		m.state.Status = StatusUpToDate
		m.state.LatestVersion = current
		m.state.UpdateAvailable = false
		m.state.ReleaseURL = ""
		m.state.DownloadURL = ""
		m.state.AssetName = ""
		m.state.ReleaseNotes = ""
		m.state.PublishedAt = ""
		st := m.state
		m.mu.Unlock()
		m.emit(st)
		return st, nil
	}

	latest := NormalizeVersion(rel.TagName)
	if latest == "" {
		latest = NormalizeVersion(rel.Name)
	}
	releaseURL := rel.HTMLURL
	if releaseURL == "" {
		releaseURL = ReleasesURL
	}

	assets := make([]ReleaseAsset, 0, len(rel.Assets))
	for _, a := range rel.Assets {
		assets = append(assets, ReleaseAsset{
			Name:        a.Name,
			DownloadURL: a.BrowserDownloadURL,
		})
	}
	picked, ok := SelectAsset(assets, goos, goarch)
	downloadURL := releaseURL
	assetName := ""
	if ok && picked.DownloadURL != "" {
		downloadURL = picked.DownloadURL
		assetName = picked.Name
	}

	m.state.LatestVersion = latest
	m.state.ReleaseURL = releaseURL
	m.state.DownloadURL = downloadURL
	m.state.AssetName = assetName
	m.state.ReleaseNotes = strings.TrimSpace(rel.Body)
	m.state.PublishedAt = rel.PublishedAt

	if CompareVersions(latest, current) > 0 {
		m.state.Status = StatusAvailable
		m.state.UpdateAvailable = true
	} else {
		m.state.Status = StatusUpToDate
		m.state.UpdateAvailable = false
	}
	st := m.state
	m.mu.Unlock()
	m.emit(st)
	return st, nil
}

func (m *Manager) fetchGitHubRelease(ctx context.Context, apiBase, current string, includePrereleases bool) (githubRelease, bool, error) {
	base := strings.TrimRight(apiBase, "/")
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", base, RepoOwner, RepoName)
	if includePrereleases {
		endpoint = fmt.Sprintf("%s/repos/%s/%s/releases?per_page=20", base, RepoOwner, RepoName)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return githubRelease{}, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "AudioSync/"+current)
	if strings.EqualFold(req.URL.Hostname(), "api.github.com") {
		if tok := githubTokenFromEnv(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}

	resp, err := m.client.Do(req)
	if err != nil {
		return githubRelease{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return githubRelease{}, false, nil
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		rel, found, webErr := m.fetchGitHubReleaseWeb(ctx, m.webBaseURL, current, includePrereleases)
		if webErr == nil {
			return rel, found, nil
		}
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return githubRelease{}, false, fmt.Errorf("github releases: %s (%s); web fallback failed: %v", resp.Status, msg, webErr)
		}
		return githubRelease{}, false, fmt.Errorf("github releases: %s; web fallback failed: %v", resp.Status, webErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return githubRelease{}, false, fmt.Errorf("github releases: %s (%s)", resp.Status, msg)
		}
		return githubRelease{}, false, fmt.Errorf("github releases: %s", resp.Status)
	}

	if !includePrereleases {
		var rel githubRelease
		if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
			return githubRelease{}, false, err
		}
		if rel.Draft {
			return githubRelease{}, false, nil
		}
		return rel, true, nil
	}

	var releases []githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&releases); err != nil {
		return githubRelease{}, false, err
	}
	var best githubRelease
	var hasBest bool
	for _, rel := range releases {
		if rel.Draft {
			continue
		}
		if !hasBest || CompareVersions(rel.TagName, best.TagName) > 0 {
			best = rel
			hasBest = true
		}
	}
	return best, hasBest, nil
}

func githubTokenFromEnv() string {
	for _, key := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if tok := strings.TrimSpace(os.Getenv(key)); tok != "" {
			return tok
		}
	}
	return ""
}

func (m *Manager) fetchGitHubReleaseWeb(ctx context.Context, webBase, current string, includePrereleases bool) (githubRelease, bool, error) {
	base := strings.TrimRight(webBase, "/")
	if base == "" {
		base = defaultWebBaseURL
	}

	if includePrereleases {
		entries, err := fetchAtomReleases(ctx, m.client, base, current)
		if err != nil {
			return githubRelease{}, false, err
		}
		var best atomRelease
		var hasBest bool
		for _, entry := range entries {
			if !hasBest || CompareVersions(entry.Tag, best.Tag) > 0 {
				best = entry
				hasBest = true
			}
		}
		if !hasBest {
			return githubRelease{}, false, nil
		}
		return githubRelease{
			TagName:     best.Tag,
			HTMLURL:     best.HTMLURL,
			PublishedAt: best.Updated,
			Body:        htmlToPlainText(best.Content),
		}, true, nil
	}

	noRedirect := *m.client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	latestEndpoint := fmt.Sprintf("%s/%s/%s/releases/latest", base, RepoOwner, RepoName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestEndpoint, nil)
	if err != nil {
		return githubRelease{}, false, err
	}
	req.Header.Set("User-Agent", "AudioSync/"+current)

	resp, err := noRedirect.Do(req)
	if err != nil {
		return githubRelease{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return githubRelease{}, false, nil
	}

	var tag string
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		loc := resp.Header.Get("Location")
		tag = extractTagFromURLPath(loc)
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		if resp.Request != nil && resp.Request.URL != nil {
			tag = extractTagFromURLPath(resp.Request.URL.Path)
		}
	default:
		return githubRelease{}, false, fmt.Errorf("github releases web: %s", resp.Status)
	}
	if tag == "" {
		return githubRelease{}, false, fmt.Errorf("github releases web: could not determine latest tag from %s", latestEndpoint)
	}

	rel := githubRelease{
		TagName: tag,
		HTMLURL: fmt.Sprintf("%s/%s/%s/releases/tag/%s", base, RepoOwner, RepoName, url.PathEscape(tag)),
	}
	if entries, atomErr := fetchAtomReleases(ctx, m.client, base, current); atomErr == nil {
		for _, entry := range entries {
			if entry.Tag == tag || NormalizeVersion(entry.Tag) == NormalizeVersion(tag) {
				rel.PublishedAt = entry.Updated
				rel.Body = htmlToPlainText(entry.Content)
				if entry.HTMLURL != "" {
					rel.HTMLURL = entry.HTMLURL
				}
				break
			}
		}
	}
	return rel, true, nil
}

func (m *Manager) Install(ctx context.Context) (UpdateState, error) {
	m.mu.Lock()
	if m.state.Status == StatusDownloading {
		st := m.state
		m.mu.Unlock()
		return st, nil
	}
	pending := m.pending
	if pending == nil {
		st := m.state
		m.mu.Unlock()
		return st, errors.New("no self-installable update available")
	}
	m.state.Status = StatusDownloading
	m.state.DownloadedBytes = 0
	m.state.TotalBytes = 0
	m.state.ProgressPct = 0
	m.state.Error = ""
	startState := m.state
	m.mu.Unlock()

	m.emit(startState)

	var lastEmit time.Time
	lastPct := -1
	err := pending.Install(ctx, func(downloaded, total int64) {
		pct := 0
		if total > 0 {
			pct = min(100, max(0, int((downloaded*100)/total)))
		}
		now := time.Now()
		if now.Sub(lastEmit) < 150*time.Millisecond && pct-lastPct < 2 && (total <= 0 || downloaded < total) {
			return
		}
		lastEmit = now
		lastPct = pct

		m.mu.Lock()
		m.state.DownloadedBytes = downloaded
		m.state.TotalBytes = total
		m.state.ProgressPct = pct
		st := m.state
		m.mu.Unlock()
		m.emit(st)
	})

	m.mu.Lock()
	if err != nil {
		m.state.Status = StatusError
		m.state.Error = err.Error()
		st := m.state
		m.mu.Unlock()
		m.emit(st)
		return st, err
	}
	m.pending = nil
	m.state.Status = StatusReady
	m.state.ProgressPct = 100
	m.state.Error = ""
	st := m.state
	m.mu.Unlock()
	m.emit(st)
	return st, nil
}

func (m *Manager) Relaunch() {
	if m.relaunchFn != nil {
		m.relaunchFn()
	}
}
