# Notes for coding agents

Read [CONTRIBUTING.md](CONTRIBUTING.md) first. This repository holds the
apex site, platform-kit.org. The program `pk-site` (`cmd/pk-site`) writes the
pages from the templates in `internal/site/templates` and copies the static
files of `public/`. GitHub Pages serves the result.

The release pages (`/releases/`) and the Atom feeds come from the releases
of the components. `pk-site fetch` reads `release.json` of each release (the
contract of kit, `github.com/platform-kit-org/kit/release`) into a data
folder. `internal/releases` has the layout of that folder. The workflow
`packages` runs both on each hint of the release workflow of kit, each day
and on each push to main.

The site builds the .deb and .rpm packages of each release of pk-lab and
pk-metal. `pk-site package` writes the source of a package from
`packaging/<name>/` (the folder `debian/` and the spec file), `release.json`
and the source archive of the release. `packaging/build.sh` builds it with
the tools of the distribution in `debian:latest` or `fedora:latest`.
`packaging/relations.yaml` maps the relations of `packaging.yaml` of a
component to the names of each distribution.

The jobs of `packages` check each release (`packaging/verify.sh`), build,
sign (`packaging/sign.sh`), test (`packaging/test-files.sh`) and store the
packages in an immutable release `pkg/<component>/<version>` of this
repository, with the record `<component>_<number>_packages.json`
(`internal/record`). The job `build` copies the packages of the 3 newest
releases of each component from there and writes the APT and DNF
repositories (`packaging/repo.sh`) below `/packages/`.

Each day, the job `vex` checks the program of the newest releases with
govulncheck (`packaging/vex.sh`). `pk-site vex merge` (`internal/openvex`)
adds a statement to `vex/<name>.openvex.json` on the branch `vex` only when a
state changes. The branch is append only: never rewrite it.

The docs of the release model are in `docs/`, a site of the docs system of
kit. The workflow `packages` builds them with `PK_DOCS_BASE=/docs` in the job
`docs` and copies them to `/docs/` of the site in the job `build`. The
workflow `docs` checks them on each pull request and deploys nothing.

## Commands

Run tasks from the repository root. `mise tasks` lists them.

| Task | When |
| --- | --- |
| `mise run test` | Each change to Go code or to a template. |
| `go test ./internal/site -update` | After a change to a template or to the components. It writes the golden files again. Read the diff. |
| `mise run fetch`, then `mise run pages` | To see the site with the releases of today: it writes `data/` and `_site/`. |
| `mise run package:dryrun -- <dist> <name> <out>` | After a change to `packaging/`. A dry run with a throwaway key: build, sign, install tests in three images, the repositories, and install tests from them. `<dist>` is the folder `dist/` of `mise run release:snapshot` of the component. |
| `mise run docs:check` | After a change to a page in `docs/`. It builds the site, checks the links and runs Vale (an error fails CI). |
| `mise run site` | To see the whole site: the pages and the docs at `/docs/`. It writes `_site/`. |
| `mise run generate`, then `mise run generate:check` | After a change to a workflow in `.github/workflows/`, or after `kit:update`. The job lists in `docs/src/data/generated/` come from `packages.yml` and from `release.yml` of kit at `kit.ref`. |
| `mise run lint` | Before each commit: the common files, golangci-lint, shellcheck, the workflow lint, govulncheck. |
| `go test ./internal/packaging -update` | After a change to `packaging/<name>/` or to `internal/packaging`. It writes the golden files of the package source again. Read the diff. |
| `go test ./internal/openvex -update` | After a change to the merge of the VEX files. It writes the golden file again. |
| `go test ./internal/record -update` | After a change to `internal/record/notes.md.tmpl`. It writes the golden text of the release of the site again. |
| `mise run package -- deb\|rpm <release.json> <source archive> <out>` | After a change to `packaging/`. It builds the packages in a container and runs lintian or rpmlint. Use the files of `mise run release:snapshot` of the component. |

## Rules of this repository

Add a row for each defect that a review finds, with the check that now
catches it.

