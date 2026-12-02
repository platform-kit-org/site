#!/usr/bin/env bash
# Signs the packages of one release with the package subkey. It runs in a
# container of Fedora (rpmsign), with the folder packaging/ of the site at
# /packaging. The workflow packages runs it in the job sign, the only job
# with the key: no job that builds code of a component sees it.
#
#   sign.sh <dir>
#
# <dir> holds the files of the release of the site: the packages and the
# source packages. sign.sh signs each RPM (rpmsign), then writes SHA256SUMS
# of all files and its signature SHA256SUMS.asc, and checks both.
#
#   PK_SIGNING_KEY          the secret package subkey, ASCII armored
#   PK_SIGNING_PASSPHRASE   its passphrase, or empty
#   PK_SIGNING_FINGERPRINT  the fingerprint of the package subkey
#   PK_NO_INSTALL=1         use the tools of the image as they are
set -euo pipefail
. /packaging/lib.sh

dir=$(cd "${1:?usage: sign.sh <dir>}" && pwd)
: "${PK_SIGNING_KEY:?the secret package subkey is not set}"
: "${PK_SIGNING_FINGERPRINT:?the fingerprint of the package subkey is not set}"
fpr=${PK_SIGNING_FINGERPRINT// /}

if [ -z "${PK_NO_INSTALL:-}" ]; then
  dnf -y -q install rpm-sign gnupg2
fi

GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'rm -rf "$GNUPGHOME"' EXIT
chmod 0700 "$GNUPGHOME"
printf '%s\n' "$PK_SIGNING_KEY" | gpg --batch --quiet --import
pass=$GNUPGHOME/passphrase
printf '%s' "${PK_SIGNING_PASSPHRASE:-}" >"$pass"
gpg --batch --list-secret-keys --with-colons "$fpr" >/dev/null || die "the key has no secret subkey $fpr"
gpgargs=(--batch --pinentry-mode loopback --passphrase-file "$pass")

# GitHub changes the "~" of a pre-release in the name of a release file, so
# the files get a "." in its place (record.StorageName). apt and dnf read
# the version from the package, not from the name.
for f in "$dir"/*; do
  base=$(basename "$f")
  if [[ $base == *"~"* ]]; then mv "$f" "$dir/${base//\~/.}"; fi
done

# Each RPM gets the signature of the subkey. The "!" makes gpg use this
# subkey and no other.
shopt -s nullglob
rpms=("$dir"/*.rpm)
shopt -u nullglob
if [ ${#rpms[@]} -gt 0 ]; then
  rpmsign --addsign \
    --define "_gpg_name $fpr!" \
    --define "_openpgp_sign_id $fpr!" \
    --define "_gpg_sign_cmd_extra_args ${gpgargs[*]}" \
    "${rpms[@]}"
  gpg --batch --armor --export "$fpr" >"$GNUPGHOME/public.asc"
  rpmdb=$(mktemp -d)
  rpmkeys --dbpath "$rpmdb" --import "$GNUPGHOME/public.asc"
  for r in "${rpms[@]}"; do
    rpmkeys --dbpath "$rpmdb" --checksig "$r" | tee /dev/stderr | grep -q ': digests signatures OK$' ||
      die "$(basename "$r"): the signature does not check"
  done
  rm -rf "$rpmdb"
fi

cd "$dir"
rm -f SHA256SUMS SHA256SUMS.asc
sums=$(find . -maxdepth 1 -type f -printf '%f\n' | LC_ALL=C sort | xargs sha256sum)
printf '%s\n' "$sums" >SHA256SUMS
gpg "${gpgargs[@]}" --armor --detach-sign --local-user "$fpr!" --output SHA256SUMS.asc SHA256SUMS
gpg --batch --verify SHA256SUMS.asc SHA256SUMS
sha256sum --check --quiet SHA256SUMS
echo "signing=$fpr"
if [ -n "${PK_OWNER:-}" ]; then chown -R "$PK_OWNER" "$dir"; fi
