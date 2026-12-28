# ADR-0002: Content Lifecycle, Deterministic Routing & Media Contracts

- **Status:** Accepted
- **Date:** 2026-12-28
- **Repository:** `fastygo/cms`

## Context

Sites and multi-site hubs require predictable publishing semantics, safe concurrent edits, broken-link prevention, and portable media references across offline/online environments.

## Decision

### 1. Publishing State Machine & Revisions

- Every publishable content entry follows a strict, validated state machine:
  `draft -> in_review -> scheduled -> published -> archived` (with explicit `unpublish` back to `draft`).
- Invalid transitions fail closed with typed domain errors.
- Every state change or content update increments an optimistic concurrency `version` and records an immutable `Revision` snapshot for audit and rollback.

### 2. Deterministic Routing (`SiteGraphV1`) & Redirects

- Route resolution maps `SiteGraphV1` templates (`static`, `collection-list`, `collection-detail`) against published entries in deterministic sorted order (aligned with `buildytech/server`).
- Slugs are normalized and unique per `(dataset_id, collection, locale)`.
- Changing a published entry's slug automatically registers a `301` redirect rule and rejects redirect loops fail-closed.

### 3. Content-Addressed Media References

- Media assets are referenced by immutable `sha256` digest (`MediaRef { digest, mime, sizeBytes, width, height, altByLocale }`) backed by `fastygo/server`'s `MediaStore` port.
- Content snapshots carry `MediaRef` metadata cleanly across SQLite/PostgreSQL and multi-site sync without coupling to absolute filesystem paths or a single S3 vendor.

### 4. Multi-Site Publishing via `Dataset`

- One `fastygo/cms` instance can serve a single embedded site (one default dataset) or centrally manage dozens of sites (one `Dataset` per site) and push/export deterministic `Snapshot` bundles to site runtimes.

## Consequences

- Sites exported from `buildytech/server` and sites managed by `fastygo/cms` share identical `Entity v3` + `SiteGraphV1` + `sha256` media semantics.
