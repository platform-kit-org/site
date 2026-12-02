package site

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/platform-kit-org/site/internal/openvex"
	"github.com/platform-kit-org/site/internal/releases"
)

// builder makes the release pages of one site.
type builder struct {
	catalog *Catalog
	set     *releases.Set
	// root is the way from the page that is made now to the root.
	root string
}

// componentView is the data of the page of one component.
type componentView struct {
	Comp     Component
	Newest   *releaseView
	Pre      *releaseView
	Tabs     []tab
	Operator []link
	// Upgrade holds the releases with steps before an upgrade, oldest
	// first. Options are the versions that a reader can have.
	Upgrade  []upgradeItem
	Options  []string
	Releases []*releaseView
	Package  *packageView
}

type upgradeItem struct {
	Version string
	// Index is the place of the release in the list of all releases,
	// oldest first.
	Index int
	Steps []template.HTML
}

type packageView struct {
	Name    string
	Files   string
	Needs   []string
	Systems string
}

// listView is the data of the list of all releases.
type listView struct {
	Newest     []*releaseView
	Months     []monthView
	Components []Component
}

type monthView struct {
	Name     string
	Releases []*releaseView
}

// releaseComponents are the components that have releases, in the order of
// the catalog.
func (b *builder) releaseComponents() []Component {
	var out []Component
	for _, c := range b.catalog.Components {
		if len(b.set.Of(c.Name)) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// visible reports whether a release gets a page. The release of a
// component with packages needs the record of the site: a release that
// failed a check of the site gets no page.
func visible(comp Component, r *releases.Release) bool {
	return !comp.Packages || r.Packages != nil
}

func (b *builder) releasesOf(comp Component, root string) ([]*releaseView, error) {
	var out []*releaseView
	for _, r := range b.set.Of(comp.Name) {
		if !visible(comp, r) {
			continue
		}
		v, err := b.view(comp, r, root)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", comp.Name, r.Index.Version, err)
		}
		out = append(out, v)
	}
	return out, nil
}

// releasePages are the pages of the releases: the list, one page for each
// component with releases, and one page for each release.
func (b *builder) releasePages() ([]Page, error) {
	var pages []Page
	list := &listView{Components: b.releaseComponents()}
	b.root = "../"
	var all []*releaseView
	for _, comp := range list.Components {
		vs, err := b.releasesOf(comp, b.root)
		if err != nil {
			return nil, err
		}
		all = append(all, vs...)
		for _, v := range vs {
			if !v.Prerelease() {
				list.Newest = append(list.Newest, v)
				break
			}
		}
	}
	sortViews(all)
	for _, v := range all {
		name := monthYear(v.Date)
		if n := len(list.Months); n == 0 || list.Months[n-1].Name != name {
			list.Months = append(list.Months, monthView{Name: name})
		}
		m := &list.Months[len(list.Months)-1]
		m.Releases = append(m.Releases, v)
	}
	pages = append(pages, Page{
		Path: "releases/index.html", Root: "../", Title: "Releases · platform-kit",
		Description: "Each release of each component of platform-kit, newest first.",
		Current:     "releases/", Data: list, tmpl: "releases", Script: true,
	})
	for _, comp := range list.Components {
		b.root = "../../"
		cv, err := b.component(comp)
		if err != nil {
			return nil, err
		}
		pages = append(pages, Page{
			Path: "releases/" + comp.Name + "/index.html", Root: "../../", Title: comp.Name + " releases · platform-kit",
			Description: comp.Text, Current: "releases/", Data: cv, tmpl: "component", Script: true,
		})
		b.root = "../../../"
		vs, err := b.releasesOf(comp, b.root)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			pages = append(pages, Page{
				Path: v.Path + "index.html", Root: "../../../", Title: comp.Name + " " + v.Version + " · platform-kit",
				Description: v.Summary, Current: "releases/", Data: v, tmpl: "release", Script: true,
			})
		}
	}
	return pages, nil
}

func sortViews(vs []*releaseView) {
	// The views of each component come newest first; the list is by date.
	for i := 1; i < len(vs); i++ {
		for j := i; j > 0 && newer(vs[j], vs[j-1]); j-- {
			vs[j], vs[j-1] = vs[j-1], vs[j]
		}
	}
}

func newer(a, b *releaseView) bool {
	if !a.Date.Equal(b.Date) {
		return a.Date.After(b.Date)
	}
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	return a.R.Version.Compare(b.R.Version) > 0
}

