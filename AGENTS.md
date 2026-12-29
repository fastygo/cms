# AGENTS.md - fastygo/cms

## Purpose
`fastygo/cms` is the headless CMS domain pack (`ports.Module`) for `fastygo/server`. It contains zero UI and zero hardcoded collection names; every collection and field is configured through `ContentProfile` (with optional presets such as `pkg/presets/site`).

## Repository Rules
- English-only for code, docs, tests, and commits (enforced by `scripts/push-gate.sh`).
- Push directly to `main` (no feature branches, no pull requests).
- Always run `bash scripts/push-gate.sh` before pushing.
- Never hardcode domain collection names or UI templates inside `pkg/cms`.

## Architecture
- `pkg/cms`: `Module` implementing `ports.Module`, lifecycle state machine (`draft -> in_review -> scheduled -> published -> archived`), atomic revisions, slug rename with 301 redirect loop guard, route resolution, and nav tree builder.
  - `module.go` wiring, `lifecycle.go` status transitions and rollback, `ownership.go` public path ownership, `redirects.go` slug rename and redirects, `routing.go` route resolution and navigation.
- `pkg/presets/site`: optional classic website Entity v3 schema and `ContentProfile`.
- Read `.project/ADR-*.md` and `.project/SLO.md` for full contracts.

## Shared Documentation
- [Architecture map](https://github.com/fastygo/server/blob/main/docs/architecture.md)
- [Capability matrix](https://github.com/fastygo/server/blob/main/docs/capabilities.md)
- Hosts must call `mount.MountModules` for each dataset at startup to enable write guards and indexes, then verify with `mount.CheckMounts`.
- CI runs `scripts/push-gate.sh` and needs the `FASTYGO_CI_TOKEN` secret to fetch `fastygo/server`.
- Multi-step actions must run in `CoreService.Atomic`.
