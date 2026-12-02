# The relations of the package for each architecture. pk-site package
# writes this file from packaging.yaml of the release and
# packaging/relations.yaml of the site.
PK_DEPENDS_amd64 := 
PK_RECOMMENDS_amd64 := qemu-system-x86 (>= 1:6.2), qemu-utils, ovmf, iproute2, iptables, sudo, curl (>= 7.86), yq
PK_DEPENDS_arm64 := 
PK_RECOMMENDS_arm64 := qemu-system-arm (>= 1:6.2), qemu-utils, qemu-efi-aarch64, iproute2, iptables, sudo, curl (>= 7.86), yq
