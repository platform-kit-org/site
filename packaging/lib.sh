# shellcheck shell=bash
# The functions of the scripts of packaging/. The scripts that run in a
# container of a distribution source this file from /packaging.

die() {
  echo "packaging: $*" >&2
  exit 1
}

log() { echo "packaging: $*" >&2; }

# go_line <go.mod>: the go line of go.mod, for example 1.26.5.
go_line() { awk '$1 == "go" { print $2; exit }' "$1"; }

# version_ge <a> <b>: is the Go version a at least b? (1.26.8 >= 1.26.5)
version_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n 1)" = "$2" ]; }

# go_meets <need>: does the go on PATH meet the go line <need>?
go_meets() {
  command -v go >/dev/null || return 1
  local have
  have=$(go env GOVERSION | sed 's/^go//')
  version_ge "$have" "$1"
}

# go_dev <need>: put the Go release of packaging/go.dev into /opt/go and on
# PATH, after a check of its SHA-256. The Go of a distribution that is older
# than go.mod needs it.
go_dev() {
  local need=$1 version sum arch file
  # shellcheck disable=SC1091 # the file of the repository, mounted at /packaging
  version=$(sed -n 's/^version=//p' /packaging/go.dev)
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64) arch=arm64 ;;
    *) die "no Go release for $(uname -m)" ;;
  esac
  sum=$(sed -n "s/^sha256_$arch=//p" /packaging/go.dev)
  version_ge "${version#go}" "$need" || die "go.mod needs Go $need, but packaging/go.dev has $version. Take a newer Go release there."
  file=/tmp/$version.linux-$arch.tar.gz
  if [ ! -f "$file" ]; then
    curl -fsSL --retry 3 -o "$file" "https://dl.google.com/go/$version.linux-$arch.tar.gz"
  fi
  echo "$sum  $file" | sha256sum -c --quiet - || die "the SHA-256 of $file is not the one of packaging/go.dev"
  rm -rf /opt/go
  tar -C /opt -xzf "$file"
  export PATH=/opt/go/bin:$PATH
  log "Go $(go env GOVERSION) from go.dev"
}

# system: the name and the version of the system, for example Debian 13.
system() {
  # shellcheck disable=SC1091
  . /etc/os-release
  echo "${NAME% Linux} ${VERSION_ID:-}" | sed 's/ GNU\/Linux//'
}
