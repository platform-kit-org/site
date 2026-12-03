#!/usr/bin/env bash
# Builds the packages of one release of one component for one format, on the
# architecture of this runner.
#
#   packaging/build.sh <deb|rpm> <release.json> <source archive> <out> [full|binary]
#
# It writes the source of the package with pk-site package, then builds the
# packages in a container of the distribution: deb.sh in debian:latest,
# rpm.sh in fedora:latest. "full" (the default) also makes the source
# package; "binary" makes the package of this architecture only. The results
# and build.env go to <out>.
#
# Settings:
#   PK_SITE         the program pk-site (default: bin/pk-site)
#   PK_HISTORY      a folder with <version>/release.json of the older releases
#   PK_SNAPSHOT=1   accept the release.json of a snapshot (a test)
#   PK_DEB_IMAGE    the image of the Debian build (default: debian:latest)
#   PK_RPM_IMAGE    the image of the RPM build (default: fedora:latest)
#   PK_DOCKER_ARGS  more arguments of docker run, for example -e PK_NO_INSTALL=1
set -euo pipefail

usage() {
  echo "usage: packaging/build.sh <deb|rpm> <release.json> <source archive> <out> [full|binary]" >&2
  exit 2
}
[ $# -ge 4 ] || usage
format=$1 index=$2 archive=$3 out=$4 mode=${5:-full}
here=$(cd "$(dirname "$0")" && pwd)
site=${PK_SITE:-bin/pk-site}

case "$format" in
  deb) image=${PK_DEB_IMAGE:-debian:latest} script=deb.sh ;;
  rpm) image=${PK_RPM_IMAGE:-fedora:latest} script=rpm.sh ;;
  *) usage ;;
esac

rm -rf "$out"
mkdir -p "$out/work"
out=$(cd "$out" && pwd)
args=(package --format "$format" --release "$index" --source "$archive" --packaging "$here" --out "$out/work")
[ -n "${PK_HISTORY:-}" ] && args+=(--history "$PK_HISTORY")
[ -n "${PK_SNAPSHOT:-}" ] && args+=(--snapshot)
"$site" "${args[@]}" >"$out/package.env"
cat "$out/package.env"

if ! docker image inspect "$image" >/dev/null 2>&1; then
  docker pull -q "$image"
fi
# The digest of the image goes into the record of the packages.
digest=$(docker image inspect --format '{{if .RepoDigests}}{{index .RepoDigests 0}}{{else}}{{.Id}}{{end}}' "$image")

# shellcheck disable=SC2086 # PK_DOCKER_ARGS is a list of arguments
docker run --rm ${PK_DOCKER_ARGS:-} \
  -e PK_OWNER="$(id -u):$(id -g)" -e PK_GO -e PK_NO_INSTALL -e PK_RPM_DIST -e PK_RPM_NODEPS \
  -v "$here:/packaging:ro" -v "$out/work:/work" \
  "$image" bash "/packaging/$script" /work "$mode"

mv "$out"/work/out/* "$out/"
{
  cat "$out/package.env"
  echo "format=$format"
  echo "image=$digest"
  cat "$out/build.env"
} >"$out/result.env"
rm -rf "$out/work" "$out/build.env" "$out/package.env"
ls -l "$out"
