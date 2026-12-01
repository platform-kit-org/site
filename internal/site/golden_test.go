package site

import (
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "write the golden files again")

// checkGolden compares each file below got with the files below
// testdata/golden/<name>. With -update, it writes the golden files again.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	want := filepath.Join("testdata", "golden", name)
	if *update {
		require.NoError(t, os.RemoveAll(want))
		require.NoError(t, copyTree(got, want))
		return
	}
	gotFiles, wantFiles := listFiles(t, got), listFiles(t, want)
	require.Equal(t, wantFiles, gotFiles, "the files of the site differ from %s; run go test ./internal/site -update and read the diff", want)
	for _, f := range wantFiles {
		w, err := os.ReadFile(filepath.Join(want, f))
		require.NoError(t, err)
		g, err := os.ReadFile(filepath.Join(got, f))
		require.NoError(t, err)
		require.Equal(t, string(w), string(g), "%s differs from the golden file; run go test ./internal/site -update and read the diff", f)
	}
}

func listFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	require.NoError(t, err)
	sort.Strings(out)
	return out
}

func TestGoldenNoRelease(t *testing.T) {
	catalog, err := Components()
	require.NoError(t, err)
	out := t.TempDir()
	require.NoError(t, Build(Config{Out: out, Catalog: catalog}))
	checkGolden(t, "no-release", out)
}
