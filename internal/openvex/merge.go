package openvex

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// ToolPrefix starts the @id of each statement that the daily check of the
// site writes: <document>#govulncheck-<n>. A statement with another @id is
// a statement by a person.
const ToolPrefix = "#govulncheck-"

// Scan is the result of govulncheck -mode binary -format openvex on the
// program of one release.
type Scan struct {
	// Product is the product of the release, ProductID(repository,
	// version).
	Product string
	Doc     *Doc
}

// Change is a statement that a merge added.
type Change struct {
	Product       string `json:"product"`
	Vulnerability string `json:"vulnerability"`
	Status        string `json:"status"`
	// Modules are the modules with the vulnerable code, module@version.
	Modules []string `json:"modules,omitempty"`
	// ByPerson is true for a statement of the file of a person.
	ByPerson bool `json:"by_person"`
}

// Merge adds the results of the scans of today and the statements by a
// person to the daily document of a component. It never changes or removes
// a statement: a new statement is added only when the state of a
// vulnerability for a product changes. So the document is the history of
// each state. When it adds a statement, the version goes up by one and the
// document gets the time now. The result lists the added statements.
//
// The state of the tool is compared with the newest statement of the tool,
// not with a statement by a person. So a statement by a person stays the
// state until the tool finds a new fact.
func Merge(d *Doc, scans []Scan, person *Doc, now time.Time) ([]Change, error) {
	now = now.UTC().Truncate(time.Second)
	var changes []Change
	next := d.nextToolNumber()

	// The statements by a person: each one once, with its own @id.
	if person != nil {
		for i, s := range person.Statements {
			if s.ID == "" {
				return nil, fmt.Errorf("openvex: statement %d of the file of a person has no @id", i+1)
			}
			if strings.Contains(s.ID, ToolPrefix) {
				return nil, fmt.Errorf("openvex: statement %s of the file of a person has an @id of the tool", s.ID)
			}
			if d.has(s.ID) {
				continue
			}
			if s.Timestamp == nil {
				t := now
				s.Timestamp = &t
			}
			d.Statements = append(d.Statements, s)
			for _, p := range s.Products {
				changes = append(changes, Change{Product: p.ID, Vulnerability: s.Vulnerability.Name, Status: s.Status, ByPerson: true})
			}
		}
	}

	for _, scan := range scans {
		last := d.toolStates(scan.Product)
		for _, s := range sortedStatements(scan.Doc) {
			name := s.Vulnerability.Name
			if old, ok := last[name]; ok && old == s.Status {
				continue
			}
			var modules []string
			var subs []Product
			for _, p := range s.Products {
				for _, sub := range p.Subcomponents {
					subs = append(subs, Product{ID: sub.ID})
					modules = append(modules, strings.TrimPrefix(sub.ID, "pkg:golang/"))
				}
			}
			t := now
			st := Statement{
				ID:              fmt.Sprintf("%s%s%d", d.ID, ToolPrefix, next),
				Vulnerability:   Vulnerability{ID: "https://pkg.go.dev/vuln/" + name, Name: name, Description: s.Vulnerability.Description, Aliases: s.Vulnerability.Aliases},
				Timestamp:       &t,
				Products:        []Product{{ID: scan.Product, Subcomponents: subs}},
				Status:          s.Status,
				Justification:   s.Justification,
				ImpactStatement: s.ImpactStatement,
				ActionStatement: s.ActionStatement,
			}
			next++
			last[name] = s.Status
			d.Statements = append(d.Statements, st)
			changes = append(changes, Change{Product: scan.Product, Vulnerability: name, Status: s.Status, Modules: modules})
		}
	}
	if len(changes) > 0 {
		d.Version++
		t := now
		d.Timestamp = &t
		d.LastUpdate = nil
	}
	return changes, nil
}

// New returns an empty daily document with the @id of its address.
func New(id, author, tooling string) *Doc {
	return &Doc{Context: Context, ID: id, Author: author, Tooling: tooling}
}

func (d *Doc) has(id string) bool {
	for _, s := range d.Statements {
		if s.ID == id {
			return true
		}
	}
	return false
}

// toolStates are the newest states of the tool for a product.
func (d *Doc) toolStates(product string) map[string]string {
	type at struct {
		status string
		when   time.Time
	}
	newest := map[string]at{}
	for _, s := range d.Statements {
		if !strings.Contains(s.ID, ToolPrefix) || !names(s, product) {
			continue
		}
		w := d.when(s)
		if old, ok := newest[s.Vulnerability.Name]; ok && old.when.After(w) {
			continue
		}
		newest[s.Vulnerability.Name] = at{s.Status, w}
	}
	out := map[string]string{}
	for k, v := range newest {
		out[k] = v.status
	}
	return out
}

func (d *Doc) nextToolNumber() int {
	n := 1
	for _, s := range d.Statements {
		i := strings.LastIndex(s.ID, ToolPrefix)
		if i < 0 {
			continue
		}
		var k int
		if _, err := fmt.Sscanf(s.ID[i+len(ToolPrefix):], "%d", &k); err == nil && k >= n {
			n = k + 1
		}
	}
	return n
}

// sortedStatements are the statements of a scan, one for each
// vulnerability, sorted by the name. When a scan has more than one
// statement of a vulnerability, affected wins.
func sortedStatements(d *Doc) []Statement {
	if d == nil {
		return nil
	}
	by := map[string]Statement{}
	for _, s := range d.Statements {
		old, ok := by[s.Vulnerability.Name]
		if !ok || (s.Status == Affected && old.Status != Affected) {
			by[s.Vulnerability.Name] = s
		}
	}
	out := make([]Statement, 0, len(by))
	for _, s := range by {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Vulnerability.Name < out[j].Vulnerability.Name })
	return out
}
