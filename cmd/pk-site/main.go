// Command pk-site writes and checks platform-kit.org.
//
//	pk-site fetch --out data
//	pk-site pages --out _site [--static public] [--data data]
//	pk-site hint --component <name> --version <tag> --repository <owner/name>
//	pk-site package --format deb|rpm --release <release.json> --source <archive> --out <dir>
//	pk-site record --release <release.json> --files <dir> --builds <dir> --tests <dir> ...
//	pk-site workflows [--check]
//
// The workflow packages of this repository runs it, and so do the tasks of
// mise.toml.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
)

// command is one command of pk-site.
type command struct {
	summary string
	run     func(args []string, stdout io.Writer) error
}

var commands = map[string]command{
	"pages":     {"write the pages of the site", runPages},
	"fetch":     {"read the releases of the components from GitHub into a data folder", runFetch},
	"hint":      {"check the hint of the release workflow of kit", runHint},
	"package":   {"write the Debian or the RPM source of the package of a release", runPackage},
	"check":     {"check that release.json is of a component, a version and a repository", runCheck},
	"history":   {"download the release.json of the older releases of a component, for the changelogs", runHistory},
	"plan":      {"list the releases that need packages, as a matrix of GitHub Actions", runPlan},
	"pool":      {"list the packages of the APT and the DNF repository", runPool},
	"vex":       {"list the programs for the daily VEX check, or merge its results (targets, merge)", runVEX},
	"workflows": {"write the job lists of the docs from the workflow files, or check them (--check)", runWorkflows},
	"record":    {"write the record of the packages of a release and the text of its release of the site", runRecord},
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pk-site:", err)
		os.Exit(1)
	}
}

// errUsage is the error of a wrong command line. The text is the usage.
type errUsage string

func (e errUsage) Error() string { return string(e) }

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage(usage())
	}
	c, ok := commands[args[0]]
	if !ok {
		return errUsage(fmt.Sprintf("no command %q\n%s", args[0], usage()))
	}
	err := c.run(args[1:], stdout)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

func usage() string {
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	s := "usage: pk-site <command> [flags]\n\ncommands:\n"
	for _, name := range names {
		s += fmt.Sprintf("  %-10s %s\n", name, commands[name].summary)
	}
	return s
}

// flags makes the flag set of a command. Errors return; they do not exit.
func flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("pk-site "+name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

// need returns an error when a flag that a command needs is empty.
func need(values map[string]string) error {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if values[name] == "" {
			return fmt.Errorf("the flag --%s is necessary", name)
		}
	}
	return nil
}
