package openvex

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "write the golden files again")

const docID = "https://platform-kit.org/vex/pk-metal.openvex.json"

// scan is a result of govulncheck -format openvex for one program.
func scan(product string, states map[string]string) Scan {
	d := &Doc{Context: Context, ID: "govulncheck/vex:1", Author: "Unknown Author"}
	for name, status := range states {
		s := Statement{
			Vulnerability: Vulnerability{ID: "https://pkg.go.dev/vuln/" + name, Name: name, Description: "A test vulnerability."},
			Products:      []Product{{ID: "Unknown Product", Subcomponents: []Product{{ID: "pkg:golang/golang.org/x/net@v0.40.0"}}}},
			Status:        status,
		}
		if status == NotAffected {
			s.Justification = "vulnerable_code_not_present"
			s.ImpactStatement = "Govulncheck determined that the vulnerable code isn't called"
		}
		d.Statements = append(d.Statements, s)
	}
	return Scan{Product: product, Doc: d}
}

func day(n int) time.Time { return time.Date(2027, 1, n, 5, 10, 0, 0, time.UTC) }

func TestMergeAddsAStatementOnlyForAChange(t *testing.T) {
	v1 := ProductID("platform-kit-org/metal", "v0.1.0")
	v2 := ProductID("platform-kit-org/metal", "v0.2.0")
	d := New(docID, "https://platform-kit.org", "https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck -mode binary")

	changes, err := Merge(d, []Scan{
		scan(v1, map[string]string{"GO-2027-0001": NotAffected}),
		scan(v2, map[string]string{"GO-2027-0001": NotAffected}),
	}, nil, day(1))
	require.NoError(t, err)
	assert.Len(t, changes, 2)
	assert.Equal(t, 1, d.Version)

	// The same facts on the next day: no change, no new version.
	changes, err = Merge(d, []Scan{
		scan(v1, map[string]string{"GO-2027-0001": NotAffected}),
		scan(v2, map[string]string{"GO-2027-0001": NotAffected}),
	}, nil, day(2))
	require.NoError(t, err)
	assert.Empty(t, changes)
	assert.Equal(t, 1, d.Version)
	assert.Equal(t, day(1), *d.Timestamp)

	// A new vulnerability affects v0.1.0.
	changes, err = Merge(d, []Scan{
		scan(v1, map[string]string{"GO-2027-0001": NotAffected, "GO-2027-0002": Affected}),
		scan(v2, map[string]string{"GO-2027-0001": NotAffected, "GO-2027-0002": NotAffected}),
	}, nil, day(3))
	require.NoError(t, err)
	require.Len(t, changes, 2)
	assert.Equal(t, Change{Product: v1, Vulnerability: "GO-2027-0002", Status: Affected, Modules: []string{"golang.org/x/net@v0.40.0"}}, changes[0])
	assert.Equal(t, 2, d.Version)

	// A person says that v0.1.0 is not affected: the input is never from a
	// user. The state of the tool stays, so the tool adds nothing.
	person := &Doc{Context: Context, Statements: []Statement{{
		ID:            "https://github.com/platform-kit-org/metal/blob/main/vex/statements.openvex.json#1",
		Vulnerability: Vulnerability{Name: "GO-2027-0002"},
		Products:      []Product{{ID: v1}},
		Status:        NotAffected, Justification: "vulnerable_code_cannot_be_controlled_by_adversary",
		ImpactStatement: "No user controls this input.",
	}}}
	changes, err = Merge(d, []Scan{scan(v1, map[string]string{"GO-2027-0001": NotAffected, "GO-2027-0002": Affected})}, person, day(4))
	require.NoError(t, err)
	require.Len(t, changes, 1)
	assert.True(t, changes[0].ByPerson)
	assert.Equal(t, 3, d.Version)
	changes, err = Merge(d, []Scan{scan(v1, map[string]string{"GO-2027-0001": NotAffected, "GO-2027-0002": Affected})}, person, day(5))
	require.NoError(t, err)
	assert.Empty(t, changes, "the statement of the person is in the document once")
	assert.Equal(t, []State{
		{Vulnerability: "GO-2027-0001", Status: NotAffected, Since: day(1)},
		{Vulnerability: "GO-2027-0002", Status: NotAffected, Since: day(4)},
	}, d.States(v1))

	// The old statements stay: the document is the history.
	assert.Len(t, d.Statements, 5)
	assert.Equal(t, docID+"#govulncheck-4", d.Statements[3].ID)
	assert.Equal(t, person.Statements[0].ID, d.Statements[4].ID)

	data, err := Marshal(d)
	require.NoError(t, err)
	again, err := Parse(data)
	require.NoError(t, err)
	assert.Equal(t, d, again)
	golden := filepath.Join("testdata", "merged.openvex.json")
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, data, 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(data), "run go test ./internal/openvex -update and read the diff")
}

func TestMergeRefusesAStatementOfAPersonWithoutID(t *testing.T) {
	d := New(docID, "https://platform-kit.org", "")
	_, err := Merge(d, nil, &Doc{Statements: []Statement{{Vulnerability: Vulnerability{Name: "GO-1"}, Status: NotAffected}}}, day(1))
	require.ErrorContains(t, err, "has no @id")
	_, err = Merge(d, nil, &Doc{Statements: []Statement{{ID: docID + "#govulncheck-9", Vulnerability: Vulnerability{Name: "GO-1"}, Status: NotAffected}}}, day(1))
	require.ErrorContains(t, err, "an @id of the tool")
}
