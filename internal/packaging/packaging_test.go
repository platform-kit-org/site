package packaging

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/platform-kit-org/kit/release"
)

var update = flag.Bool("update", false, "write the golden files again")

func TestVersions(t *testing.T) {
	for _, c := range []struct{ number, upstream, deb string }{
		{"0.2.0", "0.2.0", "0.2.0-1"},
		{"0.2.0-rc.1", "0.2.0~rc.1", "0.2.0~rc.1-1"},
		{"1.0.0-alpha.2", "1.0.0~alpha.2", "1.0.0~alpha.2-1"},
	} {
		assert.Equal(t, c.upstream, Upstream(c.number), c.number)
		assert.Equal(t, c.deb, DebVersion(c.number), c.number)
	}
}

func testMap(t *testing.T) Map {
	t.Helper()
	m, err := ReadMap(filepath.Join("..", "..", "packaging", "relations.yaml"))
	require.NoError(t, err)
	return m
}

func TestResolve(t *testing.T) {
	m := testMap(t)
	p := &release.Packaging{
		Requires: []release.Relation{{Name: "pk-lab", Version: ">= 0.2.0-rc.1"}},
		Recommends: []release.Relation{
			{Name: "qemu-system", Version: ">= 6.2"},
			{Name: "uefi-firmware"},
			{Name: "curl", Version: "> 7.86"},
		},
	}
	components := []string{"pk-lab", "pk-metal"}
	for _, c := range []struct {
		dist, arch string
		want       Relations
	}{
		{"deb", "amd64", Relations{
			Requires:   []string{"pk-lab (>= 0.2.0~rc.1)"},
			Recommends: []string{"qemu-system-x86 (>= 1:6.2)", "ovmf", "curl (>> 7.86)"},
		}},
		{"deb", "arm64", Relations{
			Requires:   []string{"pk-lab (>= 0.2.0~rc.1)"},
			Recommends: []string{"qemu-system-arm (>= 1:6.2)", "qemu-efi-aarch64", "curl (>> 7.86)"},
		}},
		{"rpm", "amd64", Relations{
			Requires:   []string{"pk-lab >= 0.2.0~rc.1"},
			Recommends: []string{"qemu-system-x86-core >= 2:6.2", "edk2-ovmf", "curl > 7.86"},
		}},
		{"rpm", "arm64", Relations{
			Requires:   []string{"pk-lab >= 0.2.0~rc.1"},
			Recommends: []string{"qemu-system-aarch64-core >= 2:6.2", "edk2-aarch64", "curl > 7.86"},
		}},
	} {
		got, err := m.Resolve(p, c.dist, c.arch, components)
		require.NoError(t, err)
		assert.Equal(t, c.want, got, "%s %s", c.dist, c.arch)
	}

	_, err := m.Resolve(&release.Packaging{Requires: []release.Relation{{Name: "kind"}}}, "deb", "amd64", components)
	require.ErrorContains(t, err, `no package for "kind"`)
	_, err = m.Resolve(&release.Packaging{Requires: []release.Relation{{Name: "curl", Version: "~> 7"}}}, "deb", "amd64", components)
	require.ErrorContains(t, err, "is not '<operator> <version>'")
}

func TestReadMapRefusesAMissingArchitecture(t *testing.T) {
	file := filepath.Join(t.TempDir(), "relations.yaml")
	require.NoError(t, os.WriteFile(file, []byte("qemu-system:\n  deb: {amd64: qemu-system-x86}\n  rpm: {name: qemu}\n"), 0o644))
	_, err := ReadMap(file)
	require.ErrorContains(t, err, "qemu-system has no name for arm64")

	require.NoError(t, os.WriteFile(file, []byte("curl:\n  deb: {name: curl, version: 1}\n"), 0o644))
	_, err = ReadMap(file)
	require.ErrorContains(t, err, "field version not found")
}

// writeArchive packs the folder testdata/source into a source archive, as
// the release workflow of kit writes it.
func writeArchive(t *testing.T, top, name string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	f, err := os.Create(file)
	require.NoError(t, err)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	root := filepath.Join("testdata", "source")
	var paths []string
	require.NoError(t, filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
		require.NoError(t, err)
		paths = append(paths, p)
		return nil
	}))
	sort.Strings(paths)
	for _, p := range paths {
		rel, err := filepath.Rel(root, p)
		require.NoError(t, err)
		info, err := os.Stat(p)
		require.NoError(t, err)
		h := &tar.Header{Name: filepath.ToSlash(rel), ModTime: time.Unix(1764547200, 0), Mode: 0o644, Typeflag: tar.TypeReg, Size: info.Size()}
		if info.IsDir() {
			h.Name += "/"
			h.Mode, h.Typeflag, h.Size = 0o755, tar.TypeDir, 0
		}
		require.NoError(t, tw.WriteHeader(h))
		if !info.IsDir() {
			data, err := os.ReadFile(p)
			require.NoError(t, err)
			_, err = tw.Write(data)
			require.NoError(t, err)
		}
	}
	// go.mod is not a file of testdata: kit:check allows one Go module in
	// the repository.
	gomod := []byte(goMod)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: top + "/go.mod", ModTime: time.Unix(1764547200, 0), Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(gomod))}))
	_, err = tw.Write(gomod)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, f.Close())
	return file
}

