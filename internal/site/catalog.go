// Package site writes the pages of platform-kit.org: the start page, the
// legal pages and the release pages. The templates and the list of the
// components are part of the package. The static files (the stylesheet, the
// fonts, the icon) are in public/ of the repository.
package site

import (
	"bytes"
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Component is one component of platform-kit.
type Component struct {
	// Name is the name of the component and of its program, for example
	// pk-metal.
	Name string `yaml:"name"`
	// Repository is the GitHub repository, owner/name.
	Repository string `yaml:"repository"`
	// Site is the address of the documentation site, or of the repository
	// when the component has no site.
	Site string `yaml:"site"`
	// Text tells what the component is.
	Text string `yaml:"text"`
	// Planned is true while the component has no code.
	Planned bool `yaml:"planned"`
	// Packages is true when the site builds packages of each release.
	Packages bool `yaml:"packages"`
}

// Host is the address of the site without the scheme and the last slash,
// for example metal.platform-kit.org.
func (c Component) Host() string {
	h := strings.TrimPrefix(strings.TrimPrefix(c.Site, "https://"), "http://")
	return strings.TrimSuffix(h, "/")
}

// GitHub is the address of the repository on GitHub.
func (c Component) GitHub() string { return "https://github.com/" + c.Repository }

// Catalog is the list of the components, in the order of the pages.
type Catalog struct {
	Components []Component `yaml:"components"`
}

//go:embed components.yaml
var componentsYAML []byte

var (
	nameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	repoRE = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)
)

// Components reads the list of the components of this program.
func Components() (*Catalog, error) { return ParseCatalog(componentsYAML) }

// ParseCatalog reads a list of components and checks each entry.
func ParseCatalog(data []byte) (*Catalog, error) {
	var c Catalog
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("components: %w", err)
	}
	seen := map[string]bool{}
	for i, comp := range c.Components {
		switch {
		case !nameRE.MatchString(comp.Name):
			return nil, fmt.Errorf("components: entry %d: the name %q is not a name", i+1, comp.Name)
		case seen[comp.Name]:
			return nil, fmt.Errorf("components: the name %s is there two times", comp.Name)
		case !repoRE.MatchString(comp.Repository):
			return nil, fmt.Errorf("components: %s: the repository %q is not owner/name", comp.Name, comp.Repository)
		case !strings.HasPrefix(comp.Site, "https://"):
			return nil, fmt.Errorf("components: %s: the site %q is not an https address", comp.Name, comp.Site)
		case comp.Text == "":
			return nil, fmt.Errorf("components: %s: the text is empty", comp.Name)
		}
		seen[comp.Name] = true
	}
	if len(c.Components) == 0 {
		return nil, fmt.Errorf("components: the list is empty")
	}
	return &c, nil
}

// Get returns the component with the name, or false.
func (c *Catalog) Get(name string) (Component, bool) {
	for _, comp := range c.Components {
		if comp.Name == name {
			return comp, true
		}
	}
	return Component{}, false
}
