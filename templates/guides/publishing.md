---
page_title: "Publishing the LinkedIn Provider"
description: |-
  Release and publish signed Terraform provider artifacts.
---

# Publishing

The release pipeline mirrors `terraform-provider-comfyui`.

## One-time setup

1. Create a public GitHub repository named `terraform-provider-linkedin`.
2. Generate a GPG signing key and add its public key to the Terraform Registry.
3. Add the armored private key as the `GPG_PRIVATE_KEY` repository secret.
4. Add its passphrase as the `PASSPHRASE` repository secret.
5. Register `StevenBuglione/linkedin` in the Terraform Registry.

## Release

1. Update `CHANGELOG.md`.
2. Run `make release-preflight VERSION=v0.1.0` from a clean worktree.
3. Create and push a semantic version tag.
4. GitHub Actions runs the same verification gates and then GoReleaser.
5. Confirm that the release includes archives, checksums, detached checksum signature, and Registry manifest.

```bash
git tag v0.1.0
git push origin v0.1.0
```

Never publish a token, browser profile, cookies, state file, or generated plan artifact.

