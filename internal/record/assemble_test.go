package record

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "write the golden files again")

func TestClassify(t *testing.T) {
	for name, want := range map[string][2]string{
		"pk-metal_0.2.0-1_amd64.deb":            {"deb", "amd64"},
		"pk-metal_0.2.0-1_arm64.deb":            {"deb", "arm64"},
		"pk-metal-0.2.0-1.fc45.x86_64.rpm":      {"rpm", "amd64"},
		"pk-metal-0.2.0-1.fc45.aarch64.rpm":     {"rpm", "arm64"},
		"pk-metal-0.2.0-1.fc45.src.rpm":         {"srpm", ""},
		"pk-metal_0.2.0-1.dsc":                  {"dsc", ""},
		"pk-metal_0.2.0.orig.tar.gz":            {"orig", ""},
		"pk-metal_0.2.0-1.debian.tar.xz":        {"debian", ""},
		"SHA256SUMS":                            {"sums", ""},
		"SHA256SUMS.asc":                        {"signature", ""},
		"pk-metal_0.2.0_packages.sigstore.json": {"provenance", ""},
	} {
		kind, arch, ok := Classify(name)
		assert.True(t, ok, name)
		assert.Equal(t, want, [2]string{kind, arch}, name)
	}
	_, _, ok := Classify("pk-metal_0.2.0-1_amd64.buildinfo")
	assert.False(t, ok, "the release of the site has no .buildinfo")
}

func TestBuildOf(t *testing.T) {
	env := map[string]string{"format": "rpm", "version": "0.2.0~rc.1", "package_version": "0.2.0~rc.1-1.fc45", "image": "fedora@sha256:1", "system": "Fedora 45", "go": "go1.27.4", "go_from": "go.dev", "lint": "rpmlint: no error."}
	assert.Equal(t, Build{Version: "0.2.0~rc.1-1.fc45", Image: "fedora@sha256:1", System: "Fedora 45", Go: "go1.27.4", GoFrom: "go.dev", Lint: "rpmlint: no error."}, BuildOf(env))
	assert.Equal(t, "pk-metal_0.2.0.rc.1-1_arm64.deb", StorageName("pk-metal_0.2.0~rc.1-1_arm64.deb"))
}

func TestReadEnv(t *testing.T) {
	file := filepath.Join(t.TempDir(), "result.env")
	require.NoError(t, os.WriteFile(file, []byte("# a comment\nname=pk-lab\nlint=a=b\n\n"), 0o644))
	env, err := ReadEnv(file)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"name": "pk-lab", "lint": "a=b"}, env)
	require.NoError(t, os.WriteFile(file, []byte("no value\n"), 0o644))
	_, err = ReadEnv(file)
	require.ErrorContains(t, err, "is not key=value")
}

func TestReadTestsTakesTheLastLine(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "fedora.json")
	require.NoError(t, os.WriteFile(a, []byte("Installing...\n{\"system\":\"Fedora 45\",\"image\":\"fedora:latest\",\"arch\":\"amd64\",\"package\":\"pk-lab 0.1.0-1.fc45\",\"output\":\"pk-lab 0.1.0\",\"passed\":true}\n"), 0o644))
	b := filepath.Join(dir, "debian.json")
	require.NoError(t, os.WriteFile(b, []byte("{\"system\":\"Debian 13\",\"image\":\"debian:latest\",\"arch\":\"arm64\",\"package\":\"pk-lab 0.1.0-1\",\"output\":\"pk-lab 0.1.0\",\"passed\":true}\n"), 0o644))
	tests, err := ReadTests([]string{a, b})
	require.NoError(t, err)
	require.Len(t, tests, 2)
	assert.Equal(t, "Debian 13", tests[0].System)
	require.NoError(t, os.WriteFile(b, []byte("{\"system\":\"x\",\"color\":1}\n"), 0o644))
	_, err = ReadTests([]string{b})
	require.Error(t, err)
}

// TestNotes compares the text of the release of the site with the golden
// file testdata/notes.md.
func TestNotes(t *testing.T) {
	r, err := Read(filepath.Join("..", "site", "testdata", "data", "packages", "pk-metal", "v0.2.0", "packages.json"))
	require.NoError(t, err)
	got, err := Notes(r, "https://platform-kit.org")
	require.NoError(t, err)
	golden := filepath.Join("testdata", "notes.md")
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(got), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), got, "run go test ./internal/record -update and read the diff")
}
