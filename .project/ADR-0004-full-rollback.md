# ADR-0004: Full Content Rollback

- **Status:** Accepted
- **Date:** 2026-12-29
- **Repository:** `fastygo/cms`

## Context

Revisions stored only the profile core fields, so rollback lost custom fields.

## Decision

- `ContentProfile.RevisionSnapshotField` names a `json` field on the revisions collection that stores the complete content record.
- Rollback restores that snapshot and clears fields that did not exist in it. Revisions without a snapshot fall back to the core fields.
- Revision IDs are hashed when needed to stay within 63 characters.

## Consequences

- Custom profiles opt in by setting `RevisionSnapshotField`. The site preset enables it.
- If content has PII fields, the snapshot field must be marked PII as well.