func (b *builder) component(comp Component) (*componentView, error) {
	vs, err := b.releasesOf(comp, b.root)
	if err != nil {
		return nil, err
	}
	cv := &componentView{Comp: comp, Releases: vs}
	for _, v := range vs {
		if v.Prerelease() {
			if cv.Newest == nil && cv.Pre == nil {
				cv.Pre = v
			}
			continue
		}
		cv.Newest = v
		break
	}
	install := cv.Newest
	if install == nil {
		install = cv.Pre
	}
	if install != nil {
		cv.Tabs = installTabs(comp, install.R, false)
		cv.Operator = operator(install.R)
	}
	// Oldest first: the steps of each release after the version that the
	// reader has.
	for i := len(vs) - 1; i >= 0; i-- {
		v := vs[i]
		idx := len(vs) - 1 - i
		if i > 0 {
			cv.Options = append(cv.Options, v.Version)
		}
		if idx > 0 && len(v.Steps) > 0 {
			cv.Upgrade = append(cv.Upgrade, upgradeItem{Version: v.Version, Index: idx, Steps: v.Steps})
		}
	}
	if comp.Packages && install != nil {
		pv := &packageView{
			Name:    comp.Name,
			Files:   "/usr/bin/" + comp.Name + ", a man page for each command (man " + comp.Name + ", man " + comp.Name + "-<command>), completions for bash, zsh and fish",
			Systems: "Debian, Ubuntu, Fedora; amd64 and arm64",
		}
		if p := install.R.Index.Package; p != nil {
			for _, r := range p.Requires {
				pv.Needs = append(pv.Needs, "requires "+relation(r))
			}
			for _, r := range p.Recommends {
				pv.Needs = append(pv.Needs, "recommends "+relation(r))
			}
		}
		cv.Package = pv
	}
	return cv, nil
}

// newestVersions are the newest versions of each component for the start
// page.
func (b *builder) newestVersions() map[string]string {
	out := map[string]string{}
	for _, comp := range b.catalog.Components {
		for _, r := range b.set.Of(comp.Name) {
			if visible(comp, r) && !r.Version.Prerelease() {
				out[comp.Name] = r.Index.Version
				break
			}
		}
	}
	return out
}

// Atom feeds (RFC 4287).
type atomFeed struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Title   string      `xml:"title"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Links   []atomLink  `xml:"link"`
	Author  atomAuthor  `xml:"author"`
	Entries []atomEntry `xml:"entry"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
}

type atomAuthor struct {
	Name string `xml:"name"`
	URI  string `xml:"uri"`
}

type atomCategory struct {
	Term string `xml:"term,attr"`
}

type atomContent struct {
	Type string `xml:"type,attr"`
	Body string `xml:",chardata"`
}

type atomEntry struct {
	Title      string         `xml:"title"`
	ID         string         `xml:"id"`
	Link       atomLink       `xml:"link"`
	Updated    string         `xml:"updated"`
	Categories []atomCategory `xml:"category"`
	Summary    string         `xml:"summary"`
	Content    atomContent    `xml:"content"`
}

func atomTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// feed writes the Atom feed of a list of releases, newest first.
func (b *builder) feed(file, title, self string, vs []*releaseView) error {
	f := atomFeed{
		Title:   title,
		ID:      Origin + "/" + self,
		Updated: atomTime(time.Unix(0, 0)),
		Links:   []atomLink{{Href: Origin + "/" + self, Rel: "self"}, {Href: Origin + "/" + strings.TrimSuffix(self, "feed.xml")}},
		Author:  atomAuthor{Name: "platform-kit", URI: Origin + "/"},
	}
	if len(vs) > 0 {
		f.Updated = atomTime(vs[0].Date)
	}
	for _, v := range vs {
		e := atomEntry{
			Title:   v.Name + " " + v.Version,
			ID:      "tag:platform-kit.org," + v.Date.UTC().Format("2006-01-02") + ":/" + strings.TrimSuffix(v.Path, "/"),
			Link:    atomLink{Href: Origin + "/" + v.Path},
			Updated: atomTime(v.Date),
			Summary: v.Summary,
			Content: atomContent{Type: "html", Body: string(v.Notes)},
		}
		e.Categories = append(e.Categories, atomCategory{v.Name})
		if v.R.Index.Notes.Security {
			e.Categories = append(e.Categories, atomCategory{"security"})
		}
		if v.Prerelease() {
			e.Categories = append(e.Categories, atomCategory{"pre-release"})
		}
		f.Entries = append(f.Entries, e)
	}
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")
	if err := enc.Encode(f); err != nil {
		return err
	}
	buf.WriteByte('\n')
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, buf.Bytes(), 0o644)
}

