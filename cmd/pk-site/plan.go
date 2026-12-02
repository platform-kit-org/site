package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/platform-kit-org/site/internal/releases"
	"github.com/platform-kit-org/site/internal/site"
)

// runPlan lists the releases that need packages, for a matrix of GitHub
// Actions: the line releases=<json list> and the line count=<n>, for
// $GITHUB_OUTPUT. The release of the hint comes first.
func runPlan(args []string, stdout io.Writer) error {
	fs := flags("plan")
	component := fs.String("component", "", "the component of the hint, or empty")
	version := fs.String("version", "", "the version of the hint, or empty")
	newest := fs.Int("newest", site.Published, "the number of newest releases of each component that need packages")
	limit := fs.Int("max", 4, "the most releases in one run")
	siteRepo := fs.String("site", site.SiteRepository, "the repository with the releases pkg/<component>/<version>")
	if err := fs.Parse(args); err != nil {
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
	missing, err := client.Plan(context.Background(), sources, *siteRepo, *newest, len(sources)*(*newest))
	if err != nil {
		return err
	}
	for i, m := range missing {
		if m.Component == *component && m.Version == *version {
			missing = append([]releases.Missing{m}, append(missing[:i:i], missing[i+1:]...)...)
			break
		}
	}
	if len(missing) > *limit {
		missing = missing[:*limit]
	}
	if missing == nil {
		missing = []releases.Missing{}
	}
	data, err := json.Marshal(missing)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "releases=%s\ncount=%d\n", data, len(missing))
	return err
}

// runHistory downloads the release.json of each older release of a
// component, for the changelogs of the packages.
func runHistory(args []string, stdout io.Writer) error {
	fs := flags("history")
	component := fs.String("component", "", "the component")
	version := fs.String("version", "", "the version of the new release")
	out := fs.String("out", "", "the folder for <version>/release.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := need(map[string]string{"component": *component, "version": *version, "out": *out}); err != nil {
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
	client := releases.NewClient(token())
	client.API = apiURL
	client.Warn = func(format string, args ...any) { fmt.Fprintf(stdout, "::warning::"+format+"\n", args...) }
	return client.History(context.Background(), releases.Source{Name: c.Name, Repository: c.Repository}, *version, *out)
}
