# The package of pk-lab for Fedora. pk-site package writes the values between
# @ signs from release.json and the source archive of the release: the
# version, the commit, the Go modules of vendor/, their licenses and the
# relations of packaging.yaml.

%global number 0.1.2
%global commit b3297870a905392100c23737672820dce071c0e8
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
Version:        0.1.2
Release:        1%{?dist}
Summary:        Virtual site with simulated BMCs and QEMU machines
# The licenses of pk-lab and of each Go module in vendor/.
License:        Apache-2.0 AND BSD-3-Clause AND MIT
URL:            https://lab.platform-kit.org/
Source0:        https://github.com/platform-kit-org/lab/releases/download/v%{number}/pk-lab_0.1.2_source.tar.gz
ExclusiveArch:  x86_64 aarch64

%if %{without godev}
BuildRequires:  golang >= 1.26.5
%endif
Provides:       bundled(golang(example.com/a)) = 1.2.0
Provides:       bundled(golang(example.com/b)) = 0.0.0~20260101000000~abcdef123456
Provides:       bundled(golang(example.com/c)) = 2.0.1
Recommends: qemu-img
Recommends: iproute
Recommends: iptables
Recommends: sudo
Recommends: curl >= 7.86
Recommends: yq
%ifarch x86_64
Recommends: qemu-system-x86-core >= 2:6.2
Recommends: edk2-ovmf
%endif
%ifarch aarch64
Recommends: qemu-system-aarch64-core >= 2:6.2
Recommends: edk2-aarch64
%endif

%description
pk-lab makes a small rack on one Linux workstation from one file: a network,
a kind cluster if you need one, and UEFI virtual machines under QEMU. Each
machine has a simulated BMC that speaks Redfish, so a component that installs
machines through their BMCs does the same work as at a real site.

pk-lab doctor checks the workstation and names the fix for each missing part,
for example Docker Engine and kind, which are not packages of the
distribution.

%prep
%autosetup -n pk-lab-0.1.2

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
install -Dpm 0644 LICENSE %{buildroot}%{_licensedir}/%{name}/LICENSE
install -Dpm 0644 vendor/example.com/a/LICENSE %{buildroot}%{_licensedir}/%{name}/vendor/example.com/a/LICENSE
install -d %{buildroot}%{_licensedir}/%{name}/vendor/example.com/b
ln -sr %{buildroot}%{_licensedir}/%{name}/vendor/example.com/a/LICENSE %{buildroot}%{_licensedir}/%{name}/vendor/example.com/b/LICENSE
install -Dpm 0644 vendor/example.com/c/LICENSE.md %{buildroot}%{_licensedir}/%{name}/vendor/example.com/c/LICENSE.md
install -Dpm 0644 vendor/example.com/b/NOTICE %{buildroot}%{_licensedir}/%{name}/vendor/example.com/b/NOTICE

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
* Wed Jan 20 2027 platform-kit <packages@example.org> - 0.1.2-1
- Release v0.1.2: The lab file needs a name for each network.
  Notes: https://platform-kit.org/releases/pk-lab/v0.1.2/

* Tue Jan 05 2027 platform-kit <packages@example.org> - 0.1.1-1
- Release v0.1.1: A fix for the start of a machine with two disks.
  Notes: https://platform-kit.org/releases/pk-lab/v0.1.1/

* Thu Dec 17 2026 platform-kit <packages@example.org> - 0.1.0-1
- Release v0.1.0: A rack on your workstation: a network, UEFI machines and
  simulated BMCs, from one file.
  Notes: https://platform-kit.org/releases/pk-lab/v0.1.0/

* Tue Dec 15 2026 platform-kit <packages@example.org> - 0.1.0~rc.1-1
- Release v0.1.0-rc.1: A rehearsal of v0.1.0.
  Notes: https://platform-kit.org/releases/pk-lab/v0.1.0-rc.1/
