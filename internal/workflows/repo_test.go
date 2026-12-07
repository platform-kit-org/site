package workflows

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests of this file read the real workflow files: packages.yml of this
// repository and release.yml of kit at the commit of kit.ref.

func sources(t *testing.T) Sources {
	t.Helper()
	src, err := Locate("../..")
	require.NoError(t, err)
	return src
}

func target(t *testing.T, name string) Target {
	t.Helper()
	for _, x := range Targets {
		if x.Name == name {
			return x
		}
	}
	require.FailNow(t, "no target "+name)
	return Target{}
}

// A change of a workflow, or of kit.ref, changes the job lists of the docs.
// The docs read the data files, and the pages describe each job.
func TestTheJobListsOfTheDocsAreTheJobsOfTheWorkflows(t *testing.T) {
	require.NoError(t, Check(sources(t)))
}

// jobsWith returns the ids of the jobs that read the secret.
func jobsWith(w *Workflow, secret string) []string {
	var ids []string
	for _, j := range w.Jobs {
		if contains(j.Secrets, secret) {
			ids = append(ids, j.ID)
		}
	}
	return ids
}

// The docs say that only the jobs sign, build and vex have the package
// subkey, and that they run in the environment github-pages, which takes
// only runs of main. The job docs runs npm packages, so it has neither.
func TestOnlySignBuildAndVexReadThePackageKey(t *testing.T) {
	w, err := Read(sources(t), target(t, "packages-workflow"))
	require.NoError(t, err)
	for _, secret := range []string{"PK_PACKAGES_SIGNING_KEY", "PK_PACKAGES_SIGNING_PASSPHRASE"} {
		ids := jobsWith(w, secret)
		require.ElementsMatch(t, []string{"sign", "vex", "build"}, ids, secret)
		for _, id := range ids {
			require.Equal(t, "github-pages", w.Job(id).Environment, "the job %s has %s", id, secret)
		}
	}
	docs := w.Job("docs")
	require.NotNil(t, docs)
	require.Empty(t, docs.Environment)
	require.Empty(t, docs.Secrets)
	require.Equal(t, []string{"contents: read"}, docs.Permissions)
}

// The docs say that only the job publish has the release subkey, after the
// approval of a person in the environment release, and that only the job hint
// has the secrets of the GitHub App.
func TestOnlyThePublishJobReadsTheReleaseKey(t *testing.T) {
	w, err := Read(sources(t), target(t, "release-workflow"))
	require.NoError(t, err)
	for _, secret := range []string{"PK_RELEASE_SIGNING_KEY", "PK_RELEASE_SIGNING_PASSPHRASE"} {
		require.Equal(t, []string{"publish"}, jobsWith(w, secret), secret)
	}
	// The secrets of the GitHub App are for the job hint only.
	for _, secret := range []string{"app-client-id", "app-private-key"} {
		require.Equal(t, []string{"hint"}, jobsWith(w, secret), secret)
	}
	require.Equal(t, "release", w.Job("publish").Environment)
	for _, j := range w.Jobs {
		if j.ID != "publish" {
			require.Empty(t, j.Environment, "the job %s", j.ID)
		}
	}
	require.Empty(t, w.Permissions, "the workflow sets permissions: {} at the top")
}

// runsAfterSkips reports whether the condition lets a job run after a job
// before it was skipped or failed.
func runsAfterSkips(condition string) bool {
	return strings.Contains(condition, "!cancelled()") || strings.Contains(condition, "always()")
}

// A job with no !cancelled() or always() in its if runs only when each job
// before it succeeded, also a job that it needs through other jobs. So when a
// job runs after skipped jobs on purpose, each job that needs it must say so
// too. Without it, deploy was skipped on each run: build ran, but jobs before
// build were skipped, because there was no release. In the release workflow,
// draft was skipped for each component with no image.
func TestAJobAfterAJobThatRunsAfterSkipsAlsoRunsAfterSkips(t *testing.T) {
	for _, name := range []string{"packages-workflow", "release-workflow"} {
		w, err := Read(sources(t), target(t, name))
		require.NoError(t, err)
		for _, j := range w.Jobs {
			for _, id := range j.Needs {
				need := w.Job(id)
				require.NotNil(t, need, id)
				if runsAfterSkips(need.Condition) {
					assert.True(t, runsAfterSkips(j.Condition),
						"%s: the job %s needs %s, which runs after skipped jobs. Add !cancelled() and needs.%s.result == 'success' to the if of %s.",
						name, j.ID, id, id, j.ID)
				}
			}
		}
	}
}

// repositoryVariables returns the variables that the table of the settings
// page lists as variables of the repository site.
func repositoryVariables(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("../../docs/src/content/docs/maintain/settings.mdx")
	require.NoError(t, err)
	var names []string
	for _, line := range strings.Split(string(b), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 5 {
			continue
		}
		name := strings.Trim(strings.TrimSpace(cells[1]), "`")
		kind, where := strings.TrimSpace(cells[2]), strings.ToLower(cells[3])
		if strings.HasPrefix(kind, "Variable") && strings.Contains(where, "repository `site`") {
			names = append(names, name)
		}
	}
	return names
}

// A job with no environment gets only the variables of the repository. A
// variable of an environment is empty there, and GitHub shows no error.
// Without this rule, the jobs test, store and retest read the fingerprint of
// the package subkey from the environment github-pages, and each test of a
// package failed.
func TestAJobWithNoEnvironmentReadsOnlyRepositoryVariables(t *testing.T) {
	repo := repositoryVariables(t)
	require.Contains(t, repo, "PK_RELEASE_SIGNING_FINGERPRINT", "the table of the settings page")
	w, err := Read(sources(t), target(t, "packages-workflow"))
	require.NoError(t, err)
	for _, j := range w.Jobs {
		if j.Environment != "" {
			continue
		}
		for _, v := range j.Variables {
			assert.Contains(t, repo, v,
				"the job %s has no environment and reads vars.%s. Make %s a variable of the repository site, on the settings page and in the settings of GitHub.",
				j.ID, v, v)
		}
	}
}
