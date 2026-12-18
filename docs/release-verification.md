# Verifying a release

GoReleaser publishes the compiled archives together with `checksums.txt`. For
releases produced by the attestation-enabled workflow, download the archive for
your platform, the checksum manifest and `checksums.txt.sigstore.json`.

Verify the manifest against the expected GitHub repository and release tag:

```sh
gh attestation verify checksums.txt --bundle checksums.txt.sigstore.json \
  --repo sofia-ctx/sofia --source-ref refs/tags/vX.Y.Z
```

Replace `vX.Y.Z` with the expected version. Compare the SHA-256 digest of the
downloaded archive with its entry in the authenticated checksum manifest before
extracting it. GitHub's attestation binds the checksum manifest to the release
workflow identity and source ref.

See the [contribution guide](../CONTRIBUTING.md#build-test-verify) for verifying
changes from a source checkout.
