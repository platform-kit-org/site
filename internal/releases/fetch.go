package releases

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/platform-kit-org/kit/release"

	"github.com/platform-kit-org/site/internal/record"
)

// Client reads releases from the REST API of GitHub.
type Client struct {
	// API is the address of the API, https://api.github.com without the
	// last slash.
	API   string
	Token string
	HTTP  *http.Client
	// Warn gets a message for each release that the site leaves out.
	Warn func(format string, args ...any)
}

// NewClient returns a client of api.github.com with the token.
func NewClient(token string) *Client {
	return &Client{API: "https://api.github.com", Token: token, HTTP: &http.Client{Timeout: 2 * time.Minute}}
}

// GitHubRelease is a release as the API returns it.
type GitHubRelease struct {
	TagName    string        `json:"tag_name"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Immutable  bool          `json:"immutable"`
	HTMLURL    string        `json:"html_url"`
	Published  time.Time     `json:"published_at"`
	Assets     []GitHubAsset `json:"assets"`
}

// GitHubAsset is a file of a release as the API returns it.
type GitHubAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// Asset returns the file with the name, or false.
func (r GitHubRelease) Asset(name string) (GitHubAsset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return GitHubAsset{}, false
}

func (c *Client) warn(format string, args ...any) {
	if c.Warn != nil {
		c.Warn(format, args...)
	}
}

func (c *Client) get(ctx context.Context, u string, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" && strings.HasPrefix(u, c.API) {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	return resp, nil
}

// Releases lists the published releases of a repository, newest first.
func (c *Client) Releases(ctx context.Context, repository string) ([]GitHubRelease, error) {
	var all []GitHubRelease
	for page := 1; ; page++ {
		u := fmt.Sprintf("%s/repos/%s/releases?per_page=100&page=%d", c.API, repository, page)
		resp, err := c.get(ctx, u, "application/vnd.github+json")
		if err != nil {
			return nil, err
		}
		var batch []GitHubRelease
		err = json.NewDecoder(resp.Body).Decode(&batch)
		_ = resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", u, err)
		}
		for _, r := range batch {
			if !r.Draft {
				all = append(all, r)
			}
		}
		if len(batch) < 100 {
			return all, nil
		}
	}
}

// Download writes the file of a release to a path. The limit stops a file
// that is larger than the API said.
func (c *Client) Download(ctx context.Context, a GitHubAsset, file string) error {
	resp, err := c.get(ctx, a.URL, "application/octet-stream")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, a.Size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if a.Size > 0 && n != a.Size {
		return fmt.Errorf("%s: %d bytes, not %d", a.Name, n, a.Size)
	}
	return nil
}

// Source is a component whose releases the site reads.
type Source struct {
	Name       string
	Repository string
	// Packages is true when the site builds packages of each release.
	Packages bool
}

// Fetch writes the data folder: release.json, github.json and the VEX file
// of the release day of each release of each component, and the record of
// the packages from the releases pkg/<component>/<version> of the site. A
// release without release.json, or with one that does not match the
// schema, gets a warning and no page.
func (c *Client) Fetch(ctx context.Context, sources []Source, site, dir string) error {
	records := map[string]GitHubRelease{}
	if site != "" {
		rs, err := c.Releases(ctx, site)
		if err != nil {
			return err
		}
		for _, r := range rs {
			if strings.HasPrefix(r.TagName, "pkg/") {
				records[r.TagName] = r
			}
		}
	}
	for _, src := range sources {
		rs, err := c.Releases(ctx, src.Repository)
		if err != nil {
			return err
		}
		for _, gr := range rs {
			if _, err := release.ParseVersion(gr.TagName); err != nil {
				c.warn("%s: the tag %q is not a version; the release gets no page", src.Name, gr.TagName)
				continue
			}
			if err := c.fetchRelease(ctx, src, gr, records, dir); err != nil {
				c.warn("%s %s: %v; the release gets no page", src.Name, gr.TagName, err)
				_ = os.RemoveAll(filepath.Join(dir, "releases", src.Name, gr.TagName))
				_ = os.RemoveAll(filepath.Join(dir, "packages", src.Name, gr.TagName))
			}
		}
	}
	return nil
}

func (c *Client) fetchRelease(ctx context.Context, src Source, gr GitHubRelease, records map[string]GitHubRelease, dir string) error {
	var index GitHubAsset
	found := false
	for _, a := range gr.Assets {
		if strings.HasSuffix(a.Name, "_release.json") {
			index, found = a, true
		}
	}
	if !found {
		return fmt.Errorf("no release.json")
	}
	base := filepath.Join(dir, "releases", src.Name, gr.TagName)
	file := filepath.Join(base, "release.json")
	if err := c.Download(ctx, index, file); err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	idx, err := ParseIndex(data)
	if err != nil {
		return err
	}
	if idx.Component != src.Name || idx.Repository != src.Repository || idx.Version != gr.TagName {
		return fmt.Errorf("release.json is of %s %s in %s", idx.Component, idx.Version, idx.Repository)
	}
	facts, err := json.MarshalIndent(GitHub{URL: gr.HTMLURL, Published: gr.Published, Immutable: gr.Immutable}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(base, "github.json"), append(facts, '\n'), 0o644); err != nil {
		return err
	}
	if idx.Evidence.OpenVEX != "" {
		if a, ok := gr.Asset(idx.Evidence.OpenVEX); ok {
			if err := c.Download(ctx, a, filepath.Join(base, "openvex.json")); err != nil {
				return err
			}
		}
	}
	if !src.Packages {
		return nil
	}
	tag := record.TagOf(src.Name, gr.TagName)
	site, ok := records[tag]
	if !ok {
		return nil
	}
	a, ok := site.Asset(record.FileName(src.Name, idx.Number))
	if !ok {
		c.warn("%s has no record of the packages", tag)
		return nil
	}
	return c.Download(ctx, a, filepath.Join(dir, "packages", src.Name, gr.TagName, "packages.json"))
}
