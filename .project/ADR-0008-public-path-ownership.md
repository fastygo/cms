# ADR-0008: Public Path Ownership

- **Status:** Accepted
- **Date:** 2026-12-29
- **Repository:** `fastygo/cms`

## Context

Renaming a draft that shared a slug with a published page created a 301 redirect, and route resolution checked redirects before pages, so the live URL redirected to the draft.

## Decision

- `pathOwner` in `pkg/cms/ownership.go` is the single decision about which published record owns a locale and slug.
- Only the current owner of a path may create a redirect when it is renamed. Renaming a record in any other status never changes public routing.
- `cms.routes.resolve` returns the live owner first and consults redirects only for unowned paths.
- Publishing, rolling back to a published revision, and renaming a published record claim the target path through the same ownership check.

## Consequences

- Draft changes cannot alter public routing.
- A redirect stored at a path that has a live page is ignored.
