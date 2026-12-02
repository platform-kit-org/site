#!/usr/bin/env bash
# Builds the Debian packages of one release and checks them with lintian. It
# runs in a container of the distribution (debian:latest), with the folder
# packaging/ of the site at /packaging. packaging/build.sh starts it.
#
#   deb.sh <work> full     the source package and the package of this architecture
#   deb.sh <work> binary   the package of this architecture only
#
# <work> holds what pk-site package wrote: <name>_<upstream>.orig.tar.gz and
# the folder <name>-<upstream> with debian/. The results go to <work>/out:
# the files of the packages, and build.env with the facts of the build.
#
# PK_NO_INSTALL=1 uses the tools of the image as they are. PK_GO=go.dev
# takes the Go release of packaging/go.dev also when the Go of the
# distribution is new enough.
set -euo pipefail
. /packaging/lib.sh

work=${1:?usage: deb.sh <work> full|binary}
mode=${2:?usage: deb.sh <work> full|binary}
export DEBIAN_FRONTEND=noninteractive

if [ -z "${PK_NO_INSTALL:-}" ]; then
  apt-get update -q
  apt-get install -y -q --no-install-recommends build-essential ca-certificates curl dpkg-dev debhelper lintian golang-go
fi

src=$(find "$work" -mindepth 1 -maxdepth 1 -type d ! -name out | head -n 1)
if [ -z "$src" ] || [ ! -d "$src/debian" ]; then
  die "$work has no source folder with debian/"
fi
name=$(dpkg-parsechangelog -l "$src/debian/changelog" -S Source)
need=$(go_line "$src/go.mod")

profiles=
go_from=$(system)
if [ "${PK_GO:-}" != go.dev ] && go_meets "$need"; then
  log "Go $(go env GOVERSION) of the distribution meets go $need"
else
  go_dev "$need"
  go_from=go.dev
  # The build profile leaves out the build dependency on golang-go.
  profiles=pkg.$name.godev
fi

case "$mode" in
  full) build=-F ;;
  binary) build=-B ;;
  *) die "the mode is full or binary, not $mode" ;;
esac
(cd "$src" && dpkg-buildpackage -us -uc "$build" ${profiles:+-P"$profiles"})

cd "$work"
changes=$(find . -maxdepth 1 -name '*.changes' | head -n 1)
[ -n "$changes" ] || die "dpkg-buildpackage wrote no .changes file"
# No error and no warning with the profile of Debian and of Ubuntu. Each
# override in debian/ says why. The .changes file names the suite "testing"
# of the repository of the site, which is not a suite of Ubuntu: the profile
# of Ubuntu checks the source package and the packages only.
log "lintian --profile debian"
lintian --profile debian --fail-on error,warning --display-level '>=info' --tag-display-limit 0 "$changes"
log "lintian --profile ubuntu"
shopt -s nullglob
files=(./*.dsc ./*.deb)
shopt -u nullglob
lintian --profile ubuntu --fail-on error,warning --display-level '>=info' --tag-display-limit 0 "${files[@]}"

rm -rf out
mkdir -p out
for f in *.deb *.dsc *.debian.tar.xz *.orig.tar.gz *.buildinfo *.changes; do
  [ -f "$f" ] && cp -p "$f" out/
done
{
  echo "package_version=$(dpkg-parsechangelog -l "$src/debian/changelog" -S Version)"
  echo "system=$(system)"
  echo "go=$(go env GOVERSION)"
  echo "go_from=$go_from"
  echo "lint=lintian with the profiles debian and ubuntu: no error, no warning."
} >out/build.env
cat out/build.env

if [ -n "${PK_OWNER:-}" ]; then chown -R "$PK_OWNER" "$work"; fi
