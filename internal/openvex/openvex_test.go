package openvex

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const doc = `{
  "@context": "https://openvex.dev/ns/v0.2.0",
  "@id": "https://platform-kit.org/vex/pk-metal.openvex.json",
  "author": "https://platform-kit.org",
  "timestamp": "2027-02-03T05:10:00Z",
  "version": 2,
  "statements": [
    {"vulnerability": {"name": "GO-1"}, "timestamp": "2027-01-01T00:00:00Z", "products": [{"@id": "pkg:golang/github.com/o/m@v1.0.0"}], "status": "not_affected", "justification": "vulnerable_code_not_present"},
    {"vulnerability": {"name": "GO-1"}, "timestamp": "2027-02-03T00:00:00Z", "products": [{"@id": "pkg:golang/github.com/o/m@v1.0.0"}], "status": "affected"},
    {"vulnerability": {"name": "GO-2"}, "products": [{"@id": "x", "identifiers": {"purl": "pkg:golang/github.com/o/m@v1.0.0"}}], "status": "not_affected"},
    {"vulnerability": {"name": "GO-1"}, "timestamp": "2027-01-01T00:00:00Z", "products": [{"@id": "pkg:golang/github.com/o/m@v1.1.0"}], "status": "fixed"}
  ]
}`

func TestStatesTakeTheNewestStatement(t *testing.T) {
	d, err := Parse([]byte(doc))
	require.NoError(t, err)
	states := d.States(ProductID("o/m", "v1.0.0"))
	require.Equal(t, []State{
		{Vulnerability: "GO-1", Status: Affected, Since: time.Date(2027, 2, 3, 0, 0, 0, 0, time.UTC)},
		{Vulnerability: "GO-2", Status: NotAffected, Since: time.Date(2027, 2, 3, 5, 10, 0, 0, time.UTC)},
	}, states, "GO-2 has no time: it takes the time of the document")
	s := Summarize(states)
	require.Equal(t, 1, s.Affected)
	require.Equal(t, "Affected by GO-1.", s.Text())
	require.Len(t, d.States(""), 2, "all products")
}

func TestSummaryText(t *testing.T) {
	require.Equal(t, "No known vulnerability is in a Go module of this release.", Summary{}.Text())
	require.Equal(t, "No known vulnerability affects this release. 1 is in a dependency, but the code does not call it.", Summary{NotAffected: 1}.Text())
	require.Equal(t, "No known vulnerability affects this release. 2 are in a dependency, but the code does not call them.", Summary{NotAffected: 2}.Text())
}

func TestParseRefuses(t *testing.T) {
	for name, text := range map[string]string{
		"context":   `{"@context": "https://openvex.dev/ns/v0.1.0", "version": 1}`,
		"status":    `{"@context": "https://openvex.dev/ns/v0.2.0", "statements": [{"vulnerability": {"name": "GO-1"}, "products": [], "status": "maybe"}]}`,
		"no name":   `{"@context": "https://openvex.dev/ns/v0.2.0", "statements": [{"vulnerability": {}, "products": [], "status": "affected"}]}`,
		"new field": `{"@context": "https://openvex.dev/ns/v0.2.0", "colour": 1}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(text))
			require.Error(t, err)
		})
	}
}
