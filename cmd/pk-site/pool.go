package main

import (
	"fmt"
	"io"

	"github.com/platform-kit-org/site/internal/record"
	"github.com/platform-kit-org/site/internal/releases"
	"github.com/platform-kit-org/site/internal/site"
)

// runPool lists the packages of the repositories: the .deb and the .rpm
// files of the newest releases of each component with packages, one line
// "<tag> <file>" each. packaging/collect.sh downloads them from the
// releases of the site.
func runPool(args []string, stdout io.Writer) error {
	fs := flags("pool")
	data := fs.String("data", "data", "the data folder (pk-site fetch)")
	newest := fs.Int("newest", site.Published, "the number of newest releases of each component in the repositories")
	if err := fs.Parse(args); err != nil {
		return err
	}
	catalog, err := site.Components()
	if err != nil {
		return err
	}
	set, err := releases.Load(*data, names(catalog))
	if err != nil {
		return err
	}
	for _, c := range catalog.Components {
		if !c.Packages {
			continue
		}
		for _, r := range set.Published(c.Name, *newest) {
			for _, f := range r.Packages.Packages() {
				if _, err := fmt.Fprintf(stdout, "%s %s\n", record.TagOf(c.Name, r.Index.Version), f.Name); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
