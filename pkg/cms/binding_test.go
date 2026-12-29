package cms_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/cms/pkg/presets/site"
	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/entity"
)

func TestMountedCMSGuardsAndIndexedRoutes(t *testing.T) {
	svc, _, admin := setupCMS(t, site.EntityModel(), nil)
	ctx := context.Background()
	if err := svc.MountModule(ctx, admin, "ds_cms", "cms"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRecord(ctx, admin, "ds_cms", "pages", "x", map[string]any{"slug": "/x", "locale": "en", "title": "X", "status": cms.StatusPublished}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("direct publish: %v", err)
	}
	page, err := svc.CreateRecord(ctx, admin, "ds_cms", "pages", "p", map[string]any{"slug": "Home", "locale": "en", "title": "Home"})
	if err != nil || page.Data["status"] != cms.StatusDraft {
		t.Fatalf("draft default: %+v %v", page, err)
	}
	if _, err := svc.PatchRecord(ctx, admin, "ds_cms", "pages", "p", map[string]any{"status": cms.StatusPublished}, page.Version); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("status patch: %v", err)
	}
	out, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.publish", json.RawMessage(`{"recordId":"p"}`))
	if err != nil {
		t.Fatal(err)
	}
	pub := out.(domain.Record)
	if _, err := svc.PatchRecord(ctx, admin, "ds_cms", "pages", "p", map[string]any{"slug": "/y"}, pub.Version); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("published slug patch: %v", err)
	}
	revs, _ := svc.ListRecords(ctx, admin, "ds_cms", "revisions")
	if _, err := svc.DeleteRecord(ctx, admin, "ds_cms", "revisions", revs[0].ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("revision delete: %v", err)
	}
	res, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"/home"}`))
	if err != nil || res.(cms.RouteResolution).StatusCode != 200 {
		t.Fatalf("resolve: %+v %v", res, err)
	}
	if _, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.slug.rename", json.RawMessage(`{"recordId":"p","newSlug":"/start"}`)); err != nil {
		t.Fatal(err)
	}
	res, _ = svc.ExecuteAction(ctx, admin, "ds_cms", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"/home"}`))
	if res.(cms.RouteResolution).StatusCode != 301 {
		t.Fatalf("redirect: %+v", res)
	}
	_, _ = svc.CreateRecord(ctx, admin, "ds_cms", "navigation", "n", map[string]any{"locale": "en", "label": "L", "href": "/", "order": 1})
	tree, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.tree.build", json.RawMessage(`{"locale":"en"}`))
	if err != nil || len(tree.(map[string]any)["tree"].([]cms.NavNode)) != 1 {
		t.Fatalf("tree: %+v %v", tree, err)
	}
	job, ok, _ := svc.Jobs().Dequeue(ctx)
	if !ok || job.IdempotencyKey != "cms.content.published:p:2" {
		t.Fatalf("event: %+v", job)
	}
}

func TestProfileCompatibilityErrors(t *testing.T) {
	mod, _ := cms.NewModule(nil)
	model, _, _ := entity.NewGate().ParseAndValidate(site.EntityModel())
	model.Collections[0].Fields[2].PII = true
	model.Collections[1].Fields = model.Collections[1].Fields[1:]
	_, err := mod.Bind(model)
	if err == nil || !strings.Contains(err.Error(), "pageId") || !strings.Contains(err.Error(), "must be marked pii") {
		t.Fatalf("got %v", err)
	}
}
