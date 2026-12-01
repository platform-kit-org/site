package site

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestComponents(t *testing.T) {
	c, err := Components()
	require.NoError(t, err)
	metal, ok := c.Get("pk-metal")
	require.True(t, ok)
	require.Equal(t, "metal.platform-kit.org", metal.Host())
	require.Equal(t, "https://github.com/platform-kit-org/metal", metal.GitHub())
	net, ok := c.Get("pk-net")
	require.True(t, ok)
	require.True(t, net.Planned)
	require.Equal(t, "github.com/platform-kit-org/net", net.Host())
}

func TestParseCatalogRefuses(t *testing.T) {
	for name, doc := range map[string]string{
		"empty":         "components: []\n",
		"unknown field": "components:\n  - name: a\n    repository: o/a\n    site: https://a/\n    text: t\n    colour: red\n",
		"bad name":      "components:\n  - name: A\n    repository: o/a\n    site: https://a/\n    text: t\n",
		"two times":     "components:\n  - {name: a, repository: o/a, site: 'https://a/', text: t}\n  - {name: a, repository: o/b, site: 'https://b/', text: t}\n",
		"bad repo":      "components:\n  - {name: a, repository: a, site: 'https://a/', text: t}\n",
		"http site":     "components:\n  - {name: a, repository: o/a, site: 'http://a/', text: t}\n",
		"no text":       "components:\n  - {name: a, repository: o/a, site: 'https://a/'}\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseCatalog([]byte(doc))
			require.Error(t, err)
		})
	}
}
