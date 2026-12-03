package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/platform-kit-org/kit/release"

	"github.com/platform-kit-org/site/internal/packaging"
	"github.com/platform-kit-org/site/internal/releases"
	"github.com/platform-kit-org/site/internal/site"
)

// runPackage writes the Debian or the RPM source of the package of one
// release. packaging/build.sh runs it, then the tools of the distribution
// in a container.
func runPackage(args []string, stdout io.Writer) error {
	fs := flags("package")
	format := fs.String("format", "", "deb or rpm")
	index := fs.String("release", "", "release.json of the release")
	source := fs.String("source", "", "the source archive of the release")
	history := fs.String("history", "", "a folder with a folder <version>/release.json for each older release, for the changelog")
	dir := fs.String("packaging", "packaging", "the folder packaging/ of the site")
	out := fs.String("out", "", "the folder for the source of the package")
	snapshot := fs.Bool("snapshot", false, "accept release.json of a snapshot (mise run release:snapshot), for a test")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := need(map[string]string{"format": *format, "release": *index, "source": *source, "out": *out}); err != nil {
		return err
	}
	if *format != "deb" && *format != "rpm" {
		return fmt.Errorf("--format is deb or rpm, not %q", *format)
	}
	idx, err := readIndex(*index, *snapshot)
	if err != nil {
		return err
	}
	catalog, err := site.Components()
	if err != nil {
		return err
	}
	comp, ok := catalog.Get(idx.Component)
	if !ok || !comp.Packages {
		return fmt.Errorf("%s is not a component with packages", idx.Component)
	}
	if idx.Repository != comp.Repository {
		return fmt.Errorf("release.json names %s, but %s is in %s", idx.Repository, comp.Name, comp.Repository)
	}
	if err := checkSource(idx, *source); err != nil {
		return err
	}
	src, err := packaging.ReadSource(*source)
	if err != nil {
		return err
	}
	m, err := packaging.ReadMap(filepath.Join(*dir, "relations.yaml"))
	if err != nil {
		return err
	}
	maintainer, err := os.ReadFile(filepath.Join(*dir, "maintainer"))
	if err != nil {
		return err
	}
	in := packaging.Input{
		Index: idx, Archive: *source, Source: src, Dir: *dir, Map: m,
		Maintainer: strings.TrimSpace(string(maintainer)), Components: names(catalog),
	}
	if *history != "" {
		if in.History, err = readHistory(*history, *snapshot); err != nil {
			return err
		}
	}
	minor, full := in.GoMinimum()
	fmt.Fprintf(stdout, "name=%s\nnumber=%s\ncommit=%s\ngo=%s\ngo_minor=%s\n", idx.Component, idx.Number, idx.Commit, full, minor)
	if *format == "deb" {
		d, err := packaging.PrepareDeb(in, *out)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "version=%s\nsource=%s\n", packaging.DebVersion(idx.Number), d)
		return nil
	}
	spec, err := packaging.PrepareRPM(in, *out)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "version=%s\nspec=%s\n", packaging.Upstream(idx.Number), spec)
	return nil
}

// readIndex reads release.json. A snapshot passes only with allowSnapshot.
func readIndex(file string, allowSnapshot bool) (*release.Index, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if allowSnapshot {
		if err := release.ValidateIndexJSON(data); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		var idx release.Index
		return &idx, json.Unmarshal(data, &idx)
	}
	idx, err := releases.ParseIndex(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return idx, nil
}

func readHistory(dir string, allowSnapshot bool) ([]*release.Index, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*", "release.json"))
	if err != nil {
		return nil, err
	}
	var out []*release.Index
	for _, f := range files {
		idx, err := readIndex(f, allowSnapshot)
		if err != nil {
			return nil, err
		}
		out = append(out, idx)
	}
	return out, nil
}

// checkSource checks the source archive against the digest in release.json.
func checkSource(idx *release.Index, file string) error {
	var want string
	for _, a := range idx.Assets {
		if a.Kind == "source" {
			if a.Name != filepath.Base(file) {
				return fmt.Errorf("the source archive of %s %s is %s, not %s", idx.Component, idx.Version, a.Name, filepath.Base(file))
			}
			want = a.SHA256
		}
	}
	if want == "" {
		return fmt.Errorf("release.json of %s %s names no source archive with a digest", idx.Component, idx.Version)
	}
	got, err := sha256File(file)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s: the SHA-256 is %s, but release.json says %s", file, got, want)
	}
	return nil
}

func sha256File(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// runCheck checks release.json against the component, the version and the
// repository that the workflow expects. packaging/verify.sh runs it.
func runCheck(args []string, stdout io.Writer) error {
	fs := flags("check")
	index := fs.String("release", "", "release.json of the release")
	component := fs.String("component", "", "the component")
	version := fs.String("version", "", "the tag of the release")
	repository := fs.String("repository", "", "the repository, owner/name")
	snapshot := fs.Bool("snapshot", false, "accept release.json of a snapshot, for a test")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := need(map[string]string{"release": *index, "component": *component, "version": *version, "repository": *repository}); err != nil {
		return err
	}
	idx, err := readIndex(*index, *snapshot)
	if err != nil {
		return err
	}
	catalog, err := site.Components()
	if err != nil {
		return err
	}
	comp, ok := catalog.Get(*component)
	switch {
	case !ok || !comp.Packages:
		return fmt.Errorf("%s is not a component with packages", *component)
	case comp.Repository != *repository:
		return fmt.Errorf("%s is in %s, not in %s", comp.Name, comp.Repository, *repository)
	case idx.Component != *component || idx.Version != *version || idx.Repository != *repository:
		return fmt.Errorf("%s is of %s %s in %s, not of %s %s in %s", *index, idx.Component, idx.Version, idx.Repository, *component, *version, *repository)
	}
	_, err = fmt.Fprintf(stdout, "number=%s\n", idx.Number)
	return err
}
