#!/usr/bin/env bash
# Tests the signed packages of one release in one image, on the runner of
# this architecture: it checks SHA256SUMS.asc and SHA256SUMS, then runs
# packaging/test.sh in the image.
#
#   packaging/test-files.sh <files> <name> <image> <result>
#
# <result> gets the output of the test; its last line is the result as JSON.
#
#   PK_PACKAGES_FINGERPRINT  the fingerprint of the package subkey
#   PK_KEY                   the public project key (default: packaging/keys/platform-kit.asc)
#   PK_DOCKER_ARGS           more arguments of docker run
set -euo pipefail

[ $# -eq 4 ] || { echo "usage: packaging/test-files.sh <files> <name> <image> <result>" >&2; exit 2; }
files=$(cd "$1" && pwd) name=$2 image=$3 result=$4
here=$(cd "$(dirname "$0")" && pwd)
key=${PK_KEY:-$here/keys/platform-kit.asc}
die() { echo "test: $*" >&2; exit 1; }
[ -f "$key" ] || die "no public key at $key"
key=$(realpath "$key")
fpr=${PK_PACKAGES_FINGERPRINT// /}
[ -n "$fpr" ] || die "PK_PACKAGES_FINGERPRINT is not set"

GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'rm -rf "$GNUPGHOME"' EXIT
gpg --batch --quiet --import "$key"
status=$(gpg --batch --status-fd 1 --verify "$files/SHA256SUMS.asc" "$files/SHA256SUMS" 2>/dev/null) || die "the signature of SHA256SUMS does not check"
signer=$(awk '$2 == "VALIDSIG" { print $3 }' <<<"$status")
[ "$signer" = "$fpr" ] || die "SHA256SUMS is signed by $signer, not by the package subkey $fpr"
(cd "$files" && sha256sum --check --ignore-missing --strict --quiet SHA256SUMS)

docker image inspect "$image" >/dev/null 2>&1 || docker pull -q "$image" >/dev/null
digest=$(docker image inspect --format '{{if .RepoDigests}}{{index .RepoDigests 0}}{{else}}{{.Id}}{{end}}' "$image")
mkdir -p "$(dirname "$result")"
# shellcheck disable=SC2086 # PK_DOCKER_ARGS is a list of arguments
docker run --rm ${PK_DOCKER_ARGS:-} -e PK_TEST_IMAGE="$digest" -e PK_TEST_OFFLINE \
  -v "$here:/packaging:ro" -v "$key:/key/platform-kit.asc:ro" -v "$files:/files:ro" \
  "$image" bash /packaging/test.sh /files "$name" | tee "$result"
