# fastygo/cms

Headless, UI-agnostic CMS domain pack (`ports.Module`) built on [`fastygo/server`](https://github.com/fastygo/server) and Entity v3 (`urn:smarty-cab:entity:3`).

Zero UI. Provides canonical CMS collections (`pages`, `revisions`, `redirects`, `navigation`, `media_refs`), strict publishing state machine, immutable revision rollback, deterministic route/redirect resolution with loop protection, hierarchical navigation trees, and MCP tools.

## Architecture & SLOs

See [`.project/README.md`](./.project/README.md).

## Verification

```bash
bash scripts/push-gate.sh
```
