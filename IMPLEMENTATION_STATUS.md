# Implementation Status - fastygo/cms

## Implemented
- Schema-agnostic `ContentProfile` over Entity v3 (`pkg/cms`) plus optional `pkg/presets/site`.
- Lifecycle transitions (`publish`, `unpublish`, `transition`, `rollback`) wrapped in `CoreService.Atomic` so status updates, revision records, and outbox jobs commit or roll back atomically.
- Normalized `(locale, slug)` uniqueness enforcement across published content records on publish, rollback, and slug rename (`domain.ErrDuplicate`).
- Atomic `slug.rename`; renaming the owner of a published path creates a 301 redirect with redirect cycle detection (`ErrRedirectLoop`).
- Deterministic `routes.resolve` and `tree.build` actions and MCP tools.
- Full rollback of every content field through `RevisionSnapshotField`.
- Schema compatibility checks, write guards for status and revisions, and indexed route and navigation lookups when mounted with `CoreService.MountModule`.
- GitHub Actions workflow that runs the push gate on every push to `main`.
- Publishing at a previously redirected slug removes the stale redirect in the same transaction.
- Multi-step actions fail closed with `ErrTransactionRequired` when the store has no transaction support.
- Public path ownership is decided in one place: drafts never change routing and a live page wins over a redirect.

## Planned / Not Yet Implemented
- Background scheduler worker for automatic promotion of `scheduled` records.
- Repository secret `FASTYGO_CI_TOKEN` so CI can fetch the private `fastygo/server` module.
