package tests

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"audiosync/internal/updater"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"v0.1.2", "0.1.2", 0},
		{"v0.2.0", "0.1.9", 1},
		{"0.1.0", "0.1.1", -1},
		{"1.0.0-alpha.1", "1.0.0-alpha.2", -1},
		{"1.0.0-beta.2", "1.0.0-beta.10", -1},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.2.3+build.45", "1.2.3", 0},
	}

	for _, tc := range tests {
		if got := updater.CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestSelectAsset(t *testing.T) {
	assets := []updater.ReleaseAsset{
		{Name: "audiosync-0.2.0-setup-amd64.exe", DownloadURL: "https://example.com/win-amd64.exe"},
		{Name: "audiosync-0.2.0-setup-arm64.exe", DownloadURL: "https://example.com/win-arm64.exe"},
		{Name: "audiosync-0.2.0-darwin-universal.dmg", DownloadURL: "https://example.com/mac.dmg"},
		{Name: "audiosync-0.2.0-windows-arm64.tar.gz", DownloadURL: "https://example.com/win-arm64.tar.gz"},
		{Name: "audiosync-0.2.0-darwin-universal.tar.gz", DownloadURL: "https://example.com/mac.tar.gz"},
		{Name: "audiosync-0.2.0-linux-amd64.deb", DownloadURL: "https://example.com/linux-amd64.deb"},
		{Name: "audiosync-0.2.0-linux-arm64.tar.gz", DownloadURL: "https://example.com/linux-arm64.tar.gz"},
	}

	cases := []struct {
		goos, goarch string
		wantName     string
		wantOK       bool
	}{
		{"windows", "amd64", "audiosync-0.2.0-setup-amd64.exe", true},
		{"windows", "arm64", "audiosync-0.2.0-setup-arm64.exe", true},
		{"darwin", "arm64", "audiosync-0.2.0-darwin-universal.dmg", true},
		{"darwin", "amd64", "audiosync-0.2.0-darwin-universal.dmg", true},
		{"linux", "amd64", "audiosync-0.2.0-linux-amd64.deb", true},
		{"linux", "arm64", "audiosync-0.2.0-linux-arm64.tar.gz", true},
	}

	for _, tc := range cases {
		got, ok := updater.SelectAsset(assets, tc.goos, tc.goarch)
		if ok != tc.wantOK || got.Name != tc.wantName {
			t.Errorf("SelectAsset(%s/%s) = (%q, %v), want (%q, %v)", tc.goos, tc.goarch, got.Name, ok, tc.wantName, tc.wantOK)
		}
	}

	if _, ok := updater.SelectAsset(nil, "windows", "amd64"); ok {
		t.Fatal("expected false for empty assets")
	}
}

func newTestManager(serverURL string) *updater.Manager {
	return updater.NewManagerWithOptions(updater.ManagerOptions{
		APIBaseURL:       serverURL,
		CurrentVersionFn: func() string { return "0.1.0" },
		GOOS:             "windows",
		GOARCH:           "amd64",
		NativeEnabledFn:  func() bool { return false },
	})
}

func TestManagerCheck_NewReleaseAvailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/PXR05/audiosync/releases/latest" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v0.2.0",
			"body":         "## Changes\n- Added updater",
			"html_url":     "https://github.com/PXR05/audiosync/releases/tag/v0.2.0",
			"published_at": "2026-12-01T12:00:00Z",
			"assets": []map[string]any{
				{"name": "audiosync-0.2.0-setup-amd64.exe", "browser_download_url": "https://example.com/setup.exe"},
			},
		})
	}))
	defer srv.Close()

	m := newTestManager(srv.URL)
	st, err := m.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if st.Status != updater.StatusAvailable || !st.UpdateAvailable {
		t.Fatalf("unexpected status: %+v", st)
	}
	if st.LatestVersion != "0.2.0" {
		t.Fatalf("LatestVersion = %q, want 0.2.0", st.LatestVersion)
	}
	if st.AssetName != "audiosync-0.2.0-setup-amd64.exe" || st.DownloadURL != "https://example.com/setup.exe" {
		t.Fatalf("unexpected asset: %+v", st)
	}
	if st.CanAutoInstall {
		t.Fatal("expected CanAutoInstall to be false")
	}
}

func TestManagerCheck_UpToDateAndNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("mode") == "404" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.1.0",
			"html_url": "https://github.com/PXR05/audiosync/releases/tag/v0.1.0",
		})
	}))
	defer srv.Close()

	m := newTestManager(srv.URL)
	st, err := m.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if st.Status != updater.StatusUpToDate || st.UpdateAvailable {
		t.Fatalf("expected up-to-date, got %+v", st)
	}

	srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv404.Close()

	m404 := newTestManager(srv404.URL)
	st404, err := m404.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("404 Check failed: %v", err)
	}
	if st404.Status != updater.StatusUpToDate || st404.UpdateAvailable {
		t.Fatalf("expected up-to-date on 404, got %+v", st404)
	}
}

func TestManagerCheck_PrereleasesAndError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/PXR05/audiosync/releases" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"tag_name": "v0.3.0-draft", "draft": true, "prerelease": true},
			{"tag_name": "v0.2.0-beta.2", "draft": false, "prerelease": true, "html_url": "https://example.com/b2"},
			{"tag_name": "v0.1.2", "draft": false, "prerelease": false, "html_url": "https://example.com/012"},
		})
	}))
	defer srv.Close()

	m := newTestManager(srv.URL)
	st, err := m.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if st.Status != updater.StatusAvailable || st.LatestVersion != "0.2.0-beta.2" {
		t.Fatalf("expected 0.2.0-beta.2, got %+v", st)
	}

	srvErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srvErr.Close()

	mErr := newTestManager(srvErr.URL)
	stErr, err := mErr.Check(context.Background(), false)
	if err == nil {
		t.Fatal("expected error")
	}
	if stErr.Status != updater.StatusError || stErr.Error == "" {
		t.Fatalf("expected StatusError with message, got %+v", stErr)
	}
}

