#!/usr/bin/env bash
# Checks one release of a component before the site builds its packages, and
# downloads release.json and the source archive. It runs on the runner of the
# job verify, with gh, gpg, jq and pk-site.
#
#   packaging/verify.sh <component> <version> <repository> <out>
#
# The checks: release.json names the component, the version and the
# repository; the release subkey signed checksums.txt; the digests of
# checksums.txt match; the kit workflow signed the provenance of the source
# archive and of release.json (gh attestation verify --signer-workflow); the
# release is immutable and its attestation is valid (gh release verify).
# The facts go to <out>/verify.env.
#
#   GH_TOKEN                 a token that may read the release
#   PK_KEY                   the public project key (default: packaging/keys/platform-kit.asc)
#   PK_RELEASE_FINGERPRINT   the fingerprint of the release subkey
#   PK_SITE                  the program pk-site (default: bin/pk-site)
set -euo pipefail

[ $# -eq 4 ] || { echo "usage: packaging/verify.sh <component> <version> <repository> <out>" >&2; exit 2; }
component=$1 version=$2 repository=$3 out=$4
site=${PK_SITE:-bin/pk-site}
key=${PK_KEY:-packaging/keys/platform-kit.asc}
workflow=platform-kit-org/kit/.github/workflows/release.yml
die() { echo "verify: $*" >&2; exit 1; }

[ -f "$key" ] || die "no public key at $key"
fpr=${PK_RELEASE_FINGERPRINT// /}
[ -n "$fpr" ] || die "PK_RELEASE_FINGERPRINT is not set"

rm -rf "$out"
mkdir -p "$out"
gh release download "$version" -R "$repository" -D "$out" \
  -p '*_release.json' -p '*_source.tar.gz' -p '*_checksums.txt' -p '*_checksums.txt.asc'
index=$(find "$out" -maxdepth 1 -name '*_release.json')
sums=$(find "$out" -maxdepth 1 -name '*_checksums.txt')
source=$(find "$out" -maxdepth 1 -name '*_source.tar.gz')
for f in "$index" "$sums" "$source" "$sums.asc"; do
  [ -f "$f" ] || die "the release $repository $version has no $(basename "${f:-file}")"
done

# release.json: the component, the version and the repository of the hint.
"$site" check --release "$index" --component "$component" --version "$version" --repository "$repository"

# The release subkey signed checksums.txt.
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'rm -rf "$GNUPGHOME"' EXIT
gpg --batch --quiet --import "$key"
status=$(gpg --batch --status-fd 1 --verify "$sums.asc" "$sums" 2>/dev/null) || die "the signature of $(basename "$sums") does not check"
signer=$(awk '$2 == "VALIDSIG" { print $3 }' <<<"$status")
[ "$signer" = "$fpr" ] || die "$(basename "$sums") is signed by $signer, not by the release subkey $fpr"

# The digests of the source archive and of release.json.
(cd "$out" && sha256sum --check --ignore-missing --strict "$(basename "$sums")")
for f in "$index" "$source"; do
  grep -q "  $(basename "$f")\$" "$sums" || die "$(basename "$sums") has no line for $(basename "$f")"
done

# The kit workflow built them: its identity signed the provenance.
for f in "$source" "$index"; do
  gh attestation verify "$f" -R "$repository" --signer-workflow "$workflow" --format json >"$out/attestation.json"
done
digest=$(jq -r '.[0].verificationResult.signature.certificate.buildSignerDigest' "$out/attestation.json")
rm -f "$out/attestation.json"

# The release is immutable, and GitHub signed its attestation.
gh release verify "$version" -R "$repository"

{
  echo "date=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "workflow=$workflow@$digest"
  echo "signature=$fpr"
  echo "release_attestation=true"
  echo "index=$(basename "$index")"
  echo "source=$(basename "$source")"
} >"$out/verify.env"
cat "$out/verify.env"
