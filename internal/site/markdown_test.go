package site

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The notes come from another repository. Raw HTML in them must not reach
// the page.
func TestMarkdownDropsRawHTML(t *testing.T) {
	h, err := markdown("Text <script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n[a](javascript:alert(1))\n")
	require.NoError(t, err)
	require.NotContains(t, string(h), "<script")
	require.NotContains(t, string(h), "<img")
	require.NotContains(t, string(h), "javascript:")
}

func TestMarkdownMovesHeadingsDown(t *testing.T) {
	h, err := markdown("## Security\n\n- A fix.\n")
	require.NoError(t, err)
	require.Contains(t, string(h), "<h3>Security</h3>")
	i, err := inline("Change `a` to **b**.")
	require.NoError(t, err)
	require.Equal(t, "Change <code>a</code> to <strong>b</strong>.", string(i))
}

func TestFormats(t *testing.T) {
	require.Equal(t, "14.2 MB", size(14_200_000))
	require.Equal(t, "90 KB", size(90_000))
	require.Equal(t, "", size(0))
	require.Equal(t, "5C2E 0B71 9A44 D3F8", fingerprint("0f1e2d3c4b5a69788796a5b45c2e0b719a44d3f8"))
	require.Equal(t, "0.2.0~rc.1", upstream("0.2.0-rc.1"))
	require.Equal(t, "a, b and c", join([]string{"a", "b", "c"}))
}
