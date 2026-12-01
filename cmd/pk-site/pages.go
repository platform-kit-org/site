package main

import (
	"fmt"
	"io"
	"os"

	"github.com/platform-kit-org/site/internal/site"
)

func runPages(args []string, stdout io.Writer) error {
	fs := flags("pages")
	out := fs.String("out", "_site", "the folder of the site; pk-site removes it first")
	static := fs.String("static", "public", "the folder of the static files")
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
	if err := os.RemoveAll(*out); err != nil {
		return err
	}
	if err := site.Build(site.Config{Out: *out, Static: *static, Catalog: catalog}); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "pk-site: the site is in %s\n", *out)
	return nil
}
