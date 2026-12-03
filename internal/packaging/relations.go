package packaging

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/platform-kit-org/kit/release"
)

// Upstream is the upstream version of the packages for the number of a
// release: a pre-release 0.2.0-rc.1 is 0.2.0~rc.1, which apt and dnf sort
// before 0.2.0.
func Upstream(number string) string { return strings.Replace(number, "-", "~", 1) }

// DebVersion is the version of the Debian package, for example 0.2.0-1.
func DebVersion(number string) string { return Upstream(number) + "-1" }

// Arches are the architectures of the packages, with the names of Debian
// and of Fedora.
var Arches = []struct{ Deb, RPM string }{{"amd64", "x86_64"}, {"arm64", "aarch64"}}

// Names are the names of one package of a distribution for each
// architecture.
type Names struct {
	// Name is the name on each architecture, or empty.
	Name  string `yaml:"name"`
	AMD64 string `yaml:"amd64"`
	ARM64 string `yaml:"arm64"`
	// Epoch is the epoch of the versions of the package in the
	// distribution, or 0.
	Epoch int `yaml:"epoch"`
}

// For returns the name for an architecture (amd64 or arm64).
func (n Names) For(arch string) string {
	switch {
	case n.Name != "":
		return n.Name
	case arch == "amd64":
		return n.AMD64
	case arch == "arm64":
		return n.ARM64
	}
	return ""
}

// Mapping holds the names of a relation of packaging.yaml in each
// distribution.
type Mapping struct {
	Deb Names `yaml:"deb"`
	RPM Names `yaml:"rpm"`
}

// Map is packaging/relations.yaml.
type Map map[string]Mapping

// ReadMap reads packaging/relations.yaml and checks each entry.
func ReadMap(file string) (Map, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var m Map
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	for name, mp := range m {
		for _, a := range Arches {
			if mp.Deb.For(a.Deb) == "" || mp.RPM.For(a.Deb) == "" {
				return nil, fmt.Errorf("%s: %s has no name for %s", file, name, a.Deb)
			}
		}
	}
	return m, nil
}

// Relations are the relations of a package for one distribution and one
// architecture, as the fields of the package say them.
type Relations struct {
	Requires   []string
	Recommends []string
}

// operators of packaging.yaml, and their form in Debian and in RPM.
var operators = map[string][2]string{
	">=": {">=", ">="},
	"<=": {"<=", "<="},
	"=":  {"=", "="},
	">":  {">>", ">"},
	"<":  {"<<", "<"},
}

// Resolve maps the relations of packaging.yaml to the names of a
// distribution (deb or rpm) on an architecture. A name of a component of
// platform-kit (components) is the name of its package.
func (m Map) Resolve(p *release.Packaging, dist, arch string, components []string) (Relations, error) {
	var out Relations
	if p == nil {
		return out, nil
	}
	one := func(r release.Relation) (string, error) {
		name, epoch := "", 0
		if mp, ok := m[r.Name]; ok {
			names := mp.Deb
			if dist == "rpm" {
				names = mp.RPM
			}
			name, epoch = names.For(arch), names.Epoch
		} else {
			for _, c := range components {
				if c == r.Name {
					name = c
				}
			}
		}
		if name == "" {
			return "", fmt.Errorf("packaging/relations.yaml has no package for %q", r.Name)
		}
		if r.Version == "" {
			return name, nil
		}
		op, version, ok := strings.Cut(strings.TrimSpace(r.Version), " ")
		ops, known := operators[op]
		if !ok || !known {
			return "", fmt.Errorf("%s: the version %q is not '<operator> <version>'", r.Name, r.Version)
		}
		version = Upstream(strings.TrimSpace(version))
		if epoch > 0 {
			version = fmt.Sprintf("%d:%s", epoch, version)
		}
		if dist == "deb" {
			return fmt.Sprintf("%s (%s %s)", name, ops[0], version), nil
		}
		return fmt.Sprintf("%s %s %s", name, ops[1], version), nil
	}
	for _, r := range p.Requires {
		s, err := one(r)
		if err != nil {
			return out, err
		}
		out.Requires = append(out.Requires, s)
	}
	for _, r := range p.Recommends {
		s, err := one(r)
		if err != nil {
			return out, err
		}
		out.Recommends = append(out.Recommends, s)
	}
	return out, nil
}
