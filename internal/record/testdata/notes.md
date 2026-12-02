The packages of pk-metal v0.2.0 for Debian, Ubuntu and Fedora. The notes of the release: https://platform-kit.org/releases/pk-metal/v0.2.0/

The workflow packages of the site wrote this release on 12 January 2027, 11:30 UTC, from the commit 51b49577a583 of the site. Run: https://github.com/platform-kit-org/site/actions/runs/2/attempts/1

## Source

- pk-metal_0.2.0_source.tar.gz, SHA-256 `b56c116ba55b4e13e3db292e6ad239395a22e3e191d3594e70623e83fc00654e`, from the commit 06685f9a3738 of platform-kit-org/metal.
- Provenance by platform-kit-org/kit/.github/workflows/release.yml@3f2a9c1b8e4d5f60718293a4b5c6d7e8f9012345.
- checksums.txt signed by the release subkey 0F1E2D3C4B5A69788796A5B45C2E0B719A44D3F8.
- gh release verify: the release is immutable, and its attestation is valid.

## Builds

| Format | Version | Image | Go | Check |
| --- | --- | --- | --- | --- |
| deb | 0.2.0-1 | Debian 13 | go1.27.3 (go.dev) | lintian with the profiles debian and ubuntu: no error, no warning. |
| rpm | 0.2.0-1.fc45 | Fedora 45 | go1.27.3 (Fedora) | rpmlint: no error. |

The package subkey 7E3F11AA22BB33CC44DD55EE8D4176A0E2C91B35 signed each RPM and SHA256SUMS.

## Install tests

| System | Architecture | Package | pk-metal version |
| --- | --- | --- | --- |
| Fedora 45 | amd64 | pk-metal-0.2.0-1.fc45 | pk-metal v0.2.0 (06685f9a3738) go1.27.3 linux/amd64 |
| Debian 13 | amd64 | pk-metal 0.2.0-1 | pk-metal v0.2.0 (06685f9a3738) go1.27.3 linux/amd64 |
| Ubuntu 26.04 | amd64 | pk-metal 0.2.0-1 | pk-metal v0.2.0 (06685f9a3738) go1.27.3 linux/amd64 |
| Fedora 45 | arm64 | pk-metal-0.2.0-1.fc45 | pk-metal v0.2.0 (06685f9a3738) go1.27.3 linux/arm64 |
| Debian 13 | arm64 | pk-metal 0.2.0-1 | pk-metal v0.2.0 (06685f9a3738) go1.27.3 linux/arm64 |
| Ubuntu 26.04 | arm64 | pk-metal 0.2.0-1 | pk-metal v0.2.0 (06685f9a3738) go1.27.3 linux/arm64 |

## Files

| File | Size | SHA-256 |
| --- | --- | --- |
| pk-metal_0.2.0-1_amd64.deb | 14200000 | `3a60182056c65995ceaefcef03b8fac6f670cdac965388f15dd87b7f78e16039` |
| pk-metal_0.2.0-1_arm64.deb | 13000000 | `67908a462e0e27e4c5b9ce564b9813c92c7ccd4b67d65dd72c2da0a4dcd42c31` |
| pk-metal-0.2.0-1.fc45.x86_64.rpm | 14400000 | `e20cc6774aa9a6ac19cae77d865ee3de1cc7438d96a5ece5c34c3282e369a3ee` |
| pk-metal-0.2.0-1.fc45.aarch64.rpm | 13100000 | `bd07dd2e9ddc998f82cd53c4c5a4fc2826c99ed6dbba2230be0e93de0708a396` |
| pk-metal_0.2.0-1.dsc | 2000 | `bc3b562a53b20f1b50db05269c2e5c053a2e06eadec407eb84809eef47f37079` |
| pk-metal_0.2.0.orig.tar.gz | 11000000 | `76788223b26a45ce479c7df2e673643c697947ad8ab62fa76e5181629be87ab1` |
| pk-metal_0.2.0-1.debian.tar.xz | 4000 | `5c2e48353ad8440e78cd25dca862b17e41cf5cb000b6715ee515002042ed7a5f` |
| pk-metal-0.2.0-1.fc45.src.rpm | 11000000 | `1483a6785d8008a6bd3d1ba4a46261180bbc95506f94ac738860bc5be7a6e17f` |
| SHA256SUMS | 1000 | `e6351d3766186d2b4d187ee3c1613bf7516a35fd9b3207d9bf72fc7c2576e076` |
| SHA256SUMS.asc | 900 | `f15cd713d1260f5491234c46bdc2aae0a9ff95a23777cac1a556eff63a37c09e` |
| pk-metal_0.2.0_packages.sigstore.json | 9000 | `3ca7e313b2ecfa8faf58ed2c92beb329b6bbf5b1de7fd31c09b67d025e5ec39c` |
