#!/usr/bin/env bash
# Builds the RPM packages of one release and checks them with rpmlint. It
# runs in a container of the distribution (fedora:latest), with the folder
# packaging/ of the site at /packaging. packaging/build.sh starts it.
#
#   rpm.sh <work> full     the source package and the package of this architecture
#   rpm.sh <work> binary   the package of this architecture only
#
# <work> holds what pk-site package wrote: SPECS/<name>.spec and the source
# archive in SOURCES/. The results go to <work>/out: the files of the
# packages, and build.env with the facts of the build.
#
# PK_NO_INSTALL=1 uses the tools of the image as they are. PK_GO=go.dev
# takes the Go release of packaging/go.dev also when the Go of the
# distribution is new enough. PK_RPM_DIST sets the macro %{dist} on a system
# that has none (a test outside Fedora). PK_RPM_NODEPS=1 skips the check of
# the build dependencies (a test outside Fedora).
set -euo pipefail
. /packaging/lib.sh

work=$(cd "${1:?usage: rpm.sh <work> full|binary}" && pwd)
mode=${2:?usage: rpm.sh <work> full|binary}

if [ -z "${PK_NO_INSTALL:-}" ]; then
  dnf -y -q install rpm-build rpmlint 'dnf5-command(builddep)' golang curl tar gzip
fi

spec=$(find "$work/SPECS" -maxdepth 1 -name '*.spec' | head -n 1)
[ -n "$spec" ] || die "$work/SPECS has no spec file"
archive=$(find "$work/SOURCES" -maxdepth 1 -name '*.tar.gz' | head -n 1)
[ -n "$archive" ] || die "$work/SOURCES has no source archive"
mkdir -p "$work/tmp"
tar -xzf "$archive" -C "$work/tmp" --wildcards --no-anchored '*/go.mod' --exclude '*/vendor/*'
need=$(go_line "$(find "$work/tmp" -maxdepth 2 -name go.mod | head -n 1)")
rm -rf "$work/tmp"

args=(--define "_topdir $work")
[ -n "${PK_RPM_DIST:-}" ] && args+=(--define "dist $PK_RPM_DIST")
[ -n "${PK_RPM_NODEPS:-}" ] && args+=(--nodeps)
go_from=$(system)
if [ "${PK_GO:-}" != go.dev ] && go_meets "$need"; then
  log "Go $(go env GOVERSION) of the distribution meets go $need"
else
  go_dev "$need"
  go_from=go.dev
  # The spec file leaves out the build dependency on golang.
  args+=(--with godev)
fi

if [ -z "${PK_NO_INSTALL:-}" ]; then
  bcond=()
  [[ " ${args[*]} " == *" --with godev "* ]] && bcond=(--with godev)
  dnf -y -q builddep "${bcond[@]}" "$spec"
fi

case "$mode" in
  full) build=-ba ;;
  binary) build=-bb ;;
  *) die "the mode is full or binary, not $mode" ;;
esac
rpmbuild "$build" "${args[@]}" "$spec"

rm -rf "$work/out"
mkdir -p "$work/out"
find "$work/RPMS" "$work/SRPMS" -name '*.rpm' -exec cp -p {} "$work/out/" \; 2>/dev/null
# No error. The file rpmlintrc says why each filter is there.
log "rpmlint"
rpmlint -r /packaging/rpmlintrc "$spec" "$work"/out/*.rpm
binary=$(find "$work/out" -name '*.rpm' ! -name '*.src.rpm' | head -n 1)
{
  echo "package_version=$(rpm -qp --qf '%{VERSION}-%{RELEASE}' "$binary")"
  echo "system=$(system)"
  echo "go=$(go env GOVERSION)"
  echo "go_from=$go_from"
  echo "lint=rpmlint: no error."
} >"$work/out/build.env"
cat "$work/out/build.env"

if [ -n "${PK_OWNER:-}" ]; then chown -R "$PK_OWNER" "$work"; fi
