package releases

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// fakeGitHub serves the releases of two repositories: lab with one good
// release, one draft, one with a bad release.json and one tag that is not a
// version; and the site with the record of the packages of the good one.
func fakeGitHub(t *testing.T) *httptest.Server {
	t.Helper()
	fixture := func(p string) []byte {
		data, err := os.ReadFile(filepath.Join("..", "site", "testdata", "data", p))
		require.NoError(t, err)
		return data
	}
	files := map[string][]byte{
		"/dl/good/pk-lab_0.1.0_release.json":      fixture("releases/pk-lab/v0.1.0/release.json"),
		"/dl/bad/pk-lab_0.1.1_release.json":       []byte(`{"format": 1}`),
		"/dl/site/pk-lab_0.1.0_packages.json":     fixture("packages/pk-lab/v0.1.0/packages.json"),
		"/dl/draft/pk-lab_0.2.0_release.json":     fixture("releases/pk-lab/v0.1.0/release.json"),
		"/dl/other/pk-lab_0.0.1_release.json":     fixture("releases/pk-lab/v0.1.0/release.json"),
		"/dl/nightly/pk-lab_nightly_release.json": fixture("releases/pk-lab/v0.1.0/release.json"),
	}
	var srv *httptest.Server
	asset := func(dir, name string) map[string]any {
		return map[string]any{"name": name, "browser_download_url": srv.URL + "/dl/" + dir + "/" + name, "size": len(files["/dl/"+dir+"/"+name])}
	}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if data, ok := files[r.URL.Path]; ok {
			_, _ = w.Write(data)
			return
		}
		var body any
		switch r.URL.Path {
		case "/repos/platform-kit-org/lab/releases":
			require.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
			body = []map[string]any{
				{"tag_name": "v0.2.0", "draft": true, "assets": []any{asset("draft", "pk-lab_0.2.0_release.json")}},
				{"tag_name": "v0.1.1", "html_url": "https://github.com/platform-kit-org/lab/releases/tag/v0.1.1", "assets": []any{asset("bad", "pk-lab_0.1.1_release.json")}},
				{"tag_name": "v0.1.0", "html_url": "https://github.com/platform-kit-org/lab/releases/tag/v0.1.0", "published_at": "2026-12-17T09:00:00Z", "immutable": true, "assets": []any{asset("good", "pk-lab_0.1.0_release.json")}},
				{"tag_name": "v0.0.1", "assets": []any{asset("other", "pk-lab_0.0.1_release.json")}},
				{"tag_name": "nightly", "assets": []any{asset("nightly", "pk-lab_nightly_release.json")}},
				{"tag_name": "v0.0.0", "assets": []any{}},
			}
		case "/repos/platform-kit-org/site/releases":
			body = []map[string]any{{"tag_name": "pkg/pk-lab/v0.1.0", "assets": []any{asset("site", "pk-lab_0.1.0_packages.json")}}}
		default:
			http.NotFound(w, r)
			return
		}
		require.NoError(t, json.NewEncoder(w).Encode(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetch(t *testing.T) {
	srv := fakeGitHub(t)
	c := NewClient("secret")
	c.API = srv.URL
	var warnings []string
	c.Warn = func(format string, args ...any) { warnings = append(warnings, fmt.Sprintf(format, args...)) }
	dir := t.TempDir()
	err := c.Fetch(context.Background(), []Source{{Name: "pk-lab", Repository: "platform-kit-org/lab", Packages: true}}, "platform-kit-org/site", dir)
	require.NoError(t, err)

	set, err := Load(dir, []string{"pk-lab"})
	require.NoError(t, err)
	rs := set.Of("pk-lab")
	require.Len(t, rs, 1, "only the good release has a page")
	require.Equal(t, "v0.1.0", rs[0].Index.Version)
	require.True(t, rs[0].GitHub.Immutable)
	require.NotNil(t, rs[0].Packages, "the record of the site")

	joined := strings.Join(warnings, "\n")
	require.Contains(t, joined, "pk-lab v0.1.1: the document does not match the schema")
	require.Contains(t, joined, "pk-lab v0.0.1: release.json is of pk-lab v0.1.0")
	require.Contains(t, joined, `the tag "nightly" is not a version`)
	require.Contains(t, joined, "pk-lab v0.0.0: no release.json")
	require.NotContains(t, joined, "v0.2.0", "a draft is not read")
	require.NoDirExists(t, filepath.Join(dir, "releases", "pk-lab", "v0.1.1"))
}

func TestPlan(t *testing.T) {
	srv := fakeGitHub(t)
	c := NewClient("secret")
	c.API = srv.URL
	sources := []Source{{Name: "pk-lab", Repository: "platform-kit-org/lab", Packages: true}, {Name: "kit", Repository: "platform-kit-org/kit"}}
	missing, err := c.Plan(context.Background(), sources, "platform-kit-org/site", 3, 10)
	require.NoError(t, err)
	// v0.2.0 is a draft, v0.1.0 has packages, nightly is not a version.
	require.Equal(t, []Missing{
		{Component: "pk-lab", Version: "v0.1.1", Repository: "platform-kit-org/lab"},
		{Component: "pk-lab", Version: "v0.0.1", Repository: "platform-kit-org/lab"},
	}, missing)

	missing, err = c.Plan(context.Background(), sources, "platform-kit-org/site", 1, 10)
	require.NoError(t, err)
	require.Equal(t, []Missing{{Component: "pk-lab", Version: "v0.1.1", Repository: "platform-kit-org/lab"}}, missing, "only the newest release")

	missing, err = c.Plan(context.Background(), sources, "platform-kit-org/site", 3, 1)
	require.NoError(t, err)
	require.Len(t, missing, 1, "at most max releases in one run")
}

func TestHistory(t *testing.T) {
	srv := fakeGitHub(t)
	c := NewClient("secret")
	c.API = srv.URL
	var warnings []string
	c.Warn = func(format string, args ...any) { warnings = append(warnings, fmt.Sprintf(format, args...)) }
	dir := t.TempDir()
	require.NoError(t, c.History(context.Background(), Source{Name: "pk-lab", Repository: "platform-kit-org/lab"}, "v0.1.1", dir))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	// v0.0.1 has the release.json of v0.1.0, and v0.0.0 has none.
	require.Equal(t, []string{"v0.1.0"}, names)
	require.Len(t, warnings, 2)
}
