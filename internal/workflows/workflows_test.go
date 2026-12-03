package workflows

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "write the golden files again")

func parseSample(t *testing.T) *Workflow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "sample.yml"))
	require.NoError(t, err)
	w, err := Parse("example/repo/.github/workflows/sample.yml", data)
	require.NoError(t, err)
	return w
}

func TestParseWritesTheFactsOfTheWorkflow(t *testing.T) {
	got, err := parseSample(t).JSON()
	require.NoError(t, err)
	golden := filepath.Join("testdata", "sample.json")
	if *update {
		require.NoError(t, os.WriteFile(golden, got, 0o644))
		return
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	require.Equal(t, string(want), string(got), "run go test ./internal/workflows -update and read the diff")
}

func TestParseKeepsTheOrderOfTheJobs(t *testing.T) {
	require.Equal(t, []string{"plan", "build", "sign", "notify"}, parseSample(t).JobIDs())
}

func TestParseReadsEachShapeOfAKey(t *testing.T) {
	w := parseSample(t)
	// needs: a word, or a list.
	require.Equal(t, []string{"plan"}, w.Job("build").Needs)
	require.Equal(t, []string{"plan", "build"}, w.Job("sign").Needs)
	// environment: a word, or a mapping with a name.
	require.Equal(t, "release", w.Job("sign").Environment)
	require.Equal(t, "github-pages", w.Job("notify").Environment)
	// permissions: a mapping, a word, or none (the job takes the workflow's).
	require.Equal(t, []string{"contents: read", "actions: read"}, w.Job("plan").Permissions)
	require.Equal(t, []string{"write-all"}, w.Job("sign").Permissions)
	require.True(t, w.Job("build").Inherit)
	require.False(t, w.Job("plan").Inherit)
	require.Empty(t, w.Permissions)
	// A name with an expression is not a name.
	require.Equal(t, "", w.Job("build").Name)
	require.Equal(t, "sign and publish", w.Job("sign").Name)
	// The matrix has its keys, and not include.
	require.Equal(t, []string{"release", "format"}, w.Job("build").Matrix)
	require.Equal(t, "inputs.publish", w.Job("build").Condition)
}

// The diagram of the jobs has an edge only for a need that no other need
// implies, and a column for each level.
func TestParseFindsTheEdgesAndTheLevelsOfTheJobs(t *testing.T) {
	w := parseSample(t)
	require.Equal(t, []string{"plan"}, w.Job("build").After)
	// sign needs plan and build; build needs plan, so plan is implied.
	require.Equal(t, []string{"build"}, w.Job("sign").After)
	require.Equal(t, []string{"sign"}, w.Job("notify").After)
	require.Empty(t, w.Job("plan").After)
	for id, level := range map[string]int{"plan": 0, "build": 1, "sign": 2, "notify": 3} {
		require.Equal(t, level, w.Job(id).Level, id)
	}
}

func TestParseRefusesAnUnknownNeedAndACycle(t *testing.T) {
	_, err := Parse("x.yml", []byte("name: x\non: push\njobs:\n  a:\n    needs: b\n"))
	require.ErrorContains(t, err, "needs b, which is not a job")
	_, err = Parse("x.yml", []byte("name: x\non: push\njobs:\n  a:\n    needs: b\n  b:\n    needs: a\n"))
	require.ErrorContains(t, err, "cycle")
}

func TestParseFindsTheSecretsAndTheVariablesOfAJob(t *testing.T) {
	w := parseSample(t)
	require.Equal(t, []string{"SIGNING_KEY", "SIGNING_PASSPHRASE"}, w.Job("sign").Secrets)
	require.Equal(t, []string{"SIGNING_FINGERPRINT"}, w.Job("build").Variables)
	// github.token is not a secret of the repository.
	require.Empty(t, w.Job("plan").Secrets)
}

func TestParseReadsTheEvents(t *testing.T) {
	w := parseSample(t)
	var names []string
	for _, e := range w.Events {
		names = append(names, e.Name)
	}
	require.Equal(t, []string{"workflow_call", "workflow_dispatch", "schedule", "push", "pull_request"}, names)
	require.Equal(t, []string{"23 4 * * *", "41 5 * * 1"}, w.Events[2].Detail)
	require.Equal(t, []string{"main"}, w.Events[3].Detail)
	require.Len(t, w.Inputs, 2)
	require.Equal(t, Input{Name: "publish", Type: "boolean", Default: "false", Description: "Publish the release."}, w.Inputs[1])
}

func TestParseRefusesWhatIsNotAWorkflow(t *testing.T) {
	for name, text := range map[string]string{
		"no mapping": "- a\n- b\n",
		"no job":     "name: x\non: push\njobs: {}\n",
		"bad jobs":   "name: x\non: push\njobs: [a]\n",
		"bad job":    "name: x\non: push\njobs:\n  a: b\n",
	} {
		_, err := Parse("x.yml", []byte(text))
		require.Error(t, err, name)
	}
}

const page = `---
title: A page
---

## The jobs

### ` + "`not-this`" + `

## What each job does

### ` + "`plan`" + `

Text.

### ` + "`build`" + `

### ` + "`sign`" + `

### ` + "`notify`" + `

## Next section

### ` + "`not-this-either`" + `
`

func TestCheckPageAcceptsAPageWithEachJobInOrder(t *testing.T) {
	require.NoError(t, CheckPage(page, parseSample(t)))
}

func TestCheckPageNamesTheDifference(t *testing.T) {
	w := parseSample(t)
	missing := strings.Replace(page, "### `build`\n\n", "", 1)
	require.ErrorContains(t, CheckPage(missing, w), `the workflow has the job "build"`)
	extra := strings.Replace(page, "### `notify`", "### `notify`\n\n### `deploy`", 1)
	require.ErrorContains(t, CheckPage(extra, w), `the page describes the job "deploy"`)
	order := strings.Replace(strings.Replace(page, "### `build`", "### `TMP`", 1), "### `sign`", "### `build`", 1)
	order = strings.Replace(order, "### `TMP`", "### `sign`", 1)
	require.ErrorContains(t, CheckPage(order, w), "in the order plan, sign, build, notify")
	require.ErrorContains(t, CheckPage("## Other\n", w), "no section")
	require.ErrorContains(t, CheckPage("## What each job does\n\n### plan\n", w), "does not name a job")
}
