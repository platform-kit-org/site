#!/usr/bin/env bash
# Writes the APT and the DNF repository of the site from the packages of the
# newest releases, and signs both with the package subkey. It needs
# apt-ftparchive (apt-utils), createrepo_c and gpg.
#
#   packaging/repo.sh <packages> <out>
#
# <packages> holds the .deb and .rpm files, checked against the signed
# SHA256SUMS of their releases (packaging/collect.sh). <out> gets:
#
#   deb/pool/main/p/<name>/*.deb
#   deb/dists/testing/{Release,InRelease,Release.gpg}
#   deb/dists/testing/main/binary-{amd64,arm64}/Packages{,.gz,.xz}
#   rpm/testing/*.rpm, rpm/testing/repodata/{repomd.xml,repomd.xml.asc,...}
#
#   PK_SIGNING_KEY          the secret package subkey, ASCII armored
#   PK_SIGNING_PASSPHRASE   its passphrase, or empty
#   PK_SIGNING_FINGERPRINT  the fingerprint of the package subkey
#   SOURCE_DATE_EPOCH       the time of the indexes (default: now)
set -euo pipefail

[ $# -eq 2 ] || { echo "usage: packaging/repo.sh <packages> <out>" >&2; exit 2; }
in=$(cd "$1" && pwd)
out=$2
die() { echo "repo: $*" >&2; exit 1; }
: "${PK_SIGNING_KEY:?the secret package subkey is not set}"
: "${PK_SIGNING_FINGERPRINT:?the fingerprint of the package subkey is not set}"
fpr=${PK_SIGNING_FINGERPRINT// /}
suite=testing
arches="amd64 arm64"

rm -rf "$out"
mkdir -p "$out"
out=$(cd "$out" && pwd)

GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'rm -rf "$GNUPGHOME"' EXIT
printf '%s\n' "$PK_SIGNING_KEY" | gpg --batch --quiet --import
pass=$GNUPGHOME/passphrase
printf '%s' "${PK_SIGNING_PASSPHRASE:-}" >"$pass"
sign=(gpg --batch --yes --pinentry-mode loopback --passphrase-file "$pass" --local-user "$fpr!" --digest-algo SHA512)

# APT: one suite, one component, the pool after the first letter of the name.
deb=$out/deb
shopt -s nullglob
for f in "$in"/*.deb; do
  name=$(dpkg-deb --field "$f" Package)
  mkdir -p "$deb/pool/main/${name:0:1}/$name"
  cp -p "$f" "$deb/pool/main/${name:0:1}/$name/"
done
shopt -u nullglob
(
  cd "$deb"
  for arch in $arches; do
    dir=dists/$suite/main/binary-$arch
    mkdir -p "$dir"
    apt-ftparchive --arch "$arch" packages pool >"$dir/Packages"
    gzip -9nk "$dir/Packages"
    xz -9k "$dir/Packages"
  done
  apt-ftparchive \
    -o APT::FTPArchive::Release::Origin=platform-kit \
    -o APT::FTPArchive::Release::Label=platform-kit \
    -o APT::FTPArchive::Release::Suite=$suite \
    -o APT::FTPArchive::Release::Codename=$suite \
    -o "APT::FTPArchive::Release::Architectures=$arches" \
    -o APT::FTPArchive::Release::Components=main \
    -o "APT::FTPArchive::Release::Description=The packages of platform-kit, channel $suite" \
    -o APT::FTPArchive::Release::Acquire-By-Hash=no \
    release "dists/$suite" >Release.tmp
  mv Release.tmp "dists/$suite/Release"
  "${sign[@]}" --clearsign --output "dists/$suite/InRelease" "dists/$suite/Release"
  "${sign[@]}" --armor --detach-sign --output "dists/$suite/Release.gpg" "dists/$suite/Release"
  gpg --batch --verify "dists/$suite/InRelease"
  gpg --batch --verify "dists/$suite/Release.gpg" "dists/$suite/Release"
)

# DNF: one repository for both architectures. dnf takes the packages of its
# architecture. The RPMs carry their own signatures (packaging/sign.sh).
rpm=$out/rpm/$suite
mkdir -p "$rpm"
shopt -s nullglob
for f in "$in"/*.rpm; do
  case "$f" in *.src.rpm) continue ;; esac
  cp -p "$f" "$rpm/"
done
shopt -u nullglob
createrepo_c --quiet --checksum sha256 --no-database \
  --revision "${SOURCE_DATE_EPOCH:-$(date +%s)}" "$rpm"
"${sign[@]}" --armor --detach-sign --output "$rpm/repodata/repomd.xml.asc" "$rpm/repodata/repomd.xml"
gpg --batch --verify "$rpm/repodata/repomd.xml.asc" "$rpm/repodata/repomd.xml"

find "$out" -type f | sed "s|^$out/||" | LC_ALL=C sort
