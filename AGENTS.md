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

## Commands

Run tasks from the repository root. `mise tasks` lists them.

| Task | When |
| --- | --- |
| `mise run test` | Each change to Go code or to a template. |
| `go test ./internal/site -update` | After a change to a template or to the components. It writes the golden files again. Read the diff. |
| `mise run fetch`, then `mise run pages` | To see the site with the releases of today: it writes `data/` and `_site/`. |
| `mise run lint` | Before each commit: the common files, golangci-lint, shellcheck, the workflow lint, govulncheck. |

## Rules of this repository

Add a row for each defect that a review finds, with the check that now
catches it.

| Rule | What went wrong without it | The check |
| --- | --- | --- |
| A change of a page comes with new golden files. Read their diff. | The site shows a page that nobody read. | `TestGolden*` (`go test ./internal/site`). |
| The release pages show the notes of a component word for word, and never its raw HTML. | A release could put a script into the site. | `TestMarkdownDropsRawHTML`. |
| A fixture of `internal/site/testdata/data` matches the schema of kit. | The pages read a file that no release has. | `releases.Load` in `TestGoldenReleases`. |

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
