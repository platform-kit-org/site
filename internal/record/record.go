// Package record is the record of the packages of one release: what the
// site checked, which packages it built, and the result of each install
// test. The workflow packages writes it as <component>_<number>_packages.json
// into the release pkg/<component>/<version> of this repository. The pages
// read it.
package record

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"time"
)

// Format is the version of the format of the record.
const Format = 1

// Record is the record of the packages of one release.
type Record struct {
	Format     int    `json:"format"`
	Component  string `json:"component"`
	Repository string `json:"repository"`
	// Version is the tag of the release, for example v0.2.0.
	Version string `json:"version"`
	// Tag is the tag of the release of the site, pkg/<component>/<version>.
	Tag string `json:"tag"`
	// Date is the time when the site built the packages.
	Date time.Time `json:"date"`
	// Site is the commit of this repository that built the packages.
	Site string `json:"site"`
	// Run is the address of the workflow run.
	Run    string `json:"run"`
	Source Source `json:"source"`
	Verify Verify `json:"verify"`
	Deb    Build  `json:"deb"`
	RPM    Build  `json:"rpm"`
	// Signing is the fingerprint of the package subkey that signed the
	// RPMs and SHA256SUMS.
	Signing string `json:"signing"`
	Files   []File `json:"files"`
	Tests   []Test `json:"tests"`
}

// Source is the source archive of the release.
type Source struct {
	Archive string `json:"archive"`
	SHA256  string `json:"sha256"`
	Commit  string `json:"commit"`
}

// Verify is what the site checked before it built the packages.
type Verify struct {
	Date time.Time `json:"date"`
	// Workflow is the workflow that signed the provenance, with its commit,
	// for example platform-kit-org/kit/.github/workflows/release.yml@<commit>.
	Workflow string `json:"workflow"`
	// Signature is the fingerprint of the key that signed checksums.txt.
	Signature string `json:"signature"`
	// ReleaseAttestation is true when gh release verify passed.
	ReleaseAttestation bool `json:"release_attestation"`
}

// Build tells how the packages of one format were made.
type Build struct {
	// Version is the version of the package, for example 0.2.0-1 or
	// 0.2.0-1.fc45.
	Version string `json:"version"`
	// Image is the container of the build, for example debian:latest, and
	// System the system in it, for example Debian 13.
	Image  string `json:"image"`
	System string `json:"system"`
	// Go is the Go release of the build, and GoFrom its source: the
	// distribution, or go.dev.
	Go     string `json:"go"`
	GoFrom string `json:"go_from"`
	// Lint is the result of lintian or rpmlint, in one sentence.
	Lint string `json:"lint"`
}

// File is one file of the release of the site.
type File struct {
	Name string `json:"name"`
	// Kind is deb, rpm, dsc, orig, debian, srpm, sums, signature or
	// provenance.
	Kind   string `json:"kind"`
	Arch   string `json:"arch,omitempty"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256,omitempty"`
}

// Test is one install test.
type Test struct {
	// System is the system in the image, for example Ubuntu 26.04.
	System string `json:"system"`
	Image  string `json:"image"`
	Arch   string `json:"arch"`
	// Package is the name and the version of the installed package.
	Package string `json:"package"`
	// Output is the first line of <program> version.
	Output string `json:"output"`
	Passed bool   `json:"passed"`
}

var (
	shaRE  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	kinds  = map[string]bool{"deb": true, "rpm": true, "dsc": true, "orig": true, "debian": true, "srpm": true, "sums": true, "signature": true, "provenance": true}
	archRE = regexp.MustCompile(`^(amd64|arm64)?$`)
)

// Parse reads a record and checks it.
func Parse(data []byte) (*Record, error) {
	var r Record
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("record: %w", err)
	}
	if err := r.Check(); err != nil {
		return nil, err
	}
	return &r, nil
}

// Read reads a record from a file.
func Read(file string) (*Record, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	r, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return r, nil
}

// Check checks the fields of a record.
func (r *Record) Check() error {
	switch {
	case r.Format != Format:
		return fmt.Errorf("record: the format is %d, not %d", r.Format, Format)
	case r.Component == "" || r.Version == "":
		return fmt.Errorf("record: the component or the version is empty")
	case r.Tag != TagOf(r.Component, r.Version):
		return fmt.Errorf("record: the tag is %q, not %q", r.Tag, TagOf(r.Component, r.Version))
	case !shaRE.MatchString(r.Source.SHA256):
		return fmt.Errorf("record: the digest of the source archive is not SHA-256")
	}
	for _, f := range r.Files {
		if !kinds[f.Kind] {
			return fmt.Errorf("record: %s: the kind %q is not known", f.Name, f.Kind)
		}
		if !archRE.MatchString(f.Arch) {
			return fmt.Errorf("record: %s: the architecture %q is not known", f.Name, f.Arch)
		}
		if f.SHA256 != "" && !shaRE.MatchString(f.SHA256) {
			return fmt.Errorf("record: %s: the digest is not SHA-256", f.Name)
		}
	}
	return nil
}

// Marshal writes a record as indented JSON with a last newline.
func Marshal(r *Record) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// TagOf is the tag of the release of the site for a release of a component.
func TagOf(component, version string) string { return "pkg/" + component + "/" + version }

// FileName is the name of the record in the release of the site.
func FileName(component, number string) string { return component + "_" + number + "_packages.json" }

// Packages returns the binary packages, in the order deb amd64, deb arm64,
// rpm amd64, rpm arm64.
func (r *Record) Packages() []File {
	var out []File
	for _, kind := range []string{"deb", "rpm"} {
		for _, arch := range []string{"amd64", "arm64"} {
			for _, f := range r.Files {
				if f.Kind == kind && f.Arch == arch {
					out = append(out, f)
				}
			}
		}
	}
	return out
}

// TestsOf returns the install tests of a package format and an
// architecture: deb for Debian and Ubuntu, rpm for Fedora.
func (r *Record) TestsOf(kind, arch string) []Test {
	var out []Test
	for _, t := range r.Tests {
		if t.Arch != arch {
			continue
		}
		fedora := len(t.Image) >= 6 && t.Image[:6] == "fedora"
		if (kind == "rpm") == fedora {
			out = append(out, t)
		}
	}
	return out
}
