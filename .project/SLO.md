# SLO: fastygo/cms

Service Level Objectives, measurable SLIs, and verification gates for `fastygo/cms`.

## 1. Latency Objectives (In-Process / Single-Node SQLite)

| Operation | SLI | Target (p95) | Target (p99) |
| --- | --- | --- | --- |
| Published entry lookup by `(dataset, locale, slug)` | Service execution time | <= 8 ms | <= 20 ms |
| Collection listing with taxonomy filter (<= 100 items) | Service execution time | <= 20 ms | <= 50 ms |
| Entry draft save + revision append | Validation + commit time | <= 25 ms | <= 60 ms |
| Publish / unpublish state transition | Validation + commit time | <= 20 ms | <= 50 ms |
| `SiteGraphV1` route resolution (1,000 entries) | Deterministic resolve time | <= 40 ms | <= 100 ms |

## 2. Correctness & Data Integrity Objectives

- **State Machine Soundness:** 100% of illegal lifecycle transitions are rejected before persistence.
- **Optimistic Concurrency:** 100% of stale `version` writes fail with typed conflict error (`ErrVersionConflict`); 0 silent overwrites.
- **Slug & Redirect Integrity:** 0 duplicate active slugs per `(dataset_id, collection, locale)` and 0 redirect cycles permitted.
- **Deterministic Route Output:** Repeated `ResolveRoutes` calls over identical dataset state produce byte-identical route tables.
- **Draft Isolation:** 0 `draft`, `in_review`, or `archived` entries leak into public read queries (`cms.content.read` public scope).

## 3. Portability & Multi-Site Objectives

- **Snapshot Round-Trip:** 100% of entries, taxonomies, redirects, and `MediaRef` records survive `Snapshot` export -> validate -> import with zero data loss.
- **Dataset Isolation:** 0 cross-dataset reads or slug collisions across tenants in multi-site hub mode.

## 4. TDD & Push-Gate Quality Objectives

Every commit to `main` MUST pass `scripts/push-gate.sh`:
1. `go test -race ./...` — 100% green, including state-machine matrix, concurrency conflict, and multi-locale fallback tests.
2. `go vet ./...` — 0 warnings.
3. Entity v3 CMS blueprint validation against `smarty-cab/entity` v3 schema — 100% pass.
4. Coverage target: >= 85% line coverage on domain services and value objects.
5. English-only check: 0 non-English source code, comments, or docs.