func TestManagerCheck_RateLimitFallbackStable(t *testing.T) {
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	}))
	defer apiSrv.Close()

	var webSrv *httptest.Server
	webSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/PXR05/audiosync/releases/latest":
			http.Redirect(w, r, webSrv.URL+"/PXR05/audiosync/releases/tag/v0.3.2", http.StatusFound)
		case "/PXR05/audiosync/releases.atom":
			w.Header().Set("Content-Type", "application/atom+xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.3.2</id>
    <updated>2026-12-16T14:59:19Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/PXR05/audiosync/releases/tag/v0.3.2"/>
    <title>v0.3.2</title>
    <content type="html">&lt;p&gt;Bug fixes and improvements.&lt;/p&gt;</content>
  </entry>
</feed>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer webSrv.Close()

	m := updater.NewManagerWithOptions(updater.ManagerOptions{
		APIBaseURL:       apiSrv.URL,
		WebBaseURL:       webSrv.URL,
		CurrentVersionFn: func() string { return "0.3.0" },
		GOOS:             "windows",
		GOARCH:           "amd64",
		NativeEnabledFn:  func() bool { return false },
	})

	st, err := m.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if st.Status != updater.StatusAvailable || !st.UpdateAvailable {
		t.Fatalf("expected StatusAvailable, got %+v", st)
	}
	if st.LatestVersion != "0.3.2" {
		t.Fatalf("LatestVersion = %q, want 0.3.2", st.LatestVersion)
	}
	if !strings.HasSuffix(st.ReleaseURL, "/releases/tag/v0.3.2") {
		t.Fatalf("unexpected ReleaseURL: %q", st.ReleaseURL)
	}
	if st.PublishedAt != "2026-12-16T14:59:19Z" {
		t.Fatalf("PublishedAt = %q, want 2026-12-16T14:59:19Z", st.PublishedAt)
	}
	if st.ReleaseNotes != "Bug fixes and improvements." {
		t.Fatalf("ReleaseNotes = %q, want %q", st.ReleaseNotes, "Bug fixes and improvements.")
	}
}

func TestManagerCheck_RateLimitFallbackPrerelease(t *testing.T) {
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	}))
	defer apiSrv.Close()

	webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/PXR05/audiosync/releases.atom" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.2.9</id>
    <updated>2026-12-10T10:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/PXR05/audiosync/releases/tag/v0.2.9"/>
    <title>v0.2.9</title>
  </entry>
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.3.0-beta.2</id>
    <updated>2026-12-15T12:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/PXR05/audiosync/releases/tag/v0.3.0-beta.2"/>
    <title>v0.3.0-beta.2</title>
    <content type="html">&lt;p&gt;Beta 2&lt;/p&gt;</content>
  </entry>
</feed>`))
	}))
	defer webSrv.Close()

	m := updater.NewManagerWithOptions(updater.ManagerOptions{
		APIBaseURL:       apiSrv.URL,
		WebBaseURL:       webSrv.URL,
		CurrentVersionFn: func() string { return "0.2.9" },
		GOOS:             "windows",
		GOARCH:           "amd64",
		NativeEnabledFn:  func() bool { return false },
	})

	st, err := m.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if st.Status != updater.StatusAvailable || st.LatestVersion != "0.3.0-beta.2" {
		t.Fatalf("expected 0.3.0-beta.2 available, got %+v", st)
	}
}

func TestPrereleaseUpdateSource_AtomManifestResolution(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/PXR05/audiosync/releases.atom":
			w.Header().Set("Content-Type", "application/atom+xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.3.3</id>
    <updated>2026-12-17T14:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/PXR05/audiosync/releases/tag/v0.3.3"/>
    <title>v0.3.3</title>
  </entry>
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.3.2</id>
    <updated>2026-12-16T14:59:19Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/PXR05/audiosync/releases/tag/v0.3.2"/>
    <title>v0.3.2</title>
  </entry>
</feed>`))
		case "/PXR05/audiosync/releases/download/v0.3.3/update-windows-amd64.json":
			http.NotFound(w, r)
		case "/PXR05/audiosync/releases/download/v0.3.2/update-windows-amd64.json":
			_, _ = w.Write([]byte(`{"version":"0.3.2","url":"` + srv.URL + `/archive.tar.gz","size":11,"signature":"sig"}`))
		case "/archive.tar.gz":
			_, _ = w.Write([]byte("hello-world"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	src := updater.NewPrereleaseSource(srv.URL, "windows", "amd64", "0.3.1", srv.Client(), srv.Client())
	rc, err := src.Manifest(context.Background(), true)
	if err != nil {
		t.Fatalf("Manifest failed: %v", err)
	}
	defer rc.Close()

	manifestBytes, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll manifest failed: %v", err)
	}
	if !strings.Contains(string(manifestBytes), `"version":"0.3.2"`) {
		t.Fatalf("expected v0.3.2 manifest after v0.3.3 404, got: %s", manifestBytes)
	}

	dl, err := src.Open(context.Background(), srv.URL+"/archive.tar.gz")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer dl.Close()

	got, err := io.ReadAll(dl)
	if err != nil {
		t.Fatalf("ReadAll download failed: %v", err)
	}
	if string(got) != "hello-world" {
		t.Fatalf("downloaded = %q, want hello-world", string(got))
	}
}
