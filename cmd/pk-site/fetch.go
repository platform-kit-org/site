package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/platform-kit-org/kit/release"

	"github.com/platform-kit-org/site/internal/releases"
	"github.com/platform-kit-org/site/internal/site"
)

// apiURL is the address of the API of GitHub. A test sets another one.
var apiURL = "https://api.github.com"

func token() string {
	if t := os.Getenv("GH_TOKEN"); t != "" {
		return t
	}
	return os.Getenv("GITHUB_TOKEN")
}

func runFetch(args []string, stdout io.Writer) error {
	fs := flags("fetch")
	out := fs.String("out", "data", "the data folder; pk-site removes it first")
	siteRepo := fs.String("site", site.SiteRepository, "the repository whose releases pkg/<component>/<version> hold the records of the packages; empty means none")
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
	var sources []releases.Source
	for _, c := range catalog.Components {
		if !c.Planned {
			sources = append(sources, releases.Source{Name: c.Name, Repository: c.Repository, Packages: c.Packages})
		}
	}
	client := releases.NewClient(token())
	client.API = apiURL
	client.Warn = func(format string, args ...any) {
		// A warning of GitHub Actions, and a line for a person.
		fmt.Fprintf(stdout, "::warning::"+format+"\n", args...)
	}
	if err := os.RemoveAll(*out); err != nil {
		return err
	}
	if err := client.Fetch(context.Background(), sources, *siteRepo, *out); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "pk-site: the releases are in %s\n", *out)
	return nil
}

// runHint checks the hint of the release workflow of kit: a component of
// the catalog, its repository, and a version. The site trusts nothing else
// in the hint: the jobs after it read the release from GitHub.
func runHint(args []string, stdout io.Writer) error {
	fs := flags("hint")
	component := fs.String("component", "", "the name of the component, for example pk-lab")
	version := fs.String("version", "", "the tag of the release, for example v0.1.0")
	repository := fs.String("repository", "", "the repository of the release, owner/name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *component == "" && *version == "" && *repository == "" {
		fmt.Fprintln(stdout, "pk-site: no hint; the run reads all releases")
		return nil
	}
	if err := need(map[string]string{"component": *component, "version": *version, "repository": *repository}); err != nil {
		return err
	}
	catalog, err := site.Components()
	if err != nil {
		return err
	}
	c, ok := catalog.Get(*component)
	if !ok || c.Planned {
		return fmt.Errorf("the hint names %q, which is not a component of the site", *component)
	}
	if !strings.EqualFold(c.Repository, *repository) {
		return fmt.Errorf("the hint names the repository %q, but %s is in %s", *repository, c.Name, c.Repository)
	}
	if _, err := release.ParseVersion(*version); err != nil {
		return fmt.Errorf("the hint: %w", err)
	}
	fmt.Fprintf(stdout, "pk-site: the hint names %s %s of %s\n", c.Name, *version, c.Repository)
	return nil
}
