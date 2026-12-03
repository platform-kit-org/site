#!/usr/bin/env bash
# The daily VEX check of one component: govulncheck -mode binary on the
# amd64 program of each of its newest releases, then pk-site vex merge into
# vex/<name>.openvex.json of the branch vex. A change gives a new version of
# the file and its signature by the package subkey. Fixed steps, no LLM.
#
#   packaging/vex.sh <component> <targets> <vex> <out>
#
# <targets> has the lines of pk-site vex targets. <vex> is a checkout of the
# branch vex. <out> gets archives/ (the checked archives), scans/,
# changes.json and the line changed=true|false.
#
#   GH_TOKEN                 a token that may read the releases
#   PK_RELEASE_FINGERPRINT   the fingerprint of the release subkey
#   PK_KEY                   the public project key (default: packaging/keys/platform-kit.asc)
#   PK_SITE                  the program pk-site (default: bin/pk-site)
#   GOVULNCHECK              the command of govulncheck
#   PK_SIGNING_KEY, PK_SIGNING_PASSPHRASE, PK_SIGNING_FINGERPRINT
#                            the package subkey, for the signature of the file
set -euo pipefail

[ $# -eq 4 ] || { echo "usage: packaging/vex.sh <component> <targets> <vex> <out>" >&2; exit 2; }
component=$1 targets=$2 vex=$3 out=$4
site=${PK_SITE:-bin/pk-site}
key=${PK_KEY:-packaging/keys/platform-kit.asc}
read -r -a govulncheck <<<"${GOVULNCHECK:-go run golang.org/x/vuln/cmd/govulncheck@v1.10.0}"
die() { echo "vex: $*" >&2; exit 1; }
[ -f "$key" ] || die "no public key at $key"
fpr=${PK_RELEASE_FINGERPRINT// /}
[ -n "$fpr" ] || die "PK_RELEASE_FINGERPRINT is not set"

rm -rf "$out"
mkdir -p "$out/archives" "$out/scans" "$out/work"
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'rm -rf "$GNUPGHOME"' EXIT
gpg --batch --quiet --import "$key"

repository=
while read -r c version repo archive sums sig; do
  [ "$c" = "$component" ] || continue
  repository=$repo
  dir=$out/work/$version
  gh release download "$version" -R "$repo" -D "$dir" -p "$archive" -p "$sums" -p "$sig"
  status=$(gpg --batch --status-fd 1 --verify "$dir/$sig" "$dir/$sums" 2>/dev/null) || die "$version: the signature of $sums does not check"
  [ "$(awk '$2 == "VALIDSIG" { print $3 }' <<<"$status")" = "$fpr" ] || die "$version: $sums is not signed by the release subkey"
  (cd "$dir" && grep -E "  $archive\$" "$sums" | sha256sum --check --strict --quiet) || die "$version: $archive does not match $sums"
  tar -xzf "$dir/$archive" -C "$dir"
  program=$(find "$dir" -type f -name "$component" -perm -u+x | head -n 1)
  [ -n "$program" ] || die "$version: $archive has no program $component"
  "${govulncheck[@]}" -mode binary -format openvex "$program" >"$out/scans/$version.openvex.json"
  mv "$dir/$archive" "$out/archives/"
done <"$targets"
[ -n "$repository" ] || { echo "changed=false" | tee "$out/result.env"; exit 0; }

# The statements by a person, from the main branch of the component.
statements=()
if gh api -H 'Accept: application/vnd.github.raw+json' "repos/$repository/contents/vex/statements.openvex.json" >"$out/statements.openvex.json" 2>/dev/null; then
  statements=(--statements "$out/statements.openvex.json")
fi

file=$vex/vex/$component.openvex.json
"$site" vex merge --component "$component" --scans "$out/scans" --file "$file" "${statements[@]}" --changes "$out/changes.json" | tee "$out/result.env"
if grep -qx 'changed=true' "$out/result.env"; then
  : "${PK_SIGNING_KEY:?the secret package subkey is not set}"
  printf '%s\n' "$PK_SIGNING_KEY" | gpg --batch --quiet --import
  pass=$GNUPGHOME/passphrase
  printf '%s' "${PK_SIGNING_PASSPHRASE:-}" >"$pass"
  gpg --batch --yes --pinentry-mode loopback --passphrase-file "$pass" --local-user "${PK_SIGNING_FINGERPRINT// /}!" \
    --armor --detach-sign --output "$file.asc" "$file"
  gpg --batch --verify "$file.asc" "$file"
fi
rm -rf "$out/work"
