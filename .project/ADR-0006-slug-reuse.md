# ADR-0006: Reusing Redirected Slugs

- **Status:** Accepted
- **Date:** 2026-12-29
- **Repository:** `fastygo/cms`

## Context

Publishing a page at a slug that still had a 301 redirect left the old redirect in place, so the new page was unreachable.

## Decision

- Publishing, rolling back to a published revision, and renaming a published page delete redirects that start at that locale and slug in the same transaction.
- The redirect loop check on rename still runs first.

## Consequences

- A published page owns its slug; drafts leave existing redirects untouched.
