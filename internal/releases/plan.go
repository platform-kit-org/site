package releases

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/platform-kit-org/kit/release"

	"github.com/platform-kit-org/site/internal/record"
)

// Missing is a release of a component that has no packages yet.
type Missing struct {
	Component  string `json:"component"`
	Version    string `json:"version"`
	Repository string `json:"repository"`
}

// Plan lists the releases that need packages: of the newest releases of
// each component with packages (newest of them), each one without a
// published release pkg/<component>/<version> in the site. A release that
// the API lists but that is a draft, or a tag that is not a version, needs
// nothing. The list is newest first in each component, and at most max
// long, so one run stays short. The next run takes the rest.
func (c *Client) Plan(ctx context.Context, sources []Source, site string, newest, max int) ([]Missing, error) {
	stored := map[string]bool{}
	rs, err := c.Releases(ctx, site)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if strings.HasPrefix(r.TagName, "pkg/") {
			stored[r.TagName] = true
		}
	}
	var out []Missing
	for _, src := range sources {
		if !src.Packages {
			continue
		}
		rs, err := c.Releases(ctx, src.Repository)
		if err != nil {
			return nil, err
		}
		type tagged struct {
			v   release.Version
			tag string
		}
		var vs []tagged
		for _, r := range rs {
			v, err := release.ParseVersion(r.TagName)
			if err != nil {
				continue
			}
			vs = append(vs, tagged{v, r.TagName})
		}
		sort.Slice(vs, func(i, j int) bool { return vs[i].v.Compare(vs[j].v) > 0 })
		if len(vs) > newest {
			vs = vs[:newest]
		}
		for _, t := range vs {
			if !stored[record.TagOf(src.Name, t.tag)] {
				out = append(out, Missing{Component: src.Name, Version: t.tag, Repository: src.Repository})
			}
		}
	}
	if len(out) > max {
		out = out[:max]
	}
	return out, nil
}

// History downloads the release.json of each release of a repository that
// is older than version into dir/<tag>/release.json, for the changelogs of
// the packages. A release without a valid release.json gets a warning and
// stays out.
func (c *Client) History(ctx context.Context, src Source, version, dir string) error {
	v, err := release.ParseVersion(version)
	if err != nil {
		return err
	}
	rs, err := c.Releases(ctx, src.Repository)
	if err != nil {
		return err
	}
	for _, r := range rs {
		rv, err := release.ParseVersion(r.TagName)
		if err != nil || rv.Compare(v) >= 0 {
			continue
		}
		var index GitHubAsset
		found := false
		for _, a := range r.Assets {
			if strings.HasSuffix(a.Name, "_release.json") {
				index, found = a, true
			}
		}
		if !found {
			c.warn("%s %s: no release.json; the changelog leaves it out", src.Name, r.TagName)
			continue
		}
		file := filepath.Join(dir, r.TagName, "release.json")
		if err := c.Download(ctx, index, file); err != nil {
			return err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		idx, err := ParseIndex(data)
		if err == nil && (idx.Component != src.Name || idx.Version != r.TagName) {
			err = fmt.Errorf("release.json is of %s %s", idx.Component, idx.Version)
		}
		if err != nil {
			c.warn("%s %s: %v; the changelog leaves it out", src.Name, r.TagName, err)
			_ = os.RemoveAll(filepath.Join(dir, r.TagName))
		}
	}
	return nil
}
