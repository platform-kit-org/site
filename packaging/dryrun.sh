#!/usr/bin/env bash
# A dry run of the packages of one release, with a throwaway key: build,
# sign, install tests, the APT and DNF repositories, and install tests from
# the repositories. Nothing leaves the workstation or the runner. The CI of
# the site runs it on a snapshot of pk-lab (mise run release:snapshot in the
# lab repository).
#
#   packaging/dryrun.sh <dist> <name> <out>
#
# <dist> holds release.json and the source archive of the release (the
# folder dist/ of a snapshot). The other settings are the ones of
# packaging/build.sh and packaging/test.sh, and:
#
#   PK_SIGN_IMAGE   the image of packaging/sign.sh (default: fedora:latest)
#   PK_TOOLS_IMAGE  an image with apt-ftparchive, createrepo_c and gpg for
#                   packaging/repo.sh (default: the tools of this system)
#   PK_TEST_IMAGES  the images of the install tests
#                   (default: fedora:latest debian:latest ubuntu:26.04)
set -euo pipefail

[ $# -eq 3 ] || { echo "usage: packaging/dryrun.sh <dist> <name> <out>" >&2; exit 2; }
dist=$1 name=$2 out=$3
here=$(cd "$(dirname "$0")" && pwd)
index=$(find "$dist" -maxdepth 1 -name "${name}_*_release.json" | head -n 1)
archive=$(find "$dist" -maxdepth 1 -name "${name}_*_source.tar.gz" | head -n 1)
[ -n "$index" ] && [ -n "$archive" ] || { echo "dryrun: $dist has no release.json or source archive of $name" >&2; exit 1; }
rm -rf "$out"
mkdir -p "$out"/{files,builds,tests,key,pool}
out=$(cd "$out" && pwd)
export PK_SNAPSHOT=1

echo "== a throwaway project key with a package subkey"
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'rm -rf "$GNUPGHOME"' EXIT
gpg --batch --quiet --passphrase '' --quick-gen-key "platform-kit dry run <dryrun@invalid>" ed25519 cert 1d
primary=$(gpg --batch --with-colons --list-keys | awk -F: '$1 == "fpr" { print $10; exit }')
gpg --batch --quiet --passphrase '' --quick-add-key "$primary" ed25519 sign 1d
sub=$(gpg --batch --with-colons --list-keys "$primary" | awk -F: '$1 == "fpr" { n++; if (n == 2) print $10 }')
gpg --batch --armor --export "$primary" >"$out/key/platform-kit.asc"
PK_SIGNING_KEY=$(gpg --batch --armor --export-secret-subkeys "$sub!")
PK_SIGNING_FINGERPRINT=$sub
export PK_SIGNING_KEY PK_SIGNING_FINGERPRINT PK_PACKAGES_FINGERPRINT=$sub PK_KEY=$out/key/platform-kit.asc

for format in deb rpm; do
  echo "== build $format"
  "$here/build.sh" "$format" "$index" "$archive" "$out/build-$format" full
  mv "$out/build-$format/result.env" "$out/builds/$format-amd64.env"
  find "$out/build-$format" -maxdepth 1 -type f ! -name '*.buildinfo' ! -name '*.changes' -exec mv {} "$out/files/" \;
done

echo "== sign"
# shellcheck disable=SC2086 # PK_DOCKER_ARGS is a list of arguments
docker run --rm ${PK_DOCKER_ARGS:-} -e PK_SIGNING_KEY -e PK_SIGNING_FINGERPRINT -e PK_NO_INSTALL \
  -e PK_OWNER="$(id -u):$(id -g)" -v "$here:/packaging:ro" -v "$out/files:/files" \
  "${PK_SIGN_IMAGE:-fedora:latest}" bash /packaging/sign.sh /files

images=${PK_TEST_IMAGES:-fedora:latest debian:latest ubuntu:26.04}
for image in $images; do
  echo "== install test from the files in $image"
  "$here/test-files.sh" "$out/files" "$name" "$image" "$out/tests/${image//[:\/]/-}.json"
done

echo "== record"
printf 'date=%s\nworkflow=dry run\nsignature=dry run\nrelease_attestation=false\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >"$out/verify.env"
"${PK_SITE:-bin/pk-site}" record --snapshot --release "$index" --files "$out/files" --builds "$out/builds" \
  --tests "$out/tests" --verify "$out/verify.env" --signing "$sub" --site dryrun --run dryrun --out "$out/record"

echo "== APT and DNF repositories"
find "$out/files" -maxdepth 1 \( -name '*.deb' -o -name '*.rpm' \) ! -name '*.src.rpm' -exec cp {} "$out/pool/" \;
if [ -n "${PK_TOOLS_IMAGE:-}" ]; then
  # shellcheck disable=SC2086 # PK_DOCKER_ARGS is a list of arguments
  docker run --rm ${PK_DOCKER_ARGS:-} -e PK_SIGNING_KEY -e PK_SIGNING_FINGERPRINT \
    -v "$here:/packaging:ro" -v "$out:/out" "$PK_TOOLS_IMAGE" bash /packaging/repo.sh /out/pool /out/repo
else
  "$here/repo.sh" "$out/pool" "$out/repo"
fi

for image in $images; do
  echo "== install test from the repositories in $image"
  # shellcheck disable=SC2086 # PK_DOCKER_ARGS is a list of arguments
  docker run --rm ${PK_DOCKER_ARGS:-} -e PK_TEST_REPO=file:///repo -e PK_TEST_IMAGE="$image" -e PK_TEST_OFFLINE \
    -v "$here:/packaging:ro" -v "$here/../public/packages:/public:ro" \
    -v "$out/key/platform-kit.asc:/key/platform-kit.asc:ro" -v "$out/repo:/repo:ro" \
    "$image" bash /packaging/test.sh /repo "$name" | tail -n 1
done
echo "dryrun: $name passed. The files are in $out."
