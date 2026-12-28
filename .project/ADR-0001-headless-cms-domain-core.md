# ADR-0001: Headless CMS Domain Core & Composition

- **Status:** Accepted
- **Date:** 2026-12-28
- **Repository:** `fastygo/cms`

## Context

Content management is needed across multiple topologies: embedded inside an SSR site starter (`fastygo/laravel-starter`), driving a Svelte SPA, powering a Go admin panel, or acting as a central multi-site publishing hub. Coupling CMS business logic to a specific UI or duplicating server infrastructure creates fragmentation.

## Decision

`fastygo/cms` is a **pure Go domain module (zero UI)** that registers onto `fastygo/server` as a composable domain pack.

### 1. Responsibilities Owned by `fastygo/cms`

- Declarative CMS `Entity v3` blueprint packs (content types, entries, taxonomies, navigation menus, redirects, media references).
- Publishing workflow state machine, revision history, and scheduled publication rules.
- Deterministic route resolution (`SiteGraphV1`) and canonical slug/redirect management.
- Multi-locale content variant data structures (`en`, `ru`, etc. stored as domain data).
- Domain-specific `Capability` definitions (`cms.content.read`, `cms.content.write`, `cms.content.publish`, `cms.media.write`, `cms.schema.manage`).
- Implements `fastygo/server`'s `ports.Module` interface to register non-CRUD actions (`cms.publish`, `cms.unpublish`, `cms.rollback`, `cms.routes.resolve`), custom MCP tools, and scheduled-publish jobs on `fastygo/server`'s `JobQueue` port.

### 2. Responsibilities Delegated to `fastygo/server`

- Entity v3 `Gate`, `FingerprintV3`, SQLite/PostgreSQL persistence, `Dataset` isolation, versioned `Snapshot` export/import, HTTP REST routing, `/mcp` transport, and auth middleware.

### 3. Engineering Principles (DRY, KISS, SOLID, TDD, OOP)

- **DRY:** Zero re-implementation of CRUD, schema validation, or MCP serialization; CMS services compose `fastygo/server` ports.
- **KISS:** Content types are data (Entity v3 collections), not generated Go structs per site.
- **SOLID:** Explicit domain ports (`RevisionStore`, `SlugResolver`, `MediaCatalog`, `PublishHook`) injected into cohesive services (`ContentService`, `PublishService`, `RouteService`).
- **OOP in Go:** Immutable value objects (`Slug`, `LocaleCode`, `PublishState`, `MediaDigest`) enforcing invariants via constructors and `Validate()`.
- **TDD:** Every state transition, slug collision rule, redirect chain check, and multi-locale fallback is driven by table-driven unit tests and `fastygo/server` integration tests.

### 4. Language & Repository Hygiene

- English-only codebase, docs, and commits. Direct commits to `main` (no branches, no PRs).

## Consequences

- Any SSR starter, Svelte SPA, or Go CMS admin attaches to `fastygo/cms` through one stable Go/HTTP/MCP contract without touching domain logic.
