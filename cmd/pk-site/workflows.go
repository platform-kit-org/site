package main

import (
	"fmt"
	"io"

	"github.com/platform-kit-org/site/internal/workflows"
)

// runWorkflows writes the data files of the docs from the workflow files, or
// with --check fails when a file is old or a page does not describe each job.
func runWorkflows(args []string, stdout io.Writer) error {
	fs := flags("workflows")
	check := fs.Bool("check", false, "write nothing: fail when a data file is old, or a page does not describe each job")
	dir := fs.String("dir", ".", "a folder in the repository")
	if err := fs.Parse(args); err != nil {
		return err
	}
	src, err := workflows.Locate(*dir)
	if err != nil {
		return err
	}
	if *check {
		if err := workflows.Check(src); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "pk-site: the job lists of the docs are the jobs of the workflows")
		return nil
	}
	if err := workflows.Write(src); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "pk-site: the job lists are in %s\n", workflows.DataDir)
	return nil
}
