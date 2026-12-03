package workflows

import (
	"fmt"
	"strings"
)

// JobsHeading is the heading of the section of a page that describes the
// jobs. Below it, each job has a heading of level 3 with its id in code
// marks, in the order of the workflow file.
const JobsHeading = "## What each job does"

// PageJobs returns the ids that the page names in the section JobsHeading, in
// page order. A heading of level 3 in that section has the form ### `id`.
func PageJobs(page string) ([]string, error) {
	var ids []string
	in, found := false, false
	for _, line := range strings.Split(page, "\n") {
		switch {
		case strings.TrimRight(line, " \t") == JobsHeading:
			in, found = true, true
		case strings.HasPrefix(line, "## "):
			in = false
		case in && strings.HasPrefix(line, "### "):
			text := strings.TrimSpace(strings.TrimPrefix(line, "### "))
			id := strings.Trim(text, "`")
			if id == text || id == "" {
				return nil, fmt.Errorf("the heading %q does not name a job: write the id of the job in code marks", line)
			}
			ids = append(ids, id)
		}
	}
	if !found {
		return nil, fmt.Errorf("the page has no section %q", JobsHeading)
	}
	return ids, nil
}

// CheckPage compares the jobs that the page describes with the jobs of the
// workflow. It names each job that the page does not describe, each heading
// that names no job, and an order that differs.
func CheckPage(page string, w *Workflow) error {
	got, err := PageJobs(page)
	if err != nil {
		return err
	}
	want := w.JobIDs()
	var problems []string
	for _, id := range want {
		if !contains(got, id) {
			problems = append(problems, fmt.Sprintf("the workflow has the job %q: describe it in a heading ### `%s`", id, id))
		}
	}
	for _, id := range got {
		if !contains(want, id) {
			problems = append(problems, fmt.Sprintf("the page describes the job %q, but the workflow has no such job: remove or rename the heading", id))
		}
	}
	if len(problems) == 0 && strings.Join(got, ",") != strings.Join(want, ",") {
		problems = append(problems, fmt.Sprintf("the page lists the jobs in the order %s; the workflow has %s", strings.Join(got, ", "), strings.Join(want, ", ")))
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "\n"))
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
