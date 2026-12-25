---
name: copy-style
description: "What customer-facing copy must not say, and where each kind lives: web UI strings, customer docs, otherlode.dev pages and emails. Use when writing or reviewing any of it. The unslop skill applies too."
---

# Copy style

`unslop` applies to all of this. These are the limits on top of it.

**All customer copy**

- No claim that isn't true of the shipped product today. Check it against the code.
- No American spelling in prose. Identifiers keep their own, such as `never-initialized`.
- No second name for a thing the product or `CONTEXT.md` already names.

**Docs** (`docs/site/` in each repo; `src/content/docs/start/` in otherlode.dev)

- No layout, and nothing the screen already shows.
- No design history, reasons for a decision or status of work.
- No account of another component, unless the reader can't use this one without it. Link to its page.
- No link to a private repo.
- No renamed page. The file name is its URL.
- No `<script>`, `<style>` or `style=`; the site build fails on them.
- No edit to `agent/`, `collector/`, `go/`, `cli/` or `server/` under otherlode.dev, except to fix a release's copy that is wrong about that release. The next sync replaces the rest.

**Web UI** (`otherlode-server/web/src`)

- No string that explains how the product works. The docs do that. A finding page's one-line definition, a status tooltip and a setting's second line may each say one fact.
- No caution, banner or advice on how to fix something. Link the docs page.
- No "Please", "Oops" or "Something went wrong". Say what failed.
- No label the browser makes up. It shows the names the server sends, joined with fixed words.

**Marketing** (otherlode.dev pages, emails)

- Never "safe to remove" or "safe to delete". The product says what it saw.
- Never that it finds vulnerabilities, or that a CVE in an unloaded library can't be exploited.
- No count of CVEs removed or hours saved until a customer has measured one.
- No price until `STATUS.md` in otherlode-server stops calling the figures starting figures.
- No planned feature, invented number, customer or testimonial.
- No style pass over `src/pages/privacy.md`. Every sentence there is a commitment.
