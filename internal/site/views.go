package site

import (
	"fmt"
	"html/template"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/platform-kit-org/kit/release"

	"github.com/platform-kit-org/site/internal/openvex"
	"github.com/platform-kit-org/site/internal/releases"
)

// Origin is the address of the site. The feeds and the commands of the
// pages use it.
const Origin = "https://platform-kit.org"

// SiteRepository is the repository of this site. Its releases
// pkg/<component>/<version> hold the packages.
const SiteRepository = "platform-kit-org/site"

// badge is a short label next to a release.
type badge struct {
	Text  string
	Class string
}

// link is a text with an address.
type link struct {
	Text string
	URL  string
}

// tab is one way to install, in a group of tabs.
type tab struct {
	ID    string
	Label string
	Code  string
	Note  template.HTML
}

// fileRow is one row of the table of the files on GitHub.
type fileRow struct {
	Files []link
	What  template.HTML
	Size  string
}

// pkgRow is one row of the table of the packages.
type pkgRow struct {
	File  link
	Size  string
	Tests []testResult
}

type testResult struct {
	System string
	Passed bool
}

// fact is a name and its value, for the table "Built from".
type fact struct {
	Name  string
	Value template.HTML
}

// releaseView is the data of the page of one release, and of its line in
// the lists and the feeds.
type releaseView struct {
	Comp      Component
	R         *releases.Release
	Name      string
	Version   string
	Date      time.Time
	Summary   string
	Badges    []badge
	Chips     []string
	Check     string
	Tabs      []tab
	Operator  []link
	Notes     template.HTML
	Packages  []pkgRow
	PkgNote   string
	Files     []fileRow
	Verify    string
	BuiltFrom []fact
	Steps     []template.HTML
	// Channel is "testing" when the packages are on the site, "GitHub"
	// when only the release of the site has them, or empty.
	Channel string
	// Path is the address of the page below the root of the site.
	Path string
}

func (v *releaseView) Prerelease() bool { return v.R.Version.Prerelease() }

// Kicker is the line above the title of a release page.
func (v *releaseView) Kicker() string {
	s := v.Name + " · " + longDate(v.Date)
	if v.Channel == "testing" {
		s += " · channel testing"
	}
	return s
}

func longDate(t time.Time) string  { return t.UTC().Format("2 January 2006") }
func shortDate(t time.Time) string { return t.UTC().Format("2 Jan 2006") }
func dayMonth(t time.Time) string  { return t.UTC().Format("2 Jan") }
func monthYear(t time.Time) string { return t.UTC().Format("January 2006") }

// short returns the first 7 characters of a commit.
func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// size says a number of bytes the way the pages do: 14.2 MB, 90 KB.
func size(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n >= 1_000_000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%d KB", (n+500)/1000)
	}
	return fmt.Sprintf("%d B", n)
}

// fingerprint shows the last 16 digits of a fingerprint in groups of 4.
func fingerprint(fpr string) string {
	fpr = strings.ToUpper(strings.ReplaceAll(fpr, " ", ""))
	if len(fpr) > 16 {
		fpr = fpr[len(fpr)-16:]
	}
	var parts []string
	for len(fpr) > 4 {
		parts = append(parts, fpr[:4])
		fpr = fpr[4:]
	}
	return strings.Join(append(parts, fpr), " ")
}

// Published is the number of the newest releases of each component whose
// packages are on the site. Older packages stay in the releases of the site.
const Published = 3

// debVersion and rpmVersion are the upstream versions of the packages: a
// pre-release 0.2.0-rc.1 is 0.2.0~rc.1, which apt and dnf sort before 0.2.0.
func upstream(number string) string { return strings.Replace(number, "-", "~", 1) }

// poolPath is the place of a .deb in the APT repository.
func poolPath(component, file string) string {
	return "packages/deb/pool/main/" + component[:1] + "/" + component + "/" + file
}

// rpmPath is the place of an .rpm in the DNF repository.
func rpmPath(file string) string { return "packages/rpm/testing/" + file }

// siteReleaseURL is the address of a file of the release of the site.
func siteReleaseURL(tag, file string) string {
	return "https://github.com/" + SiteRepository + "/releases/download/" + url.PathEscape(tag) + "/" + url.PathEscape(file)
}

func siteReleasePage(tag string) string {
	return "https://github.com/" + SiteRepository + "/releases/tag/" + tag
}