// feeds writes /releases/feed.xml and /releases/<component>/feed.xml.
func (b *builder) feeds(out string) error {
	b.root = "../"
	var all []*releaseView
	for _, comp := range b.releaseComponents() {
		vs, err := b.releasesOf(comp, b.root)
		if err != nil {
			return err
		}
		if err := b.feed(filepath.Join(out, "releases", comp.Name, "feed.xml"), comp.Name+" releases", "releases/"+comp.Name+"/feed.xml", vs); err != nil {
			return err
		}
		all = append(all, vs...)
	}
	sortViews(all)
	return b.feed(filepath.Join(out, "releases", "feed.xml"), "platform-kit releases", "releases/feed.xml", all)
}

// packagesView is the data of the page /packages/.
type packagesView struct {
	Origin string
	// Fingerprint is the fingerprint of the project key in groups of 4, or
	// empty.
	Fingerprint string
	// Names are the packages, for the install command.
	Names      string
	Newest     int
	Components []packagesComponent
}

type packagesComponent struct {
	Name     string
	Releases []packagesRelease
}

type packagesRelease struct {
	Component, Version, Page, Deb, RPM string
}

// packagesPage is the page /packages/: the install steps and the releases
// in the repositories.
func (b *builder) packagesPage(fpr string) Page {
	v := &packagesView{Origin: Origin, Fingerprint: groups(fpr), Newest: Published}
	var names []string
	for _, comp := range b.catalog.Components {
		if !comp.Packages {
			continue
		}
		names = append(names, comp.Name)
		pc := packagesComponent{Name: comp.Name}
		for _, r := range b.set.Published(comp.Name, Published) {
			pc.Releases = append(pc.Releases, packagesRelease{
				Component: comp.Name, Version: r.Index.Version,
				Page: "../releases/" + comp.Name + "/" + r.Index.Version + "/",
				Deb:  r.Packages.Deb.Version, RPM: r.Packages.RPM.Version,
			})
		}
		if len(pc.Releases) > 0 {
			v.Components = append(v.Components, pc)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	v.Names = strings.Join(names, " ")
	return Page{
		Path: "packages/index.html", Root: "../", Title: "Packages · platform-kit",
		Description: "The APT and DNF repositories of platform-kit: the key, the install steps and the packages.",
		Current:     "packages/", Data: v, tmpl: "packages",
	}
}

// groups writes a fingerprint in groups of 4 digits, with two spaces in the
// middle, as gpg shows it.
func groups(fpr string) string {
	fpr = strings.ToUpper(strings.ReplaceAll(fpr, " ", ""))
	var parts []string
	for i := 0; i < len(fpr); i += 4 {
		end := min(i+4, len(fpr))
		if i == len(fpr)/2 && i > 0 {
			parts = append(parts, "")
		}
		parts = append(parts, fpr[i:end])
	}
	return strings.Join(parts, " ")
}

// vexComponent is one component on the page /vex/.
type vexComponent struct {
	Name    string
	Version int
	Updated string
	// Releases are the newest releases with their state of today.
	Releases []vexRelease
}

type vexRelease struct {
	Component, Version, Text string
}

// vexPage is the page /vex/: the daily VEX file of each component and the
// state of today of its newest releases.
func (b *builder) vexPage() Page {
	var out []vexComponent
	for _, comp := range b.catalog.Components {
		d := b.set.Daily[comp.Name]
		if d == nil {
			continue
		}
		vc := vexComponent{Name: comp.Name, Version: d.Version}
		if d.Timestamp != nil {
			vc.Updated = longDate(*d.Timestamp)
		}
		n := 0
		for _, r := range b.set.Of(comp.Name) {
			if n == Published || !visible(comp, r) {
				continue
			}
			n++
			text := openvex.Summarize(d.States(r.Product())).Text()
			if s := b.today(comp, r); s != nil && s.Affected > 0 {
				var since []string
				for _, st := range s.AffectedBy {
					since = append(since, st.Vulnerability+" since "+shortDate(st.Since))
				}
				text = "Affected by " + strings.Join(since, ", ") + "."
			}
			vc.Releases = append(vc.Releases, vexRelease{Component: comp.Name, Version: r.Index.Version, Text: text})
		}
		out = append(out, vc)
	}
	return Page{
		Path: "vex/index.html", Root: "../", Title: "Known vulnerabilities · platform-kit",
		Description: "The daily VEX files of the components of platform-kit: the state of each known vulnerability for each release.",
		Current:     "vex/", Data: out, tmpl: "vex",
	}
}
