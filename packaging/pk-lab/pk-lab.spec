# The package of pk-lab for Fedora. pk-site package writes the values between
# @ signs from release.json and the source archive of the release: the
# version, the commit, the Go modules of vendor/, their licenses and the
# relations of packaging.yaml.

%global number @NUMBER@
%global commit @COMMIT@
# The program has no debug information (-s -w), like the program of the
# release.
%global debug_package %{nil}
# Build with --with godev when the Go of Fedora is older than the go line of
# go.mod: packaging/rpm.sh then puts the Go release of go.dev on PATH.
%bcond godev 0

%{!?bash_completions_dir: %global bash_completions_dir %{_datadir}/bash-completion/completions}
%{!?zsh_completions_dir: %global zsh_completions_dir %{_datadir}/zsh/site-functions}
%{!?fish_completions_dir: %global fish_completions_dir %{_datadir}/fish/vendor_completions.d}

Name:           pk-lab
Version:        @UPSTREAM@
Release:        1%{?dist}
Summary:        Virtual site with simulated BMCs and QEMU machines
# The licenses of pk-lab and of each Go module in vendor/.
License:        @LICENSE@
URL:            https://lab.platform-kit.org/
Source0:        https://github.com/@REPOSITORY@/releases/download/v%{number}/@SOURCE@
ExclusiveArch:  x86_64 aarch64

%if %{without godev}
BuildRequires:  golang >= @GO@
%endif
@PROVIDES@
@RELATIONS@

%description
pk-lab makes a small rack on one Linux workstation from one file: a network,
a kind cluster if you need one, and UEFI virtual machines under QEMU. Each
machine has a simulated BMC that speaks Redfish, so a component that installs
machines through their BMCs does the same work as at a real site.

pk-lab doctor checks the workstation and names the fix for each missing part,
for example Docker Engine and kind, which are not packages of the
distribution.

%prep
%autosetup -n @TOP@

%build
export CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off GOFLAGS="-mod=vendor -trimpath -buildvcs=false"
export GOCACHE=$PWD/_build/cache GOPATH=$PWD/_build/gopath
go build -buildmode=pie -ldflags "-s -w -X main.version=%{number} -X main.commit=%{commit}" -o _build/pk-lab ./cmd/pk-lab
# The program writes its man pages and its completions, so a new command gets
# both with no change here.
mkdir -p _build/man _build/completions
./_build/pk-lab __man _build/man >/dev/null
./_build/pk-lab completion bash >_build/completions/pk-lab.bash
./_build/pk-lab completion zsh >_build/completions/_pk-lab
./_build/pk-lab completion fish >_build/completions/pk-lab.fish

%install
install -Dpm 0755 _build/pk-lab %{buildroot}%{_bindir}/pk-lab
install -d %{buildroot}%{_mandir}/man1
install -pm 0644 _build/man/*.1 %{buildroot}%{_mandir}/man1/
install -Dpm 0644 _build/completions/pk-lab.bash %{buildroot}%{bash_completions_dir}/pk-lab
install -Dpm 0644 _build/completions/_pk-lab %{buildroot}%{zsh_completions_dir}/_pk-lab
install -Dpm 0644 _build/completions/pk-lab.fish %{buildroot}%{fish_completions_dir}/pk-lab.fish
# The license files and the NOTICE files of pk-lab and of the Go modules.
@LICENSEINSTALL@

# The tests of the release ran in its CI. Some of them need tools that are not
# build dependencies (yq).
%check
./_build/pk-lab version

%files
%license %{_licensedir}/%{name}
%doc README.md
%{_bindir}/pk-lab
%{_mandir}/man1/pk-lab*.1*
%{bash_completions_dir}/pk-lab
%{zsh_completions_dir}/_pk-lab
%{fish_completions_dir}/pk-lab.fish

%changelog
@CHANGELOG@
