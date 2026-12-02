#!/usr/bin/env bash
# Installs the package of one component in a container of a distribution,
# with the signature checks on, and runs "<name> version". It runs in
# fedora:latest, debian:latest and ubuntu:26.04, with the folder packaging/ of
# the site at /packaging and the public key at /key/platform-kit.asc.
#
#   test.sh <dir> <name>
#
# <dir> holds the signed packages of the release. The job checks
# SHA256SUMS.asc and SHA256SUMS before. dnf checks the signature of the RPM
# again. The last line of the output is the result as JSON, for the record.
#
#   PK_TEST_IMAGE    the image, with its digest, for the record
#   PK_TEST_OFFLINE  no package of the distribution: no Recommends (a test
#                    on a workstation without the mirrors)
set -euo pipefail
. /packaging/lib.sh

dir=${1:?usage: test.sh <dir> <name>}
name=${2:?usage: test.sh <dir> <name>}
key=/key/platform-kit.asc
[ -f "$key" ] || die "no public key at $key"
export DEBIAN_FRONTEND=noninteractive

json() { printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g'; }

if command -v apt-get >/dev/null; then
  arch=$(dpkg --print-architecture)
  file=$(find "$dir" -maxdepth 1 -name "${name}_*_$arch.deb" | head -n 1)
  [ -n "$file" ] || die "no package ${name}_*_$arch.deb in $dir"
  if [ -n "${PK_TEST_OFFLINE:-}" ]; then
    apt-get install -y -q --no-install-recommends "$file"
  else
    apt-get update -q
    apt-get install -y -q "$file"
  fi
  package="$name $(dpkg-query -W -f '${Version}' "$name")"
else
  arch=$(uname -m)
  file=$(find "$dir" -maxdepth 1 -name "$name-*.$arch.rpm" | head -n 1)
  [ -n "$file" ] || die "no package $name-*.$arch.rpm in $dir"
  rpmkeys --import "$key"
  rpmkeys --checksig "$file" | grep -q ': digests signatures OK$' || die "$(basename "$file"): the signature does not check"
  if [ -n "${PK_TEST_OFFLINE:-}" ]; then
    dnf -y -q --disablerepo='*' --setopt=install_weak_deps=False --setopt=localpkg_gpgcheck=1 install "$file"
  else
    dnf -y -q --setopt=localpkg_gpgcheck=1 install "$file"
  fi
  package="$name $(rpm -q --qf '%{VERSION}-%{RELEASE}' "$name")"
  case "$arch" in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; esac
fi

# The files of the package are where the distribution looks for them. The
# images leave out the man pages (nodocs, a minimized system), so the list of
# the package is the check, not the disk.
if command -v dpkg-query >/dev/null; then
  files=$(dpkg-query -L "$name")
else
  files=$(rpm -ql "$name")
fi
for f in "/usr/bin/$name" "/usr/share/bash-completion/completions/$name" "/usr/share/man/man1/$name.1.gz"; do
  grep -qx "$f" <<<"$files" || die "the package has no $f"
done

output=$("$name" version 2>&1 | head -n 1)
log "$package: $output"
printf '{"system":"%s","image":"%s","arch":"%s","package":"%s","output":"%s","passed":true}\n' \
  "$(json "$(system)")" "$(json "${PK_TEST_IMAGE:-}")" "$arch" "$(json "$package")" "$(json "$output")"
