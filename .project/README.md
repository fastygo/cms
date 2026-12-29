# .project — fastygo/cms

Architecture Decision Records (ADRs) and Service Level Objectives (SLOs) for `fastygo/cms`: the headless, UI-agnostic CMS domain pack built on `fastygo/server` and Entity v3 (`smarty-cab/entity`).

## Index

- [ADR-0001: Headless CMS Domain Core & Composition](./ADR-0001-headless-cms-domain-core.md)
- [ADR-0002: Content Lifecycle, Deterministic Routing & Media Contracts](./ADR-0002-content-lifecycle-routing-and-media.md)
- [ADR-0003: Schema-Agnostic ContentProfile and Optional Site Preset](./ADR-0003-content-profile-and-presets.md)
- [ADR-0004: Full Content Rollback](./ADR-0004-full-rollback.md)
- [ADR-0005: Mounted Profiles, Guards, and Indexes](./ADR-0005-mount-guards-and-indexes.md)
- [ADR-0006: Reusing Redirected Slugs](./ADR-0006-slug-reuse.md)
- [ADR-0007: Required Transactions](./ADR-0007-required-transactions.md)
- [ADR-0008: Public Path Ownership](./ADR-0008-public-path-ownership.md)
- [SLO: Service Level Objectives & Verification Gates](./SLO.md)

## Non-Goals

- No UI, admin panel HTML, templates, CSS, or frontend JavaScript.
- No standalone HTTP/MCP/DB framework duplication — all server plumbing comes from `fastygo/server`.
