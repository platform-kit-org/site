// Package openvex reads and writes OpenVEX documents
// (https://github.com/openvex/spec, version 0.2.0): the file of the release
// day that govulncheck writes, and the file of each component that the site
// checks each day.
package openvex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// Context is the context of the documents of version 0.2.0.
const Context = "https://openvex.dev/ns/v0.2.0"

// The states of a statement.
const (
	NotAffected        = "not_affected"
	Affected           = "affected"
	Fixed              = "fixed"
	UnderInvestigation = "under_investigation"
)

// Doc is an OpenVEX document.
type Doc struct {
	Context    string      `json:"@context"`
	ID         string      `json:"@id"`
	Author     string      `json:"author"`
	Role       string      `json:"role,omitempty"`
	Timestamp  *time.Time  `json:"timestamp"`
	LastUpdate *time.Time  `json:"last_updated,omitempty"`
	Version    int         `json:"version"`
	Tooling    string      `json:"tooling,omitempty"`
	Statements []Statement `json:"statements,omitempty"`
}

// Statement is one statement of a document.
type Statement struct {
	ID              string        `json:"@id,omitempty"`
	Vulnerability   Vulnerability `json:"vulnerability"`
	Timestamp       *time.Time    `json:"timestamp,omitempty"`
	LastUpdated     *time.Time    `json:"last_updated,omitempty"`
	Products        []Product     `json:"products"`
	Status          string        `json:"status"`
	StatusNotes     string        `json:"status_notes,omitempty"`
	Justification   string        `json:"justification,omitempty"`
	ImpactStatement string        `json:"impact_statement,omitempty"`
	ActionStatement string        `json:"action_statement,omitempty"`
}

// Vulnerability names a vulnerability.
type Vulnerability struct {
	ID          string   `json:"@id,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Aliases     []string `json:"aliases,omitempty"`
}

// Product is a product or a part of it.
type Product struct {
	ID            string            `json:"@id"`
	Identifiers   map[string]string `json:"identifiers,omitempty"`
	Hashes        map[string]string `json:"hashes,omitempty"`
	Subcomponents []Product         `json:"subcomponents,omitempty"`
}

// Parse reads a document and checks the fields that the site uses.
func Parse(data []byte) (*Doc, error) {
	var d Doc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("openvex: %w", err)
	}
	if d.Context != Context {
		return nil, fmt.Errorf("openvex: the context is %q, not %q", d.Context, Context)
	}
	for i, s := range d.Statements {
		if s.Vulnerability.Name == "" {
			return nil, fmt.Errorf("openvex: statement %d has no vulnerability name", i+1)
		}
		switch s.Status {
		case NotAffected, Affected, Fixed, UnderInvestigation:
		default:
			return nil, fmt.Errorf("openvex: statement %d has the status %q", i+1, s.Status)
		}
	}
	return &d, nil
}

// Read reads a document from a file.
func Read(file string) (*Doc, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	d, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return d, nil
}

// Marshal writes a document as indented JSON with a last newline.
func Marshal(d *Doc) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// State is the newest statement of one vulnerability for one product.
type State struct {
	Vulnerability string
	Status        string
	// Since is the time of the statement.
	Since time.Time
}

// time of a statement: its own, or the time of the document.
func (d *Doc) when(s Statement) time.Time {
	switch {
	case s.Timestamp != nil:
		return *s.Timestamp
	case d.Timestamp != nil:
		return *d.Timestamp
	}
	return time.Time{}
}

// States returns the newest statement of each vulnerability for the
// product. An empty product means each statement of the document. A
// statement names the product when it or one of its identifiers is the
// product. The result is sorted by the vulnerability.
func (d *Doc) States(product string) []State {
	newest := map[string]State{}
	for _, s := range d.Statements {
		if product != "" && !names(s, product) {
			continue
		}
		at := d.when(s)
		v := s.Vulnerability.Name
		if old, ok := newest[v]; ok && old.Since.After(at) {
			continue
		}
		newest[v] = State{Vulnerability: v, Status: s.Status, Since: at}
	}
	out := make([]State, 0, len(newest))
	for _, st := range newest {
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Vulnerability < out[j].Vulnerability })
	return out
}

func names(s Statement, product string) bool {
	for _, p := range s.Products {
		if p.ID == product {
			return true
		}
		for _, id := range p.Identifiers {
			if id == product {
				return true
			}
		}
	}
	return false
}

// Summary counts the states.
type Summary struct {
	Affected, NotAffected, Fixed, UnderInvestigation int
	// AffectedBy are the vulnerabilities with the state affected.
	AffectedBy []State
}

// Summarize counts the states of a list.
func Summarize(states []State) Summary {
	var s Summary
	for _, st := range states {
		switch st.Status {
		case Affected:
			s.Affected++
			s.AffectedBy = append(s.AffectedBy, st)
		case NotAffected:
			s.NotAffected++
		case Fixed:
			s.Fixed++
		case UnderInvestigation:
			s.UnderInvestigation++
		}
	}
	return s
}

// Text says the summary in one sentence for a page.
func (s Summary) Text() string {
	if s.Affected > 0 {
		ids := make([]string, 0, len(s.AffectedBy))
		for _, st := range s.AffectedBy {
			ids = append(ids, st.Vulnerability)
		}
		return fmt.Sprintf("Affected by %s.", strings.Join(ids, ", "))
	}
	var text string
	switch s.NotAffected {
	case 0:
		text = "No known vulnerability is in a Go module of this release."
	case 1:
		text = "No known vulnerability affects this release. 1 is in a dependency, but the code does not call it."
	default:
		text = fmt.Sprintf("No known vulnerability affects this release. %d are in a dependency, but the code does not call them.", s.NotAffected)
	}
	if s.UnderInvestigation > 0 {
		text += fmt.Sprintf(" %d under investigation.", s.UnderInvestigation)
	}
	return text
}

// Product is the identifier of a release in the file of the site: the
// package URL of the Go module at the version, for example
// pkg:golang/github.com/platform-kit-org/metal@v0.2.0. Scanners find the
// same identifier in the program.
func ProductID(repository, version string) string {
	return "pkg:golang/github.com/" + repository + "@" + version
}
