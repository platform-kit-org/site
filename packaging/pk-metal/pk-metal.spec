# The package of pk-metal for Fedora. pk-site package writes the values between
# @ signs from release.json and the source archive of the release: the
# version, the Go modules of vendor/, their licenses and the
# relations of packaging.yaml.

%global number @NUMBER@
# The program has no debug information (-s -w), like the program of the
# release.
%global debug_package %{nil}
# Build with --with godev when the Go of Fedora is older than the go line of
# go.mod: packaging/rpm.sh then puts the Go release of go.dev on PATH.
%bcond godev 0

%{!?bash_completions_dir: %global bash_completions_dir %{_datadir}/bash-completion/completions}
%{!?zsh_completions_dir: %global zsh_completions_dir %{_datadir}/zsh/site-functions}
%{!?fish_completions_dir: %global fish_completions_dir %{_datadir}/fish/vendor_completions.d}

Name:           pk-metal
Version:        @UPSTREAM@
Release:        1%{?dist}
Summary:        Bare-metal machines through their BMCs, with a Kubernetes operator
# The licenses of pk-metal and of each Go module in vendor/.
License:        @LICENSE@
URL:            https://metal.platform-kit.org/
Source0:        https://github.com/@REPOSITORY@/releases/download/v%{number}/@SOURCE@
ExclusiveArch:  x86_64 aarch64

%if %{without godev}
BuildRequires:  golang >= @GO@
%endif
@PROVIDES@
@RELATIONS@

%description
pk-metal is the program of the pk-metal operator, which installs Talos Linux on
bare-metal servers through their BMCs (Redfish and virtual media). A person
approves each change before the operator does it.

The program reads the state of the machines, approves and holds changes,
starts a cluster from its first machine, and talks to a BMC directly. It reads
the client configuration of Kubernetes and needs no other package.

%prep
%autosetup -n @TOP@

%build
export CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off GOFLAGS="-mod=vendor -trimpath -buildvcs=false"
export GOCACHE=$PWD/_build/cache GOPATH=$PWD/_build/gopath
go build -buildmode=pie -ldflags "-s -w -X main.version=v%{number}" -o _build/pk-metal ./cmd/pk-metal
# The program writes its man pages and its completions, so a new command gets
# both with no change here.
mkdir -p _build/man _build/completions
./_build/pk-metal __man _build/man >/dev/null
./_build/pk-metal completion bash >_build/completions/pk-metal.bash
./_build/pk-metal completion zsh >_build/completions/_pk-metal
./_build/pk-metal completion fish >_build/completions/pk-metal.fish

%install
install -Dpm 0755 _build/pk-metal %{buildroot}%{_bindir}/pk-metal
install -d %{buildroot}%{_mandir}/man1
install -pm 0644 _build/man/*.1 %{buildroot}%{_mandir}/man1/
install -Dpm 0644 _build/completions/pk-metal.bash %{buildroot}%{bash_completions_dir}/pk-metal
install -Dpm 0644 _build/completions/_pk-metal %{buildroot}%{zsh_completions_dir}/_pk-metal
install -Dpm 0644 _build/completions/pk-metal.fish %{buildroot}%{fish_completions_dir}/pk-metal.fish
# The license files and the NOTICE files of pk-metal and of the Go modules.
@LICENSEINSTALL@

# The tests of the release ran in its CI. Some of them need a Kubernetes API
# server and the BMC simulator, which are not build dependencies.
%check
./_build/pk-metal version

%files
%license %{_licensedir}/%{name}
%doc README.md
%{_bindir}/pk-metal
%{_mandir}/man1/pk-metal*.1*
%{bash_completions_dir}/pk-metal
%{zsh_completions_dir}/_pk-metal
%{fish_completions_dir}/pk-metal.fish

%changelog
@CHANGELOG@
