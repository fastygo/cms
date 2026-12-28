# fastygo/cms

Schema-agnostic headless CMS domain module (`ports.Module`) built on top of `fastygo/server`.

## Architecture

- **`pkg/cms`**: schema-agnostic content lifecycle engine driven by `ContentProfile` (`cms.publish`, `cms.unpublish`, `cms.transition`, `cms.rollback`, `cms.slug.rename` with auto-301 and redirect-loop guard, `cms.routes.resolve`, `cms.tree.build`).
- **`pkg/presets/site`**: optional standard site preset (`pages`, `revisions`, `redirects`, `navigation`, `media_refs`).

## Verification

```bash
bash scripts/push-gate.sh
```
