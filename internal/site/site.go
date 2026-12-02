package site

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/platform-kit-org/site/internal/releases"
)

//go:embed templates/*.html
var templateFiles embed.FS

// Config says what Build writes.
type Config struct {
	// Out is the folder of the site. Build writes each page into it.
	Out string
	// Static is the folder of the static files (public/). Build copies
	// each file. Empty means no copy.
	Static string
	// Catalog is the list of the components.
	Catalog *Catalog
	// Releases is the set of the releases. Nil means no release.
	Releases *releases.Set
	// Fingerprint is the fingerprint of the project key, for the page
	// /packages/. Empty means that the key is not published yet.
	Fingerprint string
}

// Page is one page of the site, as the templates see it.
type Page struct {
	// Path is the file below the root of the site, for example
	// legal-notice/index.html.
	Path string
	// Root is the way from the page to the root of the site: "" for a page
	// at the root, "../" one folder down, "/" for a page that the server
	// shows at any address (404.html).
	Root        string
	Title       string
	Description string
	// Current is the path of the page in the footer that is this page.
	Current string
	Catalog *Catalog
	// Data is the data of the template of the page.
	Data any
	// Script is true when the page loads releases.js: the tabs and the
	// choice of a version.
	Script bool
	// Redirect is the address of another page of this host, below the
	// root of the site. A browser goes there at once. The page is also a
	// link for a client that does not.
	Redirect string
	tmpl     string
}

// Home is the address of the start page from this page.
func (p Page) Home() string {
	if p.Root == "" {
		return "./"
	}
	return p.Root
}

func templates() (*template.Template, error) {
	return template.New("").Funcs(template.FuncMap{
		"longDate":        longDate,
		"shortDate":       shortDate,
		"dayMonth":        dayMonth,
		"size":            size,
		"siteReleasePage": siteReleasePage,
	}).ParseFS(templateFiles, "templates/*.html")
}

// Build writes the site into cfg.Out.
func Build(cfg Config) error {
	if cfg.Catalog == nil {
		return fmt.Errorf("site: no catalog")
	}
	if cfg.Static != "" {
		if err := copyTree(cfg.Static, cfg.Out); err != nil {
			return err
		}
	}
	t, err := templates()
	if err != nil {
		return err
	}
	set := cfg.Releases
	if set == nil {
		set = releases.Empty()
	}
	b := &builder{catalog: cfg.Catalog, set: set}
	all := append(pages(b), b.packagesPage(cfg.Fingerprint), b.vexPage())
	more, err := b.releasePages()
	if err != nil {
		return err
	}
	for _, p := range append(all, more...) {
		p.Catalog = cfg.Catalog
		if err := write(t, cfg.Out, p); err != nil {
			return err
		}
	}
	return b.feeds(cfg.Out)
}

func pages(b *builder) []Page {
	return []Page{
		{Path: "index.html", Root: "", Title: "platform-kit", Description: "Open-source building blocks for bare-metal Kubernetes platforms.", Data: b.newestVersions(), tmpl: "index"},
		{Path: "legal-notice/index.html", Root: "../", Title: "Legal notice · platform-kit", Description: "Legal notice (Impressum) for platform-kit.org and metal.platform-kit.org.", Current: "legal-notice/", tmpl: "legal-notice"},
		{Path: "privacy/index.html", Root: "../", Title: "Privacy policy · platform-kit", Description: "Privacy policy for platform-kit.org and metal.platform-kit.org.", Current: "privacy/", tmpl: "privacy"},
		{Path: "install/index.html", Root: "../", Title: "Install · platform-kit", Description: "The short address of the install steps of platform-kit.", Redirect: "docs/use/install-packages/", tmpl: "install"},
		{Path: "404.html", Root: "/", Title: "Page not found · platform-kit", Description: "This page does not exist.", tmpl: "404"},
	}
}

func write(t *template.Template, out string, p Page) error {
	if p.Catalog == nil {
		return fmt.Errorf("site: %s: no catalog", p.Path)
	}
	var buf bytes.Buffer
	main, err := t.Clone()
	if err != nil {
		return err
	}
	// The layout calls the template "main". Each page names its own.
	if _, err := main.New("main").Parse(fmt.Sprintf(`{{template %q .}}`, p.tmpl)); err != nil {
		return err
	}
	if err := main.ExecuteTemplate(&buf, "layout", p); err != nil {
		return fmt.Errorf("site: %s: %w", p.Path, err)
	}
	file := filepath.Join(out, filepath.FromSlash(p.Path))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, buf.Bytes(), 0o644)
}

// copyTree copies each regular file below src into dst.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("site: %s is not a regular file", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
