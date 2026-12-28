# ADR-0003: Schema-Agnostic ContentProfile and Optional Site Preset

- Status: Accepted
- Date: 2026-12-28
- Scope: `pkg/cms`, `pkg/presets/site`

## Context

Hardcoding collection names (`pages`, `revisions`, `redirects`, `navigation`, `media_refs`) and field names (`slug`, `locale`, `pageId`, `fromSlug`) inside `pkg/cms` ties the headless CMS engine to a single site schema and prevents reusing the same publishing, revisioning, redirect, and tree mechanics on custom `Entity v3` schemas (e.g. `articles`, `docs`, `knowledge_base`, `catalog_items`).

## Decision

1. **`pkg/cms` is driven by `ContentProfile`.** Every collection name and field key is configurable:
   - `ContentCollection` (required), plus optional `RevisionsCollection`, `RedirectsCollection`, `NavigationCollection`, `MediaRefsCollection`.
   - Omitting `RevisionsCollection` cleanly disables automatic revision snapshots; omitting `RedirectsCollection` skips redirect lookup and auto-301 creation.
   - All content, revision, redirect, and navigation field names default cleanly when omitted but can be overridden for any custom `Entity v3` model.
2. **The classic site schema (`pages`, `revisions`, `redirects`, `navigation`, `media_refs`) moves to `pkg/presets/site`.**
3. **`NewModule(svc, profiles...)`** uses the provided `ContentProfile` or falls back to `DefaultProfile()` when omitted.

## Consequences

- `pkg/cms` has zero dependency on any preset schema package.
- Any `Entity v3` content model can mount `cms.publish`, `cms.rollback`, `cms.slug.rename`, `cms.routes.resolve`, and `cms.tree.build` purely via configuration.
