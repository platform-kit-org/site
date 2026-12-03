package packaging

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/platform-kit-org/kit/release"
)

// Input is what the packages of one release are made from.
type Input struct {
	// Index is release.json of the release.
	Index *release.Index
	// History are the release.json files of the older releases of the
	// component. The changelogs have one entry for each.
	History []*release.Index
	// Archive is the source archive of the release, and Source what it
	// holds.
	Archive string
	Source  *Source
	// Dir is the folder packaging/ of this repository.
	Dir string
	// Maintainer is the name and the address of the maintainer of the
	// packages, "Name <address>".
	Maintainer string
	// Components are the names of the components of platform-kit: a
	// relation to one of them is a relation to its package.
	Components []string
	Map        Map
}

// Origin is the address of the site: the changelogs link the notes there.
const Origin = "https://platform-kit.org"

func (in Input) name() string   { return in.Index.Component }
func (in Input) number() string { return in.Index.Number }

// notesURL is the page of a release on the site.
func notesURL(idx *release.Index) string {
	return Origin + "/releases/" + idx.Component + "/" + idx.Version + "/"
}

// releases are the releases of the changelog, newest first: this release
// and the older ones of the history.
func (in Input) releases() ([]*release.Index, error) {
	v, err := release.ParseVersion(in.Index.Version)
	if err != nil {
		return nil, err
	}
	out := []*release.Index{in.Index}
	for _, h := range in.History {
		hv, err := release.ParseVersion(h.Version)
		if err != nil {
			return nil, err
		}
		if h.Component == in.name() && hv.Compare(v) < 0 {
			out = append(out, h)
		}
	}
	sort.SliceStable(out[1:], func(i, j int) bool {
		a, _ := release.ParseVersion(out[1+i].Version)
		b, _ := release.ParseVersion(out[1+j].Version)
		return a.Compare(b) > 0
	})
	return out, nil
}

// wrap breaks a text into lines of at most width characters.
func wrap(text string, width int) []string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(text) {
		if line != "" && len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = w
			continue
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// DebChangelog is debian/changelog: one entry for each release.
func (in Input) DebChangelog() (string, error) {
	rs, err := in.releases()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i, r := range rs {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s (%s) testing; urgency=medium\n\n", r.Component, DebVersion(r.Number))
		for j, line := range wrap("Release "+r.Version+": "+r.Summary, 74) {
			if j == 0 {
				fmt.Fprintf(&b, "  * %s\n", line)
			} else {
				fmt.Fprintf(&b, "    %s\n", line)
			}
		}
		fmt.Fprintf(&b, "    Notes: %s\n", notesURL(r))
		fmt.Fprintf(&b, "\n -- %s  %s\n", in.Maintainer, r.Date.UTC().Format(time.RFC1123Z))
	}
	return b.String(), nil
}

// RPMChangelog is the %changelog of the spec file.
func (in Input) RPMChangelog() (string, error) {
	rs, err := in.releases()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i, r := range rs {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "* %s %s - %s-1\n", r.Date.UTC().Format("Mon Jan 02 2006"), in.Maintainer, Upstream(r.Number))
		for j, line := range wrap("Release "+r.Version+": "+r.Summary, 76) {
			if j == 0 {
				fmt.Fprintf(&b, "- %s\n", line)
			} else {
				fmt.Fprintf(&b, "  %s\n", line)
			}
		}
		fmt.Fprintf(&b, "  Notes: %s\n", notesURL(r))
	}
	return b.String(), nil
}

