// Package releases is the set of the releases that the site shows: the
// release.json of each release of each component (the contract of kit), the
// facts of GitHub, the VEX file of the release day, the record of the
// packages, and the VEX file of today.
//
// The data folder has one file for each fact:
//
//	releases/<component>/<version>/release.json   the index of the release
//	releases/<component>/<version>/github.json    the facts of the GitHub release
//	releases/<component>/<version>/openvex.json   the VEX file of the release day
//	packages/<component>/<version>/packages.json  the record of the packages
//	vex/<component>.openvex.json                  the VEX file of today
//
// pk-site fetch writes the first four from GitHub. The workflow packages
// copies the VEX files from the branch vex.
package releases

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/platform-kit-org/kit/release"

	"github.com/platform-kit-org/site/internal/openvex"
	"github.com/platform-kit-org/site/internal/record"
)

// Release is one release of a component.
type Release struct {
	Index   *release.Index
	Version release.Version
	GitHub  GitHub
	// DayVEX is the VEX file of the release day, or nil.
	DayVEX *openvex.Doc
	// Packages is the record of the packages, or nil.
	Packages *record.Record
}

// GitHub are the facts of the GitHub release.
type GitHub struct {
	URL       string    `json:"html_url"`
	Published time.Time `json:"published_at"`
	Immutable bool      `json:"immutable"`
}

// Date is the day of the release: the time of the publication, or the time
// of release.json.
func (r *Release) Date() time.Time {
	if !r.GitHub.Published.IsZero() {
		return r.GitHub.Published.UTC()
	}
	return r.Index.Date.UTC()
}

// Asset returns the first file of the release of a kind and an
// architecture ("" for any).
func (r *Release) Asset(kind, arch string) (release.Asset, bool) {
	for _, a := range r.Index.Assets {
		if a.Kind == kind && (arch == "" || a.Arch == arch) {
			return a, true
		}
	}
	return release.Asset{}, false
}

// Product is the identifier of the release in the VEX file of today.
func (r *Release) Product() string {
	return openvex.ProductID(r.Index.Repository, r.Index.Version)
}

// Set is all releases of all components.
type Set struct {
	// Releases holds the releases of each component, newest first.
	Releases map[string][]*Release
	// Daily holds the VEX file of today of each component.
	Daily map[string]*openvex.Doc
}

// Of returns the releases of a component, newest first.
func (s *Set) Of(component string) []*Release { return s.Releases[component] }

// All returns all releases, newest first by date.
func (s *Set) All() []*Release {
	var out []*Release
	for _, rs := range s.Releases {
		out = append(out, rs...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		di, dj := out[i].Date(), out[j].Date()
		if !di.Equal(dj) {
			return di.After(dj)
		}
		if out[i].Index.Component != out[j].Index.Component {
			return out[i].Index.Component < out[j].Index.Component
		}
		return out[i].Version.Compare(out[j].Version) > 0
	})
	return out
}

// Newest returns the newest release of a component that is not a
// pre-release, and the newest pre-release above it.
func (s *Set) Newest(component string) (stable, pre *Release) {
	for _, r := range s.Of(component) {
		if r.Version.Prerelease() {
			if stable == nil && pre == nil {
				pre = r
			}
			continue
		}
		return r, pre
	}
	return nil, pre
}

// Published returns the n newest releases of a component that have
// packages. Their packages are in the repositories of the site.
func (s *Set) Published(component string, n int) []*Release {
	var out []*Release
	for _, r := range s.Of(component) {
		if r.Packages != nil && len(out) < n {
			out = append(out, r)
		}
	}
	return out
}

// Empty returns a set with no release.
func Empty() *Set {
	return &Set{Releases: map[string][]*Release{}, Daily: map[string]*openvex.Doc{}}
}

// Load reads the data folder for the components. A missing folder gives an
// empty set. A release whose release.json does not match the schema of kit,
// or names another component, is an error.
func Load(dir string, components []string) (*Set, error) {
	s := Empty()
	for _, name := range components {
		base := filepath.Join(dir, "releases", name)
		entries, err := os.ReadDir(base)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			r, err := loadRelease(dir, name, e.Name())
			if err != nil {
				return nil, err
			}
			s.Releases[name] = append(s.Releases[name], r)
		}
		sort.Slice(s.Releases[name], func(i, j int) bool {
			return s.Releases[name][i].Version.Compare(s.Releases[name][j].Version) > 0
		})
		daily := filepath.Join(dir, "vex", name+".openvex.json")
		if _, err := os.Stat(daily); err == nil {
			d, err := openvex.Read(daily)
			if err != nil {
				return nil, err
			}
			s.Daily[name] = d
		}
	}
	return s, nil
}

func loadRelease(dir, component, version string) (*Release, error) {
	base := filepath.Join(dir, "releases", component, version)
	file := filepath.Join(base, "release.json")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	idx, err := ParseIndex(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if idx.Component != component || idx.Version != version {
		return nil, fmt.Errorf("%s: the file is %s %s, not %s %s", file, idx.Component, idx.Version, component, version)
	}
	v, err := release.ParseVersion(idx.Version)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	r := &Release{Index: idx, Version: v}
	if data, err := os.ReadFile(filepath.Join(base, "github.json")); err == nil {
		if err := json.Unmarshal(data, &r.GitHub); err != nil {
			return nil, fmt.Errorf("%s: github.json: %w", base, err)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "openvex.json")); err == nil {
		if r.DayVEX, err = openvex.Read(filepath.Join(base, "openvex.json")); err != nil {
			return nil, err
		}
	}
	pkgFile := filepath.Join(dir, "packages", component, version, "packages.json")
	if _, err := os.Stat(pkgFile); err == nil {
		if r.Packages, err = record.Read(pkgFile); err != nil {
			return nil, err
		}
		if r.Packages.Component != component || r.Packages.Version != version {
			return nil, fmt.Errorf("%s: the record is of %s %s", pkgFile, r.Packages.Component, r.Packages.Version)
		}
	}
	return r, nil
}

// ParseIndex checks release.json against the schema of kit and reads it.
func ParseIndex(data []byte) (*release.Index, error) {
	if err := release.ValidateIndexJSON(data); err != nil {
		return nil, err
	}
	var idx release.Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, err
	}
	if idx.Build.Snapshot {
		return nil, fmt.Errorf("release.json of %s %s is of a snapshot; a snapshot is never published", idx.Component, idx.Version)
	}
	return &idx, nil
}
