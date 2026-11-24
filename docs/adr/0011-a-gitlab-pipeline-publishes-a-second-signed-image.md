---
status: accepted, amends ADR 0006, amended 2026-11-24
---

# A GitLab pipeline publishes a second, signed copy of each release image

Decided on 2026-11-23, so that a release and the proof of where its image came from do not depend on one host.

The repository has a public mirror at `gitlab.com/otherlodehq/otherlode-collector`, which carries `master` and the `vX.Y.Z` tags. `scripts/release.sh` pushes the branch and the tag to GitHub in one atomic push, then pushes them to the mirror in a second one. The GitHub workflow stays as ADR 0006 sets out. The mirror's `.gitlab-ci.yml` runs on the same tag and does the same work on its own:

- It refuses a tag that differs from `version.go`, names a SNAPSHOT, sits on a commit that is not on `master` or has no changelog section.
- It runs the checks CI runs.
- It pushes an image for `linux/amd64` and `linux/arm64` to `registry.gitlab.com/otherlodehq/otherlode-collector`, tagged `X.Y.Z`, `X.Y` and `latest`, with the same rule for an `X` tag.
- It signs the image's index digest with `cosign`, keyless, from the job's own OIDC token. The certificate names `.gitlab-ci.yml` at `refs/tags/vX.Y.Z` as the signer. The job then verifies its own signature against that identity.

`docs/site/deploy.md` names both images and shows how to check each one: `gh attestation verify` for GHCR, `cosign verify` with the GitLab certificate identity for GitLab. Each host builds its own image, so the two digests differ, and each carries its own proof.

The signature covers the index, and the index lists BuildKit's provenance and SBOM, so a verified signature vouches for them too. A `cosign attest` statement would repeat facts the certificate already carries, so the pipeline signs and does not attest.

GitLab's free tier has no protected environments, so nothing stops a pipeline on another ref from minting a token or pushing to the registry. That is the same position ADR 0006 records for the GitHub workflow, and the same answer holds: the certificate identity pins the ref, so a check pinned to `refs/tags/vX.Y.Z` fails for an image from any other ref. Only maintainers may create a `v*` tag in the mirror, since the tags are protected.

A tag that starts with `rehearsal-` runs the same pipeline without the guard. It pushes to `registry.gitlab.com/otherlodehq/otherlode-collector/rehearsal`, never to a release tag, and signs that image under the rehearsal tag's identity. A rehearsal proves the GitLab path works without cutting a release.

## Considered options

- **Sign an image built on a laptop.** Rejected: the certificate would name a person, which proves who signed the image and not what built it.
- **A second registry such as Docker Hub, pushed from the GitHub workflow.** Rejected: it needs a long-lived token as a secret, which ADR 0006 already refused, and it still depends on GitHub's runners.
- **GitLab's `Cosign.gitlab-ci.yml` template.** Rejected: it hides the cosign version, and every other tool the release uses is pinned.
- **A GitLab release object with the changelog.** Deferred: the image is what a customer runs, and the tag and `CHANGELOG.md` already carry the notes.

## Consequences

- A release runs on two hosts. A tag that one host did not build is built there later by running that host's pipeline on the same tag.
- The pipeline downloads cosign from the Sigstore project's releases and checks it against a pinned SHA-256.
- The mirror's builds use GitLab's free compute minutes, 400 a month.
- The docs job that opens a pull request on otherlode.dev runs only on GitHub.

## Amended on 2026-11-24: GitHub builds a tag later by hand

While GitHub's flag on the org stops Actions, a tag push starts no GitHub run. `release.yml` also runs by hand on a `vX.Y.Z` tag. It refuses any other ref, and a tag that already has a published GitHub release, since a second run would move `latest` and `X.Y` to its build. Tags caught up this way run oldest first, for the same reason. The run's workflow ref is the tag, so the attestation names the same identity as a run the tag push started. The deploy page leads with the GitLab image and says the GitHub image of a release can appear later.
