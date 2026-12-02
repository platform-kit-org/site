package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/platform-kit-org/kit/release"

	"github.com/platform-kit-org/site/internal/openvex"
	"github.com/platform-kit-org/site/internal/releases"
	"github.com/platform-kit-org/site/internal/site"
)

// The daily check of the VEX files: pk-site vex targets lists the programs
// to check, govulncheck checks each one, and pk-site vex merge adds the
// changes to the file of the component on the branch vex.
func runVEX(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage("usage: pk-site vex targets|merge [flags]")
	}
	switch args[0] {
	case "targets":
		return runVEXTargets(args[1:], stdout)
	case "merge":
		return runVEXMerge(args[1:], stdout)
	}
	return errUsage(fmt.Sprintf("no command vex %q; usage: pk-site vex targets|merge [flags]", args[0]))
}

// runVEXTargets prints one line for each program to check: the newest
// releases of each component that has a program, with the names of the
// amd64 archive, checksums.txt and its signature.
func runVEXTargets(args []string, stdout io.Writer) error {
	fs := flags("vex targets")
	data := fs.String("data", "data", "the data folder (pk-site fetch)")
	newest := fs.Int("newest", site.Published, "the number of newest releases of each component to check")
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
		n := 0
		for _, r := range set.Of(c.Name) {
			a, ok := r.Asset("archive", "amd64")
			if !ok || n == *newest {
				continue
			}
			n++
			names := release.Names{Component: c.Name, Version: r.Version}
			if _, err := fmt.Fprintf(stdout, "%s %s %s %s %s %s\n", c.Name, r.Index.Version, r.Index.Repository, a.Name, names.Checksums(), names.Signature()); err != nil {
				return err
			}
		}
	}
	return nil
}

// runVEXMerge adds the results of govulncheck of today and the statements by
// a person to the VEX file of a component. It prints changed=true|false and
// version=<n>, and writes the new statements to --changes as JSON.
func runVEXMerge(args []string, stdout io.Writer) error {
	fs := flags("vex merge")
	component := fs.String("component", "", "the component")
	scans := fs.String("scans", "", "the folder with <version>.openvex.json of govulncheck for each release")
	file := fs.String("file", "", "the VEX file of the component; a missing file starts a new one")
	person := fs.String("statements", "", "vex/statements.openvex.json of the component, or empty")
	changesFile := fs.String("changes", "", "the file for the new statements, as JSON")
	now := fs.String("now", "", "the time of the check, RFC 3339 (default: now)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := need(map[string]string{"component": *component, "scans": *scans, "file": *file, "changes": *changesFile}); err != nil {
		return err
	}
	catalog, err := site.Components()
	if err != nil {
		return err
	}
	c, ok := catalog.Get(*component)
	if !ok {
		return fmt.Errorf("%s is not a component of the site", *component)
	}
	at := time.Now()
	if *now != "" {
		if at, err = time.Parse(time.RFC3339, *now); err != nil {
			return err
		}
	}
	doc, err := openvex.Read(*file)
	if errors.Is(err, os.ErrNotExist) {
		doc = openvex.New(site.Origin+"/vex/"+c.Name+".openvex.json", site.Origin, "https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck -mode binary")
	} else if err != nil {
		return err
	}
	var list []openvex.Scan
	files, err := filepath.Glob(filepath.Join(*scans, "*.openvex.json"))
	if err != nil {
		return err
	}
	for _, f := range files {
		version := strings.TrimSuffix(filepath.Base(f), ".openvex.json")
		if _, err := release.ParseVersion(version); err != nil {
			return fmt.Errorf("%s: the name is not <version>.openvex.json", f)
		}
		d, err := openvex.Read(f)
		if err != nil {
			return err
		}
		list = append(list, openvex.Scan{Product: openvex.ProductID(c.Repository, version), Doc: d})
	}
	var p *openvex.Doc
	if *person != "" {
		if p, err = openvex.Read(*person); err != nil {
			return err
		}
	}
	changes, err := openvex.Merge(doc, list, p, at)
	if err != nil {
		return err
	}
	if len(changes) > 0 {
		data, err := openvex.Marshal(doc)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(*file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*file, data, 0o644); err != nil {
			return err
		}
	}
	if changes == nil {
		changes = []openvex.Change{}
	}
	data, err := json.MarshalIndent(changes, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*changesFile, append(data, '\n'), 0o644); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "changed=%t\nversion=%d\n", len(changes) > 0, doc.Version)
	return err
}
