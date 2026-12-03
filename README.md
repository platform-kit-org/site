# site

The apex site of [platform-kit](https://platform-kit.org/): the start page,
the release pages of each component with their Atom feeds, the APT and DNF
repositories of the packages, the legal notice and the privacy policy. The
program `pk-site` writes the pages, and GitHub Pages serves them from this
repository.

The site builds the .deb and .rpm packages of each release of pk-lab and
pk-metal after the rules of Debian and Fedora (`packaging/`). It signs them
with the package subkey of the project key. Install steps:
[platform-kit.org/packages](https://platform-kit.org/packages/). Each day,
the site checks the published programs for known vulnerabilities and keeps
the result as OpenVEX files: [platform-kit.org/vex](https://platform-kit.org/vex/).

The docs of the release model are at
[platform-kit.org/docs](https://platform-kit.org/docs/): how a release works,
how to install and verify it, and the keys.

## Status

Experimental. The site has no release of its own.

## Work on the site

1. Install [mise](https://mise.jdx.dev/).
2. Run `mise trust` and then `mise install` in the repository root.
3. Run `mise tasks` to see every task.

[CONTRIBUTING.md](CONTRIBUTING.md) has the rules. The code is under the
Apache License 2.0 ([LICENSE](LICENSE)).