// DebCopyright is debian/copyright in the machine-readable format (DEP-5):
// the component, the packaging, and each license file of vendor/.
func (in Input) DebCopyright() string {
	s := in.Source
	idx := in.Index
	var b strings.Builder
	b.WriteString("Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\n")
	fmt.Fprintf(&b, "Upstream-Name: %s\n", idx.Component)
	fmt.Fprintf(&b, "Upstream-Contact: https://github.com/%s/issues\n", idx.Repository)
	fmt.Fprintf(&b, "Source: https://github.com/%s/releases/download/%s/%s\n", idx.Repository, idx.Version, path.Base(in.Archive))
	b.WriteString("Comment: The source archive of the release has all Go modules of the\n")
	b.WriteString(" program in vendor/, at the versions that the release tested. Each module\n")
	b.WriteString(" has its own Files paragraph below.\n")
	root := s.Licenses[0]
	paragraph := func(files string, holders []string, license string) {
		fmt.Fprintf(&b, "\nFiles: %s\n", files)
		if len(holders) == 0 {
			holders = []string{"The authors of " + strings.TrimPrefix(strings.TrimSuffix(files, "/*"), "vendor/")}
		}
		fmt.Fprintf(&b, "Copyright: %s\n", holders[0])
		for _, h := range holders[1:] {
			fmt.Fprintf(&b, " %s\n", h)
		}
		fmt.Fprintf(&b, "License: %s\n", license)
	}
	rootHolders := root.Copyright
	if len(rootHolders) == 0 {
		rootHolders = []string{"The platform-kit authors"}
	}
	paragraph("*", rootHolders, debLicense(root.IDs))
	paragraph("debian/*", []string{"The platform-kit authors"}, debLicense(root.IDs))
	// One paragraph for each folder: a module can have more than one license
	// file (LICENSE and LICENSE-docs), and DEP-5 refuses a pattern twice.
	var dirs []string
	byDir := map[string]*LicenseFile{}
	for _, l := range s.Licenses[1:] {
		d, ok := byDir[l.Dir()]
		if !ok {
			d = &LicenseFile{Path: l.Path}
			byDir[l.Dir()] = d
			dirs = append(dirs, l.Dir())
		}
		for _, id := range l.IDs {
			d.IDs = appendNew(d.IDs, id)
		}
		for _, c := range l.Copyright {
			d.Copyright = appendNew(d.Copyright, c)
		}
	}
	for _, dir := range dirs {
		d := byDir[dir]
		paragraph(dir+"/*", d.Copyright, debLicense(d.IDs))
	}
	// One stand-alone paragraph with the text of each license.
	texts := map[string]string{}
	for _, l := range s.Licenses {
		if len(l.IDs) == 1 {
			if _, ok := texts[l.IDs[0]]; !ok {
				texts[l.IDs[0]] = l.Text
			}
		}
	}
	for _, id := range s.LicenseIDs() {
		fmt.Fprintf(&b, "\nLicense: %s\n", debName(id))
		if common, ok := commonLicenses[id]; ok {
			fmt.Fprintf(&b, " On Debian systems, the full text of the license is in\n /usr/share/common-licenses/%s.\n", common)
			continue
		}
		text, ok := texts[id]
		if !ok {
			// The text is in a file with more than one license.
			for _, l := range s.Licenses {
				for _, x := range l.IDs {
					if x == id && text == "" {
						text = l.Text
					}
				}
			}
		}
		b.WriteString(indent(text))
	}
	return b.String()
}

// commonLicenses are the licenses with a file in /usr/share/common-licenses.
var commonLicenses = map[string]string{
	"Apache-2.0":   "Apache-2.0",
	"MPL-2.0":      "MPL-2.0",
	"GPL-2.0":      "GPL-2",
	"GPL-3.0":      "GPL-3",
	"LGPL-2.1":     "LGPL-2.1",
	"LGPL-3.0":     "LGPL-3",
	"CC0-1.0":      "CC0-1.0",
	"GPL-2.0-only": "GPL-2",
	"GPL-3.0-only": "GPL-3",
}

// debName is the short name of a license in debian/copyright: the SPDX
// identifier, with the names of the copyright format where they differ.
func debName(id string) string {
	switch id {
	case "MIT":
		return "Expat"
	case "BSD-3-Clause":
		return "BSD-3-clause"
	case "BSD-2-Clause":
		return "BSD-2-clause"
	}
	return id
}

func debLicense(ids []string) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = debName(id)
	}
	return strings.Join(names, " and ")
}

// indent writes a license text as the continuation lines of a field.
func indent(text string) string {
	var b strings.Builder
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n \t"), "\n")
	// Leading empty lines are left out.
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for _, line := range lines {
		line = strings.TrimRight(strings.ReplaceAll(line, "\t", "    "), " ")
		if line == "" {
			b.WriteString(" .\n")
			continue
		}
		b.WriteString(" " + line + "\n")
	}
	return b.String()
}

// DebRelations is debian/relations.mk: the Depends and the Recommends of
// the package for each architecture. debian/rules gives them to
// dh_gencontrol.
func (in Input) DebRelations() (string, error) {
	var b strings.Builder
	b.WriteString("# The relations of the package for each architecture. pk-site package\n")
	b.WriteString("# writes this file from packaging.yaml of the release and\n")
	b.WriteString("# packaging/relations.yaml of the site.\n")
	for _, a := range Arches {
		r, err := in.Map.Resolve(in.Index.Package, "deb", a.Deb, in.Components)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "PK_DEPENDS_%s := %s\n", a.Deb, strings.Join(r.Requires, ", "))
		fmt.Fprintf(&b, "PK_RECOMMENDS_%s := %s\n", a.Deb, strings.Join(r.Recommends, ", "))
	}
	return b.String(), nil
}

