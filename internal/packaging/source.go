// Package packaging makes the Debian and the Fedora source of the package of
// one release: the folder debian/ and the spec file, from the files of
// packaging/<name>/ in this repository, the release.json of the release and
// its source archive. The tools of each distribution build the packages from
// them (packaging/deb.sh and packaging/rpm.sh).
package packaging

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/google/licensecheck"
)

// Module is a Go module in vendor/ of the source archive.
type Module struct {
	Path    string
	Version string
}

// LicenseFile is a license file of the source and the licenses in it.
type LicenseFile struct {
	// Path is the file below the top folder, for example
	// vendor/github.com/spf13/cobra/LICENSE.txt.
	Path string
	// IDs are the SPDX identifiers of the licenses in the file.
	IDs []string
	// Copyright are the lines of the copyright holders in the file.
	Copyright []string
	Text      string
}

// Dir is the folder of the license file.
func (l LicenseFile) Dir() string { return path.Dir(l.Path) }

// Expression is the SPDX expression of the licenses of the file.
func (l LicenseFile) Expression() string { return strings.Join(l.IDs, " AND ") }

// Source is what the packages need to know of a source archive.
type Source struct {
	// Top is the top folder of the archive.
	Top string
	// Go is the go line of go.mod, for example 1.26.5.
	Go      string
	Modules []Module
	// Licenses are the license files: the one of the component first, then
	// the files of vendor/, sorted by path.
	Licenses []LicenseFile
	// Notices are the NOTICE files of the Apache License 2.0, sorted. The
	// license requires that a package ships them.
	Notices []LicenseFile
}

var (
	licenseName = regexp.MustCompile(`(?i)^(licen[cs]e|copying)([.-].*)?$`)
	noticeName  = regexp.MustCompile(`^NOTICE(\.txt)?$`)
	copyrightRE = regexp.MustCompile(`(?im)^[ \t]*copyright[ \t]+(?:\(c\)[ \t]*|©[ \t]*)?(.*\d.*)$`)
	goLineRE    = regexp.MustCompile(`(?m)^go[ \t]+([0-9]+\.[0-9]+(?:\.[0-9]+)?)[ \t]*$`)
)

// codeExt are the extensions of source files: license.go is code, not a
// license text.
var codeExt = map[string]bool{
	".go": true, ".s": true, ".c": true, ".h": true, ".py": true, ".sh": true,
	".json": true, ".yaml": true, ".yml": true, ".html": true, ".tmpl": true, ".proto": true,
}

// ReadSource reads a source archive of a release: a tar.gz file with one top
// folder, go.mod, and the Go modules in vendor/.
func ReadSource(archive string) (*Source, error) {
	f, err := os.Open(archive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", archive, err)
	}
	tr := tar.NewReader(gz)
	s := &Source{}
	var modulesTxt, goMod []byte
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", archive, err)
		}
		name := strings.TrimPrefix(path.Clean(h.Name), "./")
		top, rest, _ := strings.Cut(name, "/")
		if s.Top == "" {
			s.Top = top
		} else if top != s.Top {
			return nil, fmt.Errorf("%s: the archive has two top folders, %s and %s", archive, s.Top, top)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		inScope := path.Dir(rest) == "." || strings.HasPrefix(rest, "vendor/")
		switch {
		case rest == "go.mod":
			goMod, err = io.ReadAll(tr)
		case rest == "vendor/modules.txt":
			modulesTxt, err = io.ReadAll(tr)
		case noticeName.MatchString(path.Base(rest)) && inScope:
			var text []byte
			text, err = io.ReadAll(io.LimitReader(tr, 1<<20))
			if err == nil {
				s.Notices = append(s.Notices, LicenseFile{Path: rest, Text: string(text)})
			}
		case licenseName.MatchString(path.Base(rest)) && !codeExt[strings.ToLower(path.Ext(rest))] && inScope:
			var text []byte
			text, err = io.ReadAll(io.LimitReader(tr, 1<<20))
			if err == nil {
				s.Licenses = append(s.Licenses, LicenseFile{Path: rest, Text: string(text)})
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", archive, name, err)
		}
	}
	if goMod == nil {
		return nil, fmt.Errorf("%s: the archive has no go.mod", archive)
	}
	m := goLineRE.FindSubmatch(goMod)
	if m == nil {
		return nil, fmt.Errorf("%s: go.mod has no go line", archive)
	}
	s.Go = string(m[1])
	if modulesTxt == nil {
		return nil, fmt.Errorf("%s: the archive has no vendor/modules.txt; the source archive of a release has all Go modules", archive)
	}
	s.Modules = parseModules(modulesTxt)
	sort.Slice(s.Notices, func(i, j int) bool { return s.Notices[i].Path < s.Notices[j].Path })
	sort.Slice(s.Licenses, func(i, j int) bool {
		a, b := s.Licenses[i].Path, s.Licenses[j].Path
		if (path.Dir(a) == ".") != (path.Dir(b) == ".") {
			return path.Dir(a) == "."
		}
		return a < b
	})
	for i := range s.Licenses {
		l := &s.Licenses[i]
		l.IDs = licenseIDs(l.Text)
		if len(l.IDs) == 0 {
			return nil, fmt.Errorf("%s: %s: no known license; add the license to the packages by hand", archive, l.Path)
		}
		for _, m := range copyrightRE.FindAllStringSubmatch(l.Text, -1) {
			line := strings.TrimSpace(m[1])
			if strings.Contains(line, "yyyy") || strings.Contains(line, "{year}") {
				continue
			}
			l.Copyright = appendNew(l.Copyright, line)
		}
	}
	if len(s.Licenses) == 0 || path.Dir(s.Licenses[0].Path) != "." {
		return nil, fmt.Errorf("%s: the archive has no license file at the top", archive)
	}
	return s, nil
}

func appendNew(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// parseModules reads vendor/modules.txt: a line "# <module> <version>" for
// each module, and "# <module> <version> => <replacement>" for a
// replacement.
func parseModules(data []byte) []Module {
	var out []Module
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "# "))
		if len(fields) < 2 {
			continue
		}
		m := Module{Path: fields[0], Version: fields[1]}
		if i := indexOf(fields, "=>"); i >= 0 && len(fields) > i+2 {
			m.Version = fields[i+2]
		}
		out = append(out, m)
	}
	return out
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// licenseIDs are the licenses in a text, in the order of the text, each one
// once. A match of a URL only is not a license text.
func licenseIDs(text string) []string {
	cov := licensecheck.Scan([]byte(text))
	var ids []string
	for _, m := range cov.Match {
		if m.IsURL {
			continue
		}
		ids = appendNew(ids, m.ID)
	}
	return ids
}

// Licenses are all licenses of the source, sorted, each one once.
func (s *Source) LicenseIDs() []string {
	var ids []string
	for _, l := range s.Licenses {
		for _, id := range l.IDs {
			ids = appendNew(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// ModuleOf returns the module of vendor/ that holds a file, or false.
func (s *Source) ModuleOf(file string) (Module, bool) {
	best := Module{}
	for _, m := range s.Modules {
		dir := "vendor/" + m.Path
		if (file == dir || strings.HasPrefix(file, dir+"/")) && len(m.Path) > len(best.Path) {
			best = m
		}
	}
	return best, best.Path != ""
}
