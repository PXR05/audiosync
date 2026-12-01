package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"cymatic-sync/internal/updater"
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