// view makes the data of a release. root is the way from the page to the
// root of the site.
func (b *builder) view(comp Component, r *releases.Release, root string) (*releaseView, error) {
	idx := r.Index
	v := &releaseView{
		Comp:    comp,
		R:       r,
		Name:    comp.Name,
		Version: idx.Version,
		Date:    r.Date(),
		Summary: idx.Summary,
		Path:    "releases/" + comp.Name + "/" + idx.Version + "/",
	}
	notes, err := markdown(idx.Notes.Markdown)
	if err != nil {
		return nil, err
	}
	v.Notes = notes
	for _, s := range idx.Notes.Steps {
		h, err := inline(s)
		if err != nil {
			return nil, err
		}
		v.Steps = append(v.Steps, h)
	}
	v.Badges = b.badges(comp, r)
	v.Chips = chips(comp, r)
	if r.Packages != nil {
		v.Channel = "GitHub"
		if b.onPages(comp.Name, r) {
			v.Channel = "testing"
		}
	}
	v.Check = check(r)
	v.Tabs = installTabs(comp, r, true)
	v.Operator = operator(r)
	v.Packages, v.PkgNote = packages(comp, r, v.Channel == "testing", root)
	v.Files = b.files(comp, r)
	v.Verify = verifyBlock(r)
	v.BuiltFrom = builtFrom(r)
	return v, nil
}

func (b *builder) badges(comp Component, r *releases.Release) []badge {
	var out []badge
	idx := r.Index
	if s := b.today(comp, r); s != nil && s.Affected > 0 {
		out = append(out, badge{"affected today", "pk-badge-alert"})
	}
	if idx.Notes.Security {
		out = append(out, badge{"security", "pk-badge-alert"})
	}
	switch n := len(idx.Notes.Steps); n {
	case 0:
	case 1:
		out = append(out, badge{"1 step", "pk-badge-steps"})
	default:
		out = append(out, badge{fmt.Sprintf("%d steps", n), "pk-badge-steps"})
	}
	if idx.First {
		out = append(out, badge{"first release", ""})
	}
	if r.Version.Prerelease() {
		out = append(out, badge{"pre-release", ""})
	}
	return out
}

// chips name what a release has: packages, an image, or a Go module.
func chips(comp Component, r *releases.Release) []string {
	var out []string
	if r.Packages != nil {
		out = append(out, "deb", "rpm")
	}
	if r.Index.Image != nil {
		out = append(out, "image")
	}
	if !comp.Packages {
		out = append(out, "Go module")
	}
	return out
}

// today returns the summary of the VEX file of today for a release, or nil.
func (b *builder) today(comp Component, r *releases.Release) *openvex.Summary {
	d := b.set.Daily[comp.Name]
	if d == nil {
		return nil
	}
	s := openvex.Summarize(d.States(r.Product()))
	return &s
}

// onPages reports whether the packages of a release are in the
// repositories of the site: the newest releases with packages.
func (b *builder) onPages(component string, r *releases.Release) bool {
	for _, p := range b.set.Published(component, Published) {
		if p == r {
			return true
		}
	}
	return false
}

// check is the line of the checks of the site.
func check(r *releases.Release) string {
	p := r.Packages
	if p == nil {
		return ""
	}
	parts := []string{}
	if wf := p.Verify.Workflow; wf != "" {
		at := ""
		if i := strings.LastIndex(wf, "@"); i >= 0 {
			at = " at " + short(wf[i+1:])
		}
		parts = append(parts, "provenance from the kit workflow"+at)
	}
	if p.Verify.Signature != "" {
		parts = append(parts, "checksums signed by the release subkey "+fingerprint(p.Verify.Signature))
	}
	if p.Verify.ReleaseAttestation {
		parts = append(parts, "the release attestation of GitHub")
	}
	var systems, archs []string
	for _, t := range p.Tests {
		if !t.Passed {
			continue
		}
		systems = appendNew(systems, t.System)
		archs = appendNew(archs, t.Arch)
	}
	if len(systems) > 0 {
		parts = append(parts, fmt.Sprintf("install tests on %s (%s)", join(systems), strings.Join(archs, ", ")))
	}
	return fmt.Sprintf("Checked by the site on %s: %s.", shortDate(p.Verify.Date), join(parts))
}

