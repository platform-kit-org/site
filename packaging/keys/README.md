# The public project key

`platform-kit.asc` is the public OpenPGP key of platform-kit: the primary key
with the release subkey and the package subkey. The owner of the key adds it
here. The workflow `packages` reads it:

- `packaging/verify.sh` checks the signature of `checksums.txt` of a release
  with it.
- `packaging/test-files.sh` checks `SHA256SUMS.asc` with it.
- The site serves it as `/packages/platform-kit.asc`.

The secret subkeys are not in this repository. The package subkey is the
secret `PK_PACKAGES_SIGNING_KEY` of the environment `github-pages`.
