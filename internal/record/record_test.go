package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadFixture(t *testing.T) {
	r, err := Read(filepath.Join("..", "site", "testdata", "data", "packages", "pk-metal", "v0.2.0", "packages.json"))
	require.NoError(t, err)
	require.Equal(t, "pkg/pk-metal/v0.2.0", r.Tag)
	pkgs := r.Packages()
	require.Len(t, pkgs, 4)
	require.Equal(t, []string{"deb", "deb", "rpm", "rpm"}, []string{pkgs[0].Kind, pkgs[1].Kind, pkgs[2].Kind, pkgs[3].Kind})
	require.Len(t, r.TestsOf("deb", "amd64"), 2, "Debian and Ubuntu")
	require.Len(t, r.TestsOf("rpm", "arm64"), 1, "Fedora")
	data, err := Marshal(r)
	require.NoError(t, err)
	again, err := Parse(data)
	require.NoError(t, err)
	require.Equal(t, r, again)
}

func TestParseRefuses(t *testing.T) {
	good, err := os.ReadFile(filepath.Join("..", "site", "testdata", "data", "packages", "pk-lab", "v0.1.0", "packages.json"))
	require.NoError(t, err)
	for name, change := range map[string][2]string{
		"tag":     {`"tag": "pkg/pk-lab/v0.1.0"`, `"tag": "pk-lab/v0.1.0"`},
		"format":  {`"format": 1`, `"format": 2`},
		"kind":    {`"kind": "dsc"`, `"kind": "zip"`},
		"arch":    {`"arch": "arm64"`, `"arch": "s390x"`},
		"unknown": {`"format": 1`, `"format": 1, "colour": "red"`},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Replace(string(good), change[0], change[1], 1)
			require.NotEqual(t, string(good), text)
			_, err := Parse([]byte(text))
			require.Error(t, err)
		})
	}
}
