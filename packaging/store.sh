#!/usr/bin/env bash
# Makes the release pkg/<component>/<version> of the site: the signed
# packages, the source packages, SHA256SUMS and its signature, the
# provenance and the record. The job store of the workflow packages runs it.
#
#   packaging/store.sh <tag> <files> <record>
#
# <files> holds the files of the release, <record> the record
# (<c>_<n>_packages.json) and notes.md. A draft with the tag, from a run
# that failed, is removed first. A published release is never changed:
# the organization makes each release immutable. GitHub must keep each file
# name, else the record and the repositories name a file that is not there.
#
#   GH_TOKEN, GITHUB_REPOSITORY, GITHUB_SHA   as GitHub Actions sets them
set -euo pipefail

[ $# -eq 3 ] || { echo "usage: packaging/store.sh <tag> <files> <record>" >&2; exit 2; }
tag=$1 files=$2 record=$3
repo=${GITHUB_REPOSITORY:?}
die() { echo "store: $*" >&2; exit 1; }

old=$(gh api --paginate "repos/$repo/releases?per_page=100" --jq ".[] | select(.tag_name == \"$tag\") | \"\(.id) \(.draft)\"")
if [ -n "$old" ]; then
  read -r id draft <<<"$old"
  [ "$draft" = true ] || die "the release $tag is published already"
  gh api -X DELETE "repos/$repo/releases/$id"
fi

component=${tag#pkg/}
component=${component%/*}
version=${tag##*/}
id=$(gh api -X POST "repos/$repo/releases" \
  -f tag_name="$tag" -f target_commitish="${GITHUB_SHA:?}" \
  -f name="$component $version: packages" -F body=@"$record/notes.md" \
  -F draft=true -f make_latest=false --jq .id)

for f in "$files"/* "$record"/*_packages.json; do
  name=$(basename "$f")
  got=$(gh api -X POST "https://uploads.github.com/repos/$repo/releases/$id/assets?name=$name" \
    -H 'Content-Type: application/octet-stream' --input "$f" --jq .name)
  [ "$got" = "$name" ] || die "GitHub stored $name as $got"
done

url=$(gh api -X PATCH "repos/$repo/releases/$id" -F draft=false -f make_latest=false --jq .html_url)
echo "url=$url"