const goMod = `module github.com/platform-kit-org/lab

go 1.26.5

require (
	example.com/a v1.2.0
	example.com/b v0.0.0-20260101000000-abcdef123456
	example.com/c v2.0.0-rc.1
)
`

func TestReadSource(t *testing.T) {
	s, err := ReadSource(writeArchive(t, "pk-lab-0.1.2", "pk-lab_0.1.2_source.tar.gz"))
	require.NoError(t, err)
	assert.Equal(t, "pk-lab-0.1.2", s.Top)
	assert.Equal(t, "1.26.5", s.Go)
	assert.Equal(t, []Module{
		{"example.com/a", "v1.2.0"},
		{"example.com/b", "v0.0.0-20260101000000-abcdef123456"},
		{"example.com/c", "v2.0.1"},
	}, s.Modules)
	var paths []string
	for _, l := range s.Licenses {
		paths = append(paths, l.Path+" "+l.Expression())
	}
	// license.go is code: it is not a license file.
	assert.Equal(t, []string{
		"LICENSE Apache-2.0",
		"vendor/example.com/a/LICENSE MIT",
		"vendor/example.com/b/LICENSE MIT",
		"vendor/example.com/c/LICENSE.md BSD-3-Clause",
	}, paths)
	assert.Equal(t, []string{"2024 The authors of a"}, s.Licenses[1].Copyright)
	require.Len(t, s.Notices, 1)
	assert.Equal(t, "vendor/example.com/b/NOTICE", s.Notices[0].Path)
	assert.Equal(t, []string{"Apache-2.0", "BSD-3-Clause", "MIT"}, s.LicenseIDs())
	m, ok := s.ModuleOf("vendor/example.com/c/LICENSE.md")
	assert.True(t, ok)
	assert.Equal(t, "example.com/c", m.Path)
}

func readIndex(t *testing.T, version string) *release.Index {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "releases", "pk-lab", version, "release.json"))
	require.NoError(t, err)
	require.NoError(t, release.ValidateIndexJSON(data))
	var idx release.Index
	require.NoError(t, json.Unmarshal(data, &idx))
	return &idx
}

func testInput(t *testing.T) Input {
	t.Helper()
	archive := writeArchive(t, "pk-lab-0.1.2", "pk-lab_0.1.2_source.tar.gz")
	src, err := ReadSource(archive)
	require.NoError(t, err)
	return Input{
		Index:      readIndex(t, "v0.1.2"),
		History:    []*release.Index{readIndex(t, "v0.1.0-rc.1"), readIndex(t, "v0.1.1"), readIndex(t, "v0.1.0")},
		Archive:    archive,
		Source:     src,
		Dir:        filepath.Join("..", "..", "packaging"),
		Maintainer: "platform-kit <packages@example.org>",
		Components: []string{"kit", "pk-lab", "pk-metal"},
		Map:        testMap(t),
	}
}

// TestPrepare writes the Debian and the RPM source of pk-lab 0.1.2 from the
// files of packaging/pk-lab and compares them with the golden files.
func TestPrepare(t *testing.T) {
	in := testInput(t)
	out := t.TempDir()
	dir, err := PrepareDeb(in, filepath.Join(out, "deb"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(out, "deb", "pk-lab-0.1.2"), dir)
	assert.FileExists(t, filepath.Join(out, "deb", "pk-lab_0.1.2.orig.tar.gz"))
	assert.FileExists(t, filepath.Join(dir, "vendor", "modules.txt"), "the source is unpacked next to debian/")
	info, err := os.Stat(filepath.Join(dir, "debian", "rules"))
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o755), info.Mode().Perm(), "debian/rules is a program")

	spec, err := PrepareRPM(in, filepath.Join(out, "rpm"))
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(out, "rpm", "SOURCES", filepath.Base(in.Archive)))

	got := filepath.Join(t.TempDir(), "got")
	require.NoError(t, os.MkdirAll(got, 0o755))
	require.NoError(t, copyDir(filepath.Join(dir, "debian"), filepath.Join(got, "debian")))
	require.NoError(t, copyFile(spec, filepath.Join(got, "pk-lab.spec")))
	checkGolden(t, "pk-lab", got)
}

