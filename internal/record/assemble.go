package record

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"time"
)

// ReadEnv reads a file of key=value lines, as packaging/build.sh and
// packaging/verify.sh write them.
func ReadEnv(file string) (map[string]string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s: %q is not key=value", file, line)
		}
		out[k] = v
	}
	return out, sc.Err()
}

// BuildOf makes the Build of a format from the result of packaging/build.sh
// (result.env).
func BuildOf(env map[string]string) Build {
	return Build{
		Version: env["package_version"],
		Image:   env["image"],
		System:  env["system"],
		Go:      env["go"],
		GoFrom:  env["go_from"],
		Lint:    env["lint"],
	}
}

// StorageName is the name of a file in the release of the site and in the
// repositories. GitHub changes the "~" of a pre-release (0.2.0~rc.1) in the
// name of a release file, so the site uses "." in its place. apt and dnf
// read the version from the package, not from the name.
func StorageName(name string) string { return strings.ReplaceAll(name, "~", ".") }

// Classify returns the kind and the architecture of a file of the release
// of the site, or false for a file that is not part of the record.
func Classify(name string) (kind, arch string, ok bool) {
	switch {
	case name == "SHA256SUMS":
		return "sums", "", true
	case name == "SHA256SUMS.asc":
		return "signature", "", true
	case strings.HasSuffix(name, ".sigstore.json"):
		return "provenance", "", true
	case strings.HasSuffix(name, "_amd64.deb"):
		return "deb", "amd64", true
	case strings.HasSuffix(name, "_arm64.deb"):
		return "deb", "arm64", true
	case strings.HasSuffix(name, ".src.rpm"):
		return "srpm", "", true
	case strings.HasSuffix(name, ".x86_64.rpm"):
		return "rpm", "amd64", true
	case strings.HasSuffix(name, ".aarch64.rpm"):
		return "rpm", "arm64", true
	case strings.HasSuffix(name, ".dsc"):
		return "dsc", "", true
	case strings.HasSuffix(name, ".orig.tar.gz"):
		return "orig", "", true
	case strings.HasSuffix(name, ".debian.tar.xz"):
		return "debian", "", true
	}
	return "", "", false
}

// ScanFiles lists the files of a folder for the record, sorted by name. A
// file of an unknown kind is an error: the release of the site holds only
// what the record names.
func ScanFiles(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []File
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		kind, arch, ok := Classify(e.Name())
		if !ok {
			return nil, fmt.Errorf("%s: the kind of the file is not known", e.Name())
		}
		f := File{Name: e.Name(), Kind: kind, Arch: arch}
		if f.Size, f.SHA256, err = digest(filepath.Join(dir, e.Name())); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func digest(file string) (int64, string, error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// ReadTests reads the results of packaging/test.sh: one JSON object on the
// last line of each file. The tests are sorted by system and architecture.
func ReadTests(files []string) ([]Test, error) {
	var out []Test
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		var t Test
		dec := json.NewDecoder(strings.NewReader(lines[len(lines)-1]))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&t); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].System != out[j].System {
			return out[i].System < out[j].System
		}
		return out[i].Arch < out[j].Arch
	})
	return out, nil
}

//go:embed notes.md.tmpl
var notesFS embed.FS

var notesTmpl = template.Must(template.New("notes.md.tmpl").Funcs(template.FuncMap{
	"date": func(t time.Time) string { return t.UTC().Format("2 January 2006, 15:04 UTC") },
	"short": func(s string) string {
		if len(s) > 12 {
			return s[:12]
		}
		return s
	},
}).ParseFS(notesFS, "notes.md.tmpl"))

// Notes is the text of the release of the site. Nobody writes it: the job
// store writes it from the record.
func Notes(r *Record, origin string) (string, error) {
	var b strings.Builder
	err := notesTmpl.Execute(&b, struct {
		*Record
		Page string
	}{r, origin + "/releases/" + r.Component + "/" + r.Version + "/"})
	return b.String(), err
}