func appendNew(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// join joins words with commas and "and".
func join(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// installTabs are the ways to install a release. pin is true on the page of
// a release: the commands name its version.
func installTabs(comp Component, r *releases.Release, pin bool) []tab {
	idx := r.Index
	var out []tab
	if r.Packages != nil {
		deb, rpm := comp.Name, comp.Name
		if pin {
			deb += "=" + r.Packages.Deb.Version
			rpm += "-" + upstream(idx.Number)
		}
		out = append(out,
			tab{ID: "deb", Label: "Debian and Ubuntu", Code: "sudo apt update\nsudo apt install " + deb},
			tab{ID: "rpm", Label: "Fedora", Code: "sudo dnf install " + rpm},
		)
	}
	if a, ok := r.Asset("archive", "amd64"); ok {
		out = append(out, tab{
			ID:    "archive",
			Label: "Archive",
			Code:  "curl -fsSLO " + a.URL + "\ntar -xzf " + a.Name + "\nsudo install -m 0755 " + comp.Name + " /usr/local/bin/",
			Note:  template.HTML(`For other Linux systems, and for arm64 with the file <code>` + template.HTMLEscapeString(strings.Replace(a.Name, "amd64", "arm64", 1)) + `</code>. Verify the archive first: <a href="#verify">Verify a download</a>.`), //nolint:gosec // the name is escaped.
		})
	}
	if !comp.Packages {
		module := "github.com/" + idx.Repository
		out = append(out, tab{ID: "go", Label: "Go module", Code: "go get " + module + "@" + idx.Version})
	}
	return out
}

// operator names the image and the manifests of a release with an image.
func operator(r *releases.Release) []link {
	img := r.Index.Image
	if img == nil {
		return nil
	}
	out := []link{}
	if a, ok := r.Asset("manifest", ""); ok {
		out = append(out, link{a.Name, a.URL})
	}
	name := img.Name
	if img.Tag != "" {
		name += ":" + img.Tag
	}
	out = append(out, link{name, "https://" + img.Name})
	return out
}

func packages(comp Component, r *releases.Release, onPages bool, root string) ([]pkgRow, string) {
	p := r.Packages
	if p == nil {
		return nil, ""
	}
	var rows []pkgRow
	for _, f := range p.Packages() {
		u := siteReleaseURL(p.Tag, f.Name)
		if onPages {
			if f.Kind == "deb" {
				u = root + poolPath(comp.Name, f.Name)
			} else {
				u = root + rpmPath(f.Name)
			}
		}
		row := pkgRow{File: link{f.Name, u}, Size: size(f.Size)}
		for _, t := range p.TestsOf(f.Kind, f.Arch) {
			row.Tests = append(row.Tests, testResult{t.System, t.Passed})
		}
		rows = append(rows, row)
	}
	note := "Built from the source archive of the release with dpkg-buildpackage and rpmbuild, after Debian Policy and the Fedora Packaging Guidelines."
	var lint []string
	for _, l := range []string{p.Deb.Lint, p.RPM.Lint} {
		if l != "" {
			lint = append(lint, strings.TrimSuffix(l, "."))
		}
	}
	if len(lint) > 0 {
		note += " " + strings.Join(lint, ". ") + "."
	}
	return rows, note
}

// files are the rows of the table of the files on GitHub, one for each kind.
func (b *builder) files(comp Component, r *releases.Release) []fileRow {
	idx := r.Index
	group := func(kinds ...string) ([]link, int64, int) {
		var ls []link
		var total int64
		n := 0
		for _, a := range idx.Assets {
			for _, k := range kinds {
				if a.Kind == k {
					ls = append(ls, link{a.Name, a.URL})
					total += a.Size
					n++
				}
			}
		}
		return ls, total, n
	}
	var rows []fileRow
	add := func(what template.HTML, kinds ...string) {
		ls, total, n := group(kinds...)
		if len(ls) == 0 {
			return
		}
		s := size(total)
		if n > 1 && total > 0 && kinds[0] != "checksums" {
			s = fmt.Sprintf("%d × %s", n, size(total/int64(n)))
		}
		rows = append(rows, fileRow{Files: ls, What: what, Size: s})
	}
	add("The program, completions, man pages", "archive")
	add("SHA-256 of each file, OpenPGP signature", "checksums", "signature")
	add("SBOM of each archive, in SPDX and CycloneDX", "sbom-spdx", "sbom-cyclonedx")
	add("SLSA v1 provenance of all files", "provenance")
	add("Signed SBOM attestations of the archives", "sbom-attestations")
	add(b.vexText(comp, r), "openvex")
	add("The source with all Go modules. The packages come from it.", "source")
	add("The operator manifests, image by digest", "manifest")
	add("The index of this release, for tools", "index")
	return rows
}

// vexText says the result of the VEX file of the release day and of today.
func (b *builder) vexText(comp Component, r *releases.Release) template.HTML {
	var parts []string
	if r.DayVEX != nil {
		parts = append(parts, "On the release day: "+openvex.Summarize(r.DayVEX.States("")).Text())
	} else {
		parts = append(parts, "The known vulnerabilities on the release day.")
	}
	if d := b.set.Daily[comp.Name]; d != nil {
		s := openvex.Summarize(d.States(r.Product()))
		when := ""
		if d.Timestamp != nil {
			when = " (last change " + shortDate(*d.Timestamp) + ")"
		}
		text := "Today" + when + ": " + s.Text()
		if s.Affected > 0 {
			var since []string
			for _, st := range s.AffectedBy {
				since = append(since, st.Vulnerability+" since "+shortDate(st.Since))
			}
			text = "Today" + when + ": affected by " + strings.Join(since, ", ") + "."
		}
		parts = append(parts, text)
	}
	h := template.HTMLEscapeString(strings.Join(parts, " "))
	if b.set.Daily[comp.Name] != nil {
		h += ` <a href="` + template.HTMLEscapeString(b.root+"vex/"+comp.Name+".openvex.json") + `">Daily file</a>`
	}
	return template.HTML(h) //nolint:gosec // the parts are escaped.
}

// verifyBlock is the block "Verify a download" with the names of the release.
func verifyBlock(r *releases.Release) string {
	idx := r.Index
	n := release.Names{Component: idx.Component, Version: r.Version}
	subject := n.Index()
	if a, ok := r.Asset("archive", "amd64"); ok {
		subject = a.Name
	}
	return strings.Join([]string{
		"curl -fsSL " + Origin + "/packages/platform-kit.asc | gpg --import",
		"gpg --verify " + n.Signature() + " " + n.Checksums(),
		"sha256sum -c --ignore-missing " + n.Checksums(),
		"gh attestation verify " + subject + " -R " + idx.Repository + " \\",
		"  --signer-workflow platform-kit-org/kit/.github/workflows/release.yml",
		"gh release verify " + idx.Version + " -R " + idx.Repository,
	}, "\n")
}

func builtFrom(r *releases.Release) []fact {
	idx := r.Index
	esc := template.HTMLEscapeString
	a := func(text, u string) template.HTML {
		return template.HTML(`<a href="` + esc(u) + `">` + esc(text) + `</a>`) //nolint:gosec // escaped.
	}
	out := []fact{{"Source", a(idx.Repository+" "+short(idx.Commit), "https://github.com/"+idx.Repository+"/commit/"+idx.Commit)}}
	if idx.Build.Go != "" {
		out = append(out, fact{"Go", template.HTML(esc(idx.Build.Go))}) //nolint:gosec // escaped.
	}
	kit := false
	for _, d := range idx.Dependencies {
		name := path.Base(d.Module)
		value := d.Version
		if d.Commit != "" {
			value = d.Commit
		}
		if name == "kit" {
			kit = true
		}
		out = append(out, fact{name, a(value, "https://pkg.go.dev/"+d.Module+"@"+d.Version)})
	}
	if !kit && idx.Build.Kit != "" {
		out = append(out, fact{"kit", a(short(idx.Build.Kit), "https://github.com/platform-kit-org/kit/commit/"+idx.Build.Kit)})
	}
	if img := idx.Image; img != nil {
		digest := img.Digest
		if len(digest) > 19 {
			digest = digest[:11] + "…" + digest[len(digest)-4:]
		}
		var archs []string
		for _, p := range img.Platforms {
			archs = append(archs, path.Base(p))
		}
		sort.Strings(archs)
		out = append(out, fact{"Image", template.HTML(esc(digest + ", " + join(archs)))}) //nolint:gosec // escaped.
	}
	return out
}

// relation says one relation of the package of a component.
func relation(rel release.Relation) string {
	if rel.Version == "" {
		return rel.Name
	}
	return rel.Name + " " + rel.Version
}