// RPMRelations are the Requires and Recommends lines of the spec file. A
// relation with the same name on both architectures has no %ifarch.
func (in Input) RPMRelations() (string, error) {
	x86, err := in.Map.Resolve(in.Index.Package, "rpm", "amd64", in.Components)
	if err != nil {
		return "", err
	}
	arm, err := in.Map.Resolve(in.Index.Package, "rpm", "arm64", in.Components)
	if err != nil {
		return "", err
	}
	var common, onlyX86, onlyARM []string
	for _, f := range []struct {
		field    string
		x86, arm []string
	}{{"Requires", x86.Requires, arm.Requires}, {"Recommends", x86.Recommends, arm.Recommends}} {
		for _, s := range f.x86 {
			if contains(f.arm, s) {
				common = append(common, f.field+": "+s)
			} else {
				onlyX86 = append(onlyX86, f.field+": "+s)
			}
		}
		for _, s := range f.arm {
			if !contains(f.x86, s) {
				onlyARM = append(onlyARM, f.field+": "+s)
			}
		}
	}
	lines := common
	for _, block := range []struct {
		arch  string
		lines []string
	}{{"x86_64", onlyX86}, {"aarch64", onlyARM}} {
		if len(block.lines) > 0 {
			lines = append(lines, "%ifarch "+block.arch)
			lines = append(lines, block.lines...)
			lines = append(lines, "%endif")
		}
	}
	return strings.Join(lines, "\n"), nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// rpmModuleVersion is the version of a Go module in the form of RPM: no
// leading v, and a "~" for each "-", so a pre-release sorts first.
func rpmModuleVersion(v string) string {
	return strings.ReplaceAll(strings.TrimPrefix(v, "v"), "-", "~")
}

// Provides are the lines Provides: bundled(golang(<module>)) = <version> of
// the Fedora Packaging Guidelines for each module of vendor/.
func (in Input) Provides() string {
	var lines []string
	for _, m := range in.Source.Modules {
		lines = append(lines, fmt.Sprintf("Provides:       bundled(golang(%s)) = %s", m.Path, rpmModuleVersion(m.Version)))
	}
	return strings.Join(lines, "\n")
}

// LicenseInstall are the lines of %install that copy each license file and
// each NOTICE file into the license folder of the package, at its path in
// the source. Two modules often have a file with the same name, so a
// relative %license line, which drops the folder, is not enough. Many
// modules have the same text: a copy becomes a relative link to the first
// file with that text.
func (in Input) LicenseInstall() string {
	const dir = "%{buildroot}%{_licensedir}/%{name}/"
	var lines []string
	first := map[string]string{}
	for _, l := range append(append([]LicenseFile{}, in.Source.Licenses...), in.Source.Notices...) {
		if f, ok := first[l.Text]; ok {
			lines = append(lines, "install -d "+dir+path.Dir(l.Path), "ln -sr "+dir+f+" "+dir+l.Path)
			continue
		}
		first[l.Text] = l.Path
		lines = append(lines, "install -Dpm 0644 "+l.Path+" "+dir+l.Path)
	}
	return strings.Join(lines, "\n")
}

// GoMinimum is the Go release that go.mod needs, as major.minor and as the
// full version.
func (in Input) GoMinimum() (minor, full string) {
	full = in.Source.Go
	parts := strings.SplitN(full, ".", 3)
	if len(parts) >= 2 {
		minor = parts[0] + "." + parts[1]
	}
	return minor, full
}

// values are the values of the placeholders @NAME@ of the files of
// packaging/<name>/.
func (in Input) values(dist string) (map[string]string, error) {
	minor, full := in.GoMinimum()
	idx := in.Index
	v := map[string]string{
		"NAME":       idx.Component,
		"NUMBER":     idx.Number,
		"UPSTREAM":   Upstream(idx.Number),
		"COMMIT":     idx.Commit,
		"REPOSITORY": idx.Repository,
		"GOMINOR":    minor,
		"GO":         full,
		"MAINTAINER": in.Maintainer,
		"TOP":        in.Source.Top,
		"SOURCE":     path.Base(in.Archive),
	}
	if dist == "rpm" {
		cl, err := in.RPMChangelog()
		if err != nil {
			return nil, err
		}
		rel, err := in.RPMRelations()
		if err != nil {
			return nil, err
		}
		v["LICENSE"] = strings.Join(in.Source.LicenseIDs(), " AND ")
		v["PROVIDES"] = in.Provides()
		v["RELATIONS"] = rel
		v["LICENSEINSTALL"] = in.LicenseInstall()
		v["CHANGELOG"] = strings.TrimSuffix(cl, "\n")
	}
	return v, nil
}

var placeholderRE = regexp.MustCompile(`@([A-Z][A-Z0-9]*)@`)

// fill replaces each placeholder. A placeholder without a value is an error.
func fill(text string, values map[string]string, file string) (string, error) {
	var missing []string
	out := placeholderRE.ReplaceAllStringFunc(text, func(m string) string {
		key := m[1 : len(m)-1]
		v, ok := values[key]
		if !ok {
			missing = append(missing, m)
			return m
		}
		return v
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("%s: no value for %s", file, strings.Join(missing, ", "))
	}
	return out, nil
}

// PrepareDeb writes the Debian source into out: the file
// <name>_<upstream>.orig.tar.gz (the source archive, with no change), and
// the folder <name>-<upstream> with the source and debian/. It returns the
// folder.
func PrepareDeb(in Input, out string) (string, error) {
	name, up := in.name(), Upstream(in.number())
	dir := filepath.Join(out, name+"-"+up)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := copyFile(in.Archive, filepath.Join(out, name+"_"+up+".orig.tar.gz")); err != nil {
		return "", err
	}
	if err := untar(in.Archive, dir); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(dir, "debian")); err == nil {
		return "", fmt.Errorf("%s: the source of the release has a folder debian/", in.Archive)
	}
	values, err := in.values("deb")
	if err != nil {
		return "", err
	}
	tmpl := filepath.Join(in.Dir, name, "debian")
	err = filepath.WalkDir(tmpl, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(tmpl, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dir, "debian", rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text, err := fill(string(data), values, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, []byte(text), info.Mode().Perm())
	})
	if err != nil {
		return "", err
	}
	changelog, err := in.DebChangelog()
	if err != nil {
		return "", err
	}
	relations, err := in.DebRelations()
	if err != nil {
		return "", err
	}
	for file, text := range map[string]string{
		"changelog":    changelog,
		"copyright":    in.DebCopyright(),
		"relations.mk": relations,
	} {
		if err := os.WriteFile(filepath.Join(dir, "debian", file), []byte(text), 0o644); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// PrepareRPM writes the RPM source into out: SOURCES/<source archive> and
// SPECS/<name>.spec. It returns the spec file.
func PrepareRPM(in Input, out string) (string, error) {
	name := in.name()
	if err := copyFile(in.Archive, filepath.Join(out, "SOURCES", path.Base(in.Archive))); err != nil {
		return "", err
	}
	tmpl := filepath.Join(in.Dir, name, name+".spec")
	data, err := os.ReadFile(tmpl)
	if err != nil {
		return "", err
	}
	values, err := in.values("rpm")
	if err != nil {
		return "", err
	}
	text, err := fill(string(data), values, tmpl)
	if err != nil {
		return "", err
	}
	spec := filepath.Join(out, "SPECS", name+".spec")
	if err := os.MkdirAll(filepath.Dir(spec), 0o755); err != nil {
		return "", err
	}
	return spec, os.WriteFile(spec, []byte(text), 0o644)
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// untar unpacks a tar.gz with one top folder into dir, without the top
// folder. Only regular files, folders and symbolic links inside dir are
// written.
func untar(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := path.Clean(strings.TrimPrefix(h.Name, "./"))
		if !filepath.IsLocal(name) {
			return fmt.Errorf("%s: the path %s leaves the folder", archive, h.Name)
		}
		_, rest, ok := strings.Cut(name, "/")
		if !ok || rest == "" {
			continue
		}
		if !filepath.IsLocal(rest) {
			return fmt.Errorf("%s: the path %s leaves the folder", archive, h.Name)
		}
		target := filepath.Join(dir, filepath.FromSlash(rest))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
			if err := os.Chtimes(target, h.ModTime, h.ModTime); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if !filepath.IsLocal(filepath.Join(filepath.Dir(rest), h.Linkname)) {
				return fmt.Errorf("%s: the link %s leaves the folder", archive, h.Name)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: %s has the type %c", archive, h.Name, h.Typeflag)
		}
	}
}
