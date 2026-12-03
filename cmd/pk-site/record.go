package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/platform-kit-org/site/internal/record"
	"github.com/platform-kit-org/site/internal/site"
)

// runRecord writes the record of the packages of one release and the text
// of the release of the site. The job store of the workflow packages runs
// it after the jobs verify, package, sign and test.
func runRecord(args []string, stdout io.Writer) error {
	fs := flags("record")
	index := fs.String("release", "", "release.json of the release")
	files := fs.String("files", "", "the folder with the signed files of the release of the site")
	builds := fs.String("builds", "", "the folder with the result.env of each build, as <format>-<arch>.env")
	tests := fs.String("tests", "", "the folder with the result of each install test (*.json)")
	verify := fs.String("verify", "", "verify.env of packaging/verify.sh")
	signing := fs.String("signing", "", "the fingerprint of the package subkey")
	commit := fs.String("site", "", "the commit of the site that built the packages")
	runURL := fs.String("run", "", "the address of the workflow run")
	out := fs.String("out", "", "the folder for the record and notes.md")
	snapshot := fs.Bool("snapshot", false, "accept release.json of a snapshot, for a test")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := need(map[string]string{"release": *index, "files": *files, "builds": *builds, "tests": *tests, "verify": *verify, "signing": *signing, "out": *out}); err != nil {
		return err
	}
	idx, err := readIndex(*index, *snapshot)
	if err != nil {
		return err
	}
	r := &record.Record{
		Format: record.Format, Component: idx.Component, Repository: idx.Repository,
		Version: idx.Version, Tag: record.TagOf(idx.Component, idx.Version),
		Date: time.Now().UTC().Truncate(time.Second), Site: *commit, Run: *runURL, Signing: *signing,
	}
	for _, a := range idx.Assets {
		if a.Kind == "source" {
			r.Source = record.Source{Archive: a.Name, SHA256: a.SHA256, Commit: idx.Commit}
		}
	}
	v, err := record.ReadEnv(*verify)
	if err != nil {
		return err
	}
	if r.Verify.Date, err = time.Parse(time.RFC3339, v["date"]); err != nil {
		return fmt.Errorf("%s: date: %w", *verify, err)
	}
	r.Verify.Workflow, r.Verify.Signature = v["workflow"], v["signature"]
	r.Verify.ReleaseAttestation = v["release_attestation"] == "true"

	if r.Files, err = record.ScanFiles(*files); err != nil {
		return err
	}
	for _, format := range []string{"deb", "rpm"} {
		var b record.Build
		found := false
		for _, arch := range []string{"amd64", "arm64"} {
			env, err := record.ReadEnv(filepath.Join(*builds, format+"-"+arch+".env"))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			pkg := ""
			for _, f := range r.Files {
				if f.Kind == format && f.Arch == arch {
					pkg = f.Name
				}
			}
			if pkg == "" {
				return fmt.Errorf("the build %s %s has no package in %s", format, arch, *files)
			}
			if !found {
				b, found = record.BuildOf(env), true
			}
		}
		if !found {
			return fmt.Errorf("%s has no result of a %s build", *builds, format)
		}
		if format == "deb" {
			r.Deb = b
		} else {
			r.RPM = b
		}
	}
	results, err := filepath.Glob(filepath.Join(*tests, "*.json"))
	if err != nil {
		return err
	}
	if r.Tests, err = record.ReadTests(results); err != nil {
		return err
	}
	if len(r.Tests) == 0 {
		return fmt.Errorf("%s has no result of an install test", *tests)
	}
	for _, t := range r.Tests {
		if !t.Passed {
			return fmt.Errorf("the install test in %s %s did not pass", t.System, t.Arch)
		}
	}
	if err := r.Check(); err != nil {
		return err
	}
	data, err := record.Marshal(r)
	if err != nil {
		return err
	}
	notes, err := record.Notes(r, site.Origin)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	name := record.FileName(idx.Component, idx.Number)
	if err := os.WriteFile(filepath.Join(*out, name), data, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*out, "notes.md"), []byte(notes), 0o644); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "record=%s\ntag=%s\n", name, r.Tag)
	return err
}
