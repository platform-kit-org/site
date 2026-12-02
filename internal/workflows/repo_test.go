package workflows

import (
	"testing"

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
