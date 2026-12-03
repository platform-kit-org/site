#!/usr/bin/env bash
# Copies the packages of the repositories from the releases of the site and
# checks each one against the signed SHA256SUMS of its release. A package
# never changes after its first build: each deploy takes the same files.
#
#   packaging/collect.sh <list> <out>
#
# <list> has one line "<tag> <file>" for each package (pk-site pool).
#
#   GH_TOKEN, GITHUB_REPOSITORY  as GitHub Actions sets them
#   PK_PACKAGES_FINGERPRINT      the fingerprint of the package subkey
#   PK_KEY                       the public project key (default: packaging/keys/platform-kit.asc)
set -euo pipefail

[ $# -eq 2 ] || { echo "usage: packaging/collect.sh <list> <out>" >&2; exit 2; }
list=$1 out=$2
repo=${GITHUB_REPOSITORY:?}
key=${PK_KEY:-packaging/keys/platform-kit.asc}
die() { echo "collect: $*" >&2; exit 1; }
[ -f "$key" ] || die "no public key at $key"
fpr=${PK_PACKAGES_FINGERPRINT// /}
[ -n "$fpr" ] || die "PK_PACKAGES_FINGERPRINT is not set"

GNUPGHOME=$(mktemp -d)
export GNUPGHOME
work=$(mktemp -d)
trap 'rm -rf "$GNUPGHOME" "$work"' EXIT
gpg --batch --quiet --import "$key"
mkdir -p "$out"

for tag in $(awk '{ print $1 }' "$list" | sort -u); do
  dir=$work/${tag//\//_}
  patterns=(-p SHA256SUMS -p SHA256SUMS.asc)
  while read -r t file; do
    [ "$t" = "$tag" ] && patterns+=(-p "$file")
  done <"$list"
  gh release download "$tag" -R "$repo" -D "$dir" "${patterns[@]}"
  status=$(gpg --batch --status-fd 1 --verify "$dir/SHA256SUMS.asc" "$dir/SHA256SUMS" 2>/dev/null) || die "$tag: the signature of SHA256SUMS does not check"
  [ "$(awk '$2 == "VALIDSIG" { print $3 }' <<<"$status")" = "$fpr" ] || die "$tag: SHA256SUMS is not signed by the package subkey $fpr"
  while read -r t file; do
    [ "$t" = "$tag" ] || continue
    line=$(grep -F "  $file" "$dir/SHA256SUMS" | awk -v f="$file" '$2 == f') || true
    [ -n "$line" ] || die "$tag: SHA256SUMS has no line for $file"
    (cd "$dir" && sha256sum --check --strict --quiet <<<"$line") || die "$tag: $file does not match SHA256SUMS"
    mv "$dir/$file" "$out/"
  done <"$list"
  echo "collect: $tag: the packages match the signed SHA256SUMS"
done