func TestTheChangelogsSortTheReleases(t *testing.T) {
	in := testInput(t)
	deb, err := in.DebChangelog()
	require.NoError(t, err)
	var heads []string
	for _, line := range strings.Split(deb, "\n") {
		if strings.HasPrefix(line, "pk-lab ") {
			heads = append(heads, line)
		}
	}
	assert.Equal(t, []string{
		"pk-lab (0.1.2-1) testing; urgency=medium",
		"pk-lab (0.1.1-1) testing; urgency=medium",
		"pk-lab (0.1.0-1) testing; urgency=medium",
		"pk-lab (0.1.0~rc.1-1) testing; urgency=medium",
	}, heads)
	assert.Contains(t, deb, "    Notes: https://platform-kit.org/releases/pk-lab/v0.1.0-rc.1/\n")

	// A newer release of the history is not in the changelog of an older one.
	in.Index, in.History = readIndex(t, "v0.1.0"), []*release.Index{readIndex(t, "v0.1.2"), readIndex(t, "v0.1.0-rc.1")}
	rpm, err := in.RPMChangelog()
	require.NoError(t, err)
	assert.NotContains(t, rpm, "0.1.2-1")
	assert.Contains(t, rpm, "- 0.1.0~rc.1-1\n")
}

func TestLicenseInstallLinksTheSameText(t *testing.T) {
	in := testInput(t)
	lines := strings.Split(in.LicenseInstall(), "\n")
	assert.Equal(t, []string{
		"install -Dpm 0644 LICENSE %{buildroot}%{_licensedir}/%{name}/LICENSE",
		"install -Dpm 0644 vendor/example.com/a/LICENSE %{buildroot}%{_licensedir}/%{name}/vendor/example.com/a/LICENSE",
		"install -d %{buildroot}%{_licensedir}/%{name}/vendor/example.com/b",
		"ln -sr %{buildroot}%{_licensedir}/%{name}/vendor/example.com/a/LICENSE %{buildroot}%{_licensedir}/%{name}/vendor/example.com/b/LICENSE",
		"install -Dpm 0644 vendor/example.com/c/LICENSE.md %{buildroot}%{_licensedir}/%{name}/vendor/example.com/c/LICENSE.md",
		"install -Dpm 0644 vendor/example.com/b/NOTICE %{buildroot}%{_licensedir}/%{name}/vendor/example.com/b/NOTICE",
	}, lines)
}

func TestFillRefusesAMissingValue(t *testing.T) {
	_, err := fill("Version: @UPSTREAM@ @NEW@ @OTHER@", map[string]string{"UPSTREAM": "1"}, "x.spec")
	require.EqualError(t, err, "x.spec: no value for @NEW@, @OTHER@")
	out, err := fill("a@b.c @UPSTREAM@", map[string]string{"UPSTREAM": "1"}, "x.spec")
	require.NoError(t, err)
	assert.Equal(t, "a@b.c 1", out)
}

func TestUntarRefusesAPathOutsideTheFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bad.tar.gz")
	f, err := os.Create(file)
	require.NoError(t, err)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "top/../../evil", Mode: 0o644, Typeflag: tar.TypeReg}))
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, f.Close())
	dir := filepath.Join(t.TempDir(), "out")
	require.Error(t, untar(file, dir))
	assert.NoFileExists(t, filepath.Join(filepath.Dir(dir), "evil"))
}

// checkGolden compares each file below got with the files below
// testdata/golden/<name>. With -update, it writes the golden files again.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	want := filepath.Join("testdata", "golden", name)
	if *update {
		require.NoError(t, os.RemoveAll(want))
		require.NoError(t, copyDir(got, want))
		return
	}
	gotFiles, wantFiles := listFiles(t, got), listFiles(t, want)
	require.Equal(t, wantFiles, gotFiles, "the files differ from %s; run go test ./internal/packaging -update and read the diff", want)
	for _, f := range wantFiles {
		w, err := os.ReadFile(filepath.Join(want, f))
		require.NoError(t, err)
		g, err := os.ReadFile(filepath.Join(got, f))
		require.NoError(t, err)
		require.Equal(t, string(w), string(g), "%s differs from the golden file; run go test ./internal/packaging -update and read the diff", f)
	}
}

func listFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	require.NoError(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		out = append(out, filepath.ToSlash(rel))
		return err
	}))
	sort.Strings(out)
	return out
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		return copyFile(p, filepath.Join(dst, rel))
	})
}
