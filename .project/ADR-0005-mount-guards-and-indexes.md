# ADR-0005: Mounted Profiles, Guards, and Indexes

- **Status:** Accepted
- **Date:** 2026-12-29
- **Repository:** `fastygo/cms`

## Context

Generic CRUD could publish content or alter revisions, and route lookup scanned whole collections.

## Decision

- `Module.Bind` validates the `ContentProfile` against the dataset schema.
- Once mounted with `CoreService.MountModule`, status and publication time change only through CMS actions, published slugs and locales change only through `cms.slug.rename` or rollback, and revisions are immutable.
- A unique partial index on normalized `(locale, slug)` of published content backs slug uniqueness and route lookup. Redirects and navigation are indexed too.
- Outbox events carry an idempotency key derived from topic, record, and version.

## Consequences

- Hosts must mount the module on each CMS dataset to get guards and indexes. Unmounted datasets keep the scan-based behavior.
