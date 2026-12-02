package main

import (
	"fmt"
	"io"
	"os"

	"github.com/platform-kit-org/site/internal/releases"
	"github.com/platform-kit-org/site/internal/site"
)

func runPages(args []string, stdout io.Writer) error {
	fs := flags("pages")
	out := fs.String("out", "_site", "the folder of the site; pk-site removes it first")
	static := fs.String("static", "public", "the folder of the static files")
	data := fs.String("data", "", "the data folder of the releases (pk-site fetch); empty means no release")
	fpr := fs.String("fingerprint", "", "the fingerprint of the project key, for the page /packages/")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := need(map[string]string{"out": *out}); err != nil {
		return err
	}
	catalog, err := site.Components()
	if err != nil {
		return err
	}
	set := releases.Empty()
	if *data != "" {
		if set, err = releases.Load(*data, names(catalog)); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(*out); err != nil {
		return err
	}
	if err := site.Build(site.Config{Out: *out, Static: *static, Catalog: catalog, Releases: set, Fingerprint: *fpr}); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "pk-site: the site is in %s\n", *out)
	return nil
}

func names(c *site.Catalog) []string {
	var out []string
	for _, comp := range c.Components {
		out = append(out, comp.Name)
	}
	return out
}
