---
status: accepted, amends ADR 0004
---

# The Go module path is on our own domain

Decided on 2026-11-24, after GitHub flagged the `otherlodehq` org as spam and signed-out visitors could no longer see its repositories.

The Go module path is `go.otherlode.dev/collector`. A request for that path, or for any package under it, with `?go-get=1` gets a `go-import` meta tag that names the git repository holding the code. The site repo serves it from a Worker of its own on `go.otherlode.dev` (otherlode.dev ADR 0003). The tag names the GitLab mirror, `https://gitlab.com/otherlodehq/otherlode-collector.git`, because GitHub does not serve the repository to signed-out clients while the flag stands, and the Go module proxy and checksum database fetch as signed-out clients.

The path names the collector, not an agent or a language, so an agent in another language never changes it. The `go.` subdomain keeps every Go import path apart from the site's pages, so a later Go module takes a path there and no page can claim it.

`0.1.0` stays published under `github.com/otherlodehq/otherlode-collector`. The first release under the new path is `0.1.1`.

## Considered options

- **Keep `github.com/otherlodehq/otherlode-collector`.** Rejected: the path depends on one host, and while GitHub hides the repository no new version can be fetched under it. The module proxy keeps only the versions it already fetched.
- **`otherlode.dev/collector`, served by the site's Worker.** Rejected: each Go module would claim a top-level site path, and that path could never become a page.
- **Point the tag at GitHub.** Rejected while the flag stands, for the reason above. The tag can name another host later without changing the path.

## Consequences

- A version can be fetched only once its commit or tag is on the GitLab mirror. `scripts/release.sh` pushes each release tag there. A commit that another module pins by pseudo-version must be pushed to the mirror by hand first.
- The server imports `ingest` and `metrics` from the new path once it takes a commit after this change.
- If `go.otherlode.dev` stops serving the tag, versions the module proxy already holds still resolve. New versions do not.
