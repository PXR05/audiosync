package updater

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/egoist/mygo"
)

const defaultWebBaseURL = "https://github.com"

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID      string     `xml:"id"`
	Title   string     `xml:"title"`
	Updated string     `xml:"updated"`
	Links   []atomLink `xml:"link"`
	Content string     `xml:"content"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

type atomRelease struct {
	Tag     string
	HTMLURL string
	Updated string
	Content string
}

var (
	reHTMLBlockBreak = regexp.MustCompile(`(?i)</?(?:br|p|div|li|h[1-6]|tr)[^>]*>`)
	reHTMLTag        = regexp.MustCompile(`<[^>]+>`)
	reMultiNewline   = regexp.MustCompile(`\n{3,}`)
)

func htmlToPlainText(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	s = reHTMLBlockBreak.ReplaceAllString(s, "\n")
	s = reHTMLTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	joined := strings.TrimSpace(strings.Join(lines, "\n"))
	return reMultiNewline.ReplaceAllString(joined, "\n\n")
}

func extractTagFromURLPath(rawPath string) string {
	clean := rawPath
	if idx := strings.IndexAny(clean, "?#"); idx >= 0 {
		clean = clean[:idx]
	}
	const marker = "/releases/tag/"
	idx := strings.Index(clean, marker)
	if idx < 0 {
		return ""
	}
	rest := strings.Trim(clean[idx+len(marker):], "/")
	if rest == "" {
		return ""
	}
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		rest = rest[:slash]
	}
	if unescaped, err := url.PathUnescape(rest); err == nil && unescaped != "" {
		return unescaped
	}
	return rest
}

func extractEntryTag(e atomEntry) (tag string, htmlURL string) {
	for _, l := range e.Links {
		if l.Href == "" {
			continue
		}
		if t := extractTagFromURLPath(l.Href); t != "" {
			return t, l.Href
		}
		if l.Rel == "alternate" && htmlURL == "" {
			htmlURL = l.Href
		}
	}
	if e.ID != "" {
		last := path.Base(strings.TrimRight(e.ID, "/"))
		if last != "" && last != "." && last != "/" {
			if unescaped, err := url.PathUnescape(last); err == nil && unescaped != "" {
				tag = unescaped
			} else {
				tag = last
			}
		}
	}
	if tag == "" {
		tag = strings.TrimSpace(e.Title)
	}
	return tag, htmlURL
}

func isVersionTag(tag string) bool {
	norm := NormalizeVersion(tag)
	return norm != "" && norm[0] >= '0' && norm[0] <= '9'
}

func fetchAtomReleases(ctx context.Context, client *http.Client, webBase, current string) ([]atomRelease, error) {
	base := strings.TrimRight(webBase, "/")
	if base == "" {
		base = defaultWebBaseURL
	}
	endpoint := fmt.Sprintf("%s/%s/%s/releases.atom", base, RepoOwner, RepoName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/atom+xml, application/xml, text/xml")
	if current != "" {
		req.Header.Set("User-Agent", "AudioSync/"+current)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return nil, fmt.Errorf("github releases atom: %s (%s)", resp.Status, msg)
		}
		return nil, fmt.Errorf("github releases atom: %s", resp.Status)
	}

	var feed atomFeed
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&feed); err != nil {
		return nil, err
	}

	out := make([]atomRelease, 0, len(feed.Entries))
	for _, entry := range feed.Entries {
		tag, htmlURL := extractEntryTag(entry)
		if !isVersionTag(tag) {
			continue
		}
		if htmlURL == "" {
			htmlURL = fmt.Sprintf("%s/%s/%s/releases/tag/%s", base, RepoOwner, RepoName, url.PathEscape(tag))
		}
		out = append(out, atomRelease{
			Tag:     tag,
			HTMLURL: htmlURL,
			Updated: strings.TrimSpace(entry.Updated),
			Content: entry.Content,
		})
	}
	return out, nil
}

func manifestNames(goos, goarch string) []string {
	osName := strings.ToLower(strings.TrimSpace(goos))
	archName := strings.ToLower(strings.TrimSpace(goarch))
	if osName == "darwin" {
		names := []string{"update-darwin-universal.json"}
		if archName != "" && archName != "universal" {
			names = append(names, "update-darwin-"+archName+".json")
		}
		return names
	}
	return []string{"update-" + osName + "-" + archName + ".json"}
}

type prereleaseUpdateSource struct {
	webBaseURL     string
	goos           string
	goarch         string
	currentVersion string
	metaClient     *http.Client
	downloadClient *http.Client
}

func NewPrereleaseSource(webBaseURL, goos, goarch, currentVersion string, metaClient, downloadClient *http.Client) mygo.UpdateSource {
	if strings.TrimSpace(webBaseURL) == "" {
		webBaseURL = defaultWebBaseURL
	}
	if metaClient == nil {
		metaClient = http.DefaultClient
	}
	if downloadClient == nil {
		downloadClient = metaClient
	}
	return &prereleaseUpdateSource{
		webBaseURL:     strings.TrimRight(webBaseURL, "/"),
		goos:           goos,
		goarch:         goarch,
		currentVersion: currentVersion,
		metaClient:     metaClient,
		downloadClient: downloadClient,
	}
}

func (s *prereleaseUpdateSource) fetchManifestURL(ctx context.Context, endpoint string) (io.ReadCloser, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	if s.currentVersion != "" {
		req.Header.Set("User-Agent", "AudioSync/"+s.currentVersion)
	}
	resp, err := s.metaClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, resp.StatusCode, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, resp.StatusCode, nil
	}
	msg := strings.TrimSpace(string(body))
	if msg != "" {
		return nil, resp.StatusCode, fmt.Errorf("manifest %s: %s (%s)", endpoint, resp.Status, msg)
	}
	return nil, resp.StatusCode, fmt.Errorf("manifest %s: %s", endpoint, resp.Status)
}

func (s *prereleaseUpdateSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	names := manifestNames(s.goos, s.goarch)
	latestURL := func(name string) string {
		return fmt.Sprintf("%s/%s/%s/releases/latest/download/%s", s.webBaseURL, RepoOwner, RepoName, url.PathEscape(name))
	}

	if !prereleases {
		for _, name := range names {
			rc, status, err := s.fetchManifestURL(ctx, latestURL(name))
			if err != nil {
				return nil, err
			}
			if status == http.StatusOK {
				return rc, nil
			}
		}
		return nil, errors.New("no update manifest found in latest release")
	}

	entries, err := fetchAtomReleases(ctx, s.metaClient, s.webBaseURL, s.currentVersion)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return CompareVersions(entries[i].Tag, entries[j].Tag) > 0
	})

	limit := min(len(entries), 5)
	for _, entry := range entries[:limit] {
		for _, name := range names {
			u := fmt.Sprintf("%s/%s/%s/releases/download/%s/%s",
				s.webBaseURL, RepoOwner, RepoName, url.PathEscape(entry.Tag), url.PathEscape(name))
			rc, status, err := s.fetchManifestURL(ctx, u)
			if err != nil {
				return nil, err
			}
			if status == http.StatusOK {
				return rc, nil
			}
		}
	}

	for _, name := range names {
		rc, status, err := s.fetchManifestURL(ctx, latestURL(name))
		if err != nil {
			return nil, err
		}
		if status == http.StatusOK {
			return rc, nil
		}
	}
	return nil, errors.New("no update manifest found in recent releases")
}

func (s *prereleaseUpdateSource) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if s.currentVersion != "" {
		req.Header.Set("User-Agent", "AudioSync/"+s.currentVersion)
	}
	resp, err := s.downloadClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return nil, fmt.Errorf("download %s: %s (%s)", rawURL, resp.Status, msg)
		}
		return nil, fmt.Errorf("download %s: %s", rawURL, resp.Status)
	}
	return resp.Body, nil
}