| Rule | What went wrong without it | The check |
| --- | --- | --- |
| A change of a page comes with new golden files. Read their diff. | The site shows a page that nobody read. | `TestGolden*` (`go test ./internal/site`). |
| The release pages show the notes of a component word for word, and never its raw HTML. | A release could put a script into the site. | `TestMarkdownDropsRawHTML`. |
| A fixture of `internal/site/testdata/data` matches the schema of kit. | The pages read a file that no release has. | `releases.Load` in `TestGoldenReleases`. |
| Only the jobs `sign`, `build` and `vex` have the package subkey (environment `github-pages`). No job with the key builds code of a component. A pull request runs no job of `packages`. | A build of a release could read the key. | Review of `.github/workflows/packages.yml`. |
| A file of a pre-release has "." in place of "~" in its name (`record.StorageName`). | GitHub changes the name of a release file, and the record names a file that is not there. | `packaging/store.sh` compares each stored name. |
| The VEX file of a component only grows: a change of a state adds a statement, and an old statement stays. A statement by a person needs an `@id`. | The history of a state is lost, and a scanner reads a state that nobody can check. | `TestMergeAddsAStatementOnlyForAChange`. |
| The docs build in a job with no environment. No job with the package subkey runs npm. | A package of npm could read the key. | `TestOnlySignBuildAndVexReadThePackageKey`: the job `docs` has no environment and no secret. |
| A job list of the docs comes from a workflow file, and each job has a heading `### \`<id>\`` in the section "What each job does" of its page, in the order of the file. | A page that describes jobs that the workflow no longer has. | `TestTheJobListsOfTheDocsAreTheJobsOfTheWorkflows`, `mise run generate:check`. |
| Only the jobs `sign`, `vex` and `build` read the package subkey, each in the environment `github-pages`. | A job that runs code of a component could read the key. | `TestOnlySignBuildAndVexReadThePackageKey`. |
| A job with no environment reads only variables of the repository. The table of the page `maintain/settings` lists them. | The jobs `test`, `store` and `retest` read the fingerprint of the package subkey from the environment `github-pages`. The value was empty, and each test of a package failed. | `TestAJobWithNoEnvironmentReadsOnlyRepositoryVariables`. |
| A package passes lintian with the profiles of Debian and Ubuntu with no error and no warning, and rpmlint with no error. Each override (`debian/*.lintian-overrides`) and each filter (`packaging/rpmlintrc`) says why. | A package that the rules of the distribution refuse. | `packaging/deb.sh` and `packaging/rpm.sh`, in the CI job `packages (dry run)`. |

<!-- kit:begin agents -->
## The common files

Some files of this repository come from
[platform-kit-org/kit](https://github.com/platform-kit-org/kit): the agent
hooks, the lint settings, the common tasks and this section.
`.claude/kit-files` lists them. Do not change them here: the hook in
`.claude/settings.json` refuses such an edit, and `mise run kit:check` fails
in CI. Change the file in kit (`harness/`). Then run
`mise run kit:update <commit>` here.

| Task | When |
| --- | --- |
| `mise run kit:check` | Before each commit. It checks the common files and the structure of the repository. |
| `mise run kit:sync` | After a change of `kit.ref`. It copies the common files again. |
| `mise run kit:update <commit>` | To take a newer commit of kit. It changes `kit.ref`, `go.mod`, the docs package and the workflows together. |
| `mise run lint:actions` | After a change to `.github/`. It runs actionlint and zizmor. |
| `mise run pr:check -- --title '<title>' --body-file <file>` | Before you open a pull request. It checks the title and the text against the rules in `CONTRIBUTING.md`. |
| `mise run release:snapshot` | After a change to `.goreleaser.yaml`, `packaging.yaml` or the caller of the release workflow. It writes all files of a release into `dist/`, with no signature and no upload. |

A release starts with the skill `release` (`.claude/skills/release`). An
agent writes the notes and starts the workflow. A person merges the notes and
approves the publication.

Each repository has the same structure. A Go module is at the repository
root. A documentation site is in `docs/`. Each other part has one folder at
the root.

## How to prove a fix

1. Write the test first. It must fail on the code without the fix, for the
   reason that the fix removes. Revert the fix once, run the test, and see it
   fail; then restore the fix.
2. A test that passes either way proves nothing. A check that waits for a
   later read-back can hide an error of an earlier step.

## Writing

- Pages and commit bodies use ASD-STE100 rules: short sentences, one
  instruction for each step, the words of the STE style of the docs system.
  Vale checks the pages (`mise run docs:lint`); an error fails CI.
- Commits: Conventional Commits, one logical change for each commit, a body
  of short bullets that says what was wrong and what changed.
- A commit message has no temporary or local context: no link to a chat, a
  session or a work folder.
<!-- kit:end agents -->
