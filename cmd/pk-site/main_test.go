package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunUsage(t *testing.T) {
	err := run(nil, &bytes.Buffer{})
	require.ErrorContains(t, err, "usage: pk-site")
	err = run([]string{"nothing"}, &bytes.Buffer{})
	require.ErrorContains(t, err, `no command "nothing"`)
}

func TestPagesWritesTheSite(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	static := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(static, "site.css"), []byte("body{}"), 0o644))
	var stdout bytes.Buffer
	require.NoError(t, run([]string{"pages", "--out", out, "--static", static}, &stdout))
	for _, f := range []string{"index.html", "404.html", "legal-notice/index.html", "privacy/index.html", "site.css"} {
		require.FileExists(t, filepath.Join(out, f))
	}
	require.Contains(t, stdout.String(), out)
}

func TestHint(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, run([]string{"hint"}, &out))
	require.Contains(t, out.String(), "no hint")
	require.NoError(t, run([]string{"hint", "--component", "pk-lab", "--version", "v0.1.0", "--repository", "platform-kit-org/lab"}, &out))
	for name, args := range map[string][]string{
		"unknown component": {"--component", "pk-x", "--version", "v0.1.0", "--repository", "platform-kit-org/x"},
		"planned component": {"--component", "pk-net", "--version", "v0.1.0", "--repository", "platform-kit-org/net"},
		"other repository":  {"--component", "pk-lab", "--version", "v0.1.0", "--repository", "someone/lab"},
		"no version":        {"--component", "pk-lab", "--version", "latest", "--repository", "platform-kit-org/lab"},
		"missing flag":      {"--component", "pk-lab"},
	} {
		t.Run(name, func(t *testing.T) {
			require.Error(t, run(append([]string{"hint"}, args...), &out))
		})
	}
}
