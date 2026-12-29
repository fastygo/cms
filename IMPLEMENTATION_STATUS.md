# Implementation Status - fastygo/cms

## Implemented
- Schema-agnostic `ContentProfile` over Entity v3 (`pkg/cms`) plus optional `pkg/presets/site`.
- Lifecycle transitions (`publish`, `unpublish`, `transition`, `rollback`) wrapped in `CoreService.WithinTx` so status updates, revision records, and outbox jobs commit or roll back atomically.
- Normalized `(locale, slug)` uniqueness enforcement across published content records on publish, rollback, and slug rename (`domain.ErrDuplicate`).
- Atomic `slug.rename` with 301 redirect creation and redirect cycle detection (`ErrRedirectLoop`).
- Deterministic `routes.resolve` and `tree.build` actions and MCP tools.

## Planned / Not Yet Implemented
- Indexed database-level route lookup (currently scans dataset records per collection).
- Background scheduler worker for automatic promotion of `scheduled` records.
- Full custom field projection in revision rollback beyond profile core fields.
