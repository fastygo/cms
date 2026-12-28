package cms_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/cms/pkg/presets/site"
	"github.com/fastygo/cms/pkg/schema"
	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/service"
	"github.com/fastygo/server/pkg/store/sqlite"
)

func setupCMS(t *testing.T, modelRaw json.RawMessage, profile *cms.ContentProfile) (*service.CoreService, *cms.Module, domain.Principal) {
	t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if _, _, err := schema.ParseAndValidate(modelRaw); err != nil {
		t.Fatalf("schema.ParseAndValidate: %v", err)
	}
	svc := service.NewCoreService(st, st, st, st, st)
	var mod *cms.Module
	if profile != nil {
		mod, err = cms.NewModule(svc, *profile)
	} else {
		mod, err = cms.NewModule(svc)
	}
	if err != nil {
		t.Fatalf("cms.NewModule: %v", err)
	}
	if err := svc.RegisterModule(mod); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}

	admin := domain.NewTokenPrincipal("editor-1", domain.CapSchemaWrite, domain.CapRecordsRead, domain.CapRecordsWrite)
	if _, err := svc.CreateDataset(ctx, admin, domain.Dataset{
		ID:          "ds_cms",
		Name:        "CMS Dataset",
		EntityModel: modelRaw,
	}); err != nil {
		t.Fatalf("CreateDataset: %v", err)
	}
	return svc, mod, admin
}

func TestSitePresetLifecycleRollbackRedirectLoopAndNavTree(t *testing.T) {
	svc, mod, admin := setupCMS(t, site.EntityModel(), nil)
	ctx := context.Background()

	// 1. Create draft page -> route resolve returns 404 until published.
	page, err := svc.CreateRecord(ctx, admin, "ds_cms", site.CollectionPages, "p_about", map[string]any{
		"slug":   "/about",
		"locale": "en",
		"title":  "About v1",
		"body":   "Initial body",
		"status": cms.StatusDraft,
	})
	if err != nil {
		t.Fatalf("create page: %v", err)
	}
	res404, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"/about"}`))
	if err != nil || res404.(cms.RouteResolution).StatusCode != 404 {
		t.Fatalf("expected 404 for draft, got %+v err=%v", res404, err)
	}

	// 2. Publish -> immutable revision recorded + 200 resolve.
	pub, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.publish", json.RawMessage(`{"recordId":"`+page.ID+`"}`))
	if err != nil {
		t.Fatalf("cms.publish: %v", err)
	}
	pubRec := pub.(domain.Record)
	res200, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"/about"}`))
	if err != nil || res200.(cms.RouteResolution).StatusCode != 200 {
		t.Fatalf("expected 200 for published, got %+v err=%v", res200, err)
	}

	// 3. Edit title and rollback to published revision.
	revs, _ := svc.ListRecords(ctx, admin, "ds_cms", site.CollectionRevisions)
	if len(revs) != 1 {
		t.Fatalf("expected 1 revision, got %d", len(revs))
	}
	if _, err := svc.PatchRecord(ctx, admin, "ds_cms", site.CollectionPages, page.ID, map[string]any{"title": "About v2"}, pubRec.Version); err != nil {
		t.Fatalf("patch title: %v", err)
	}
	rolled, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.rollback", json.RawMessage(`{"recordId":"`+page.ID+`","revisionId":"`+revs[0].ID+`"}`))
	if err != nil || rolled.(domain.Record).Data["title"] != "About v1" {
		t.Fatalf("expected rollback to About v1, got %+v err=%v", rolled, err)
	}

	// 4. Slug rename creates 301 redirect and blocks redirect loops fail-closed.
	if _, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.slug.rename", json.RawMessage(`{"recordId":"`+page.ID+`","newSlug":"/company"}`)); err != nil {
		t.Fatalf("slug.rename: %v", err)
	}
	res301, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"/about"}`))
	if err != nil || res301.(cms.RouteResolution).StatusCode != 301 || res301.(cms.RouteResolution).RedirectTo != "/company" {
		t.Fatalf("expected 301 -> /company, got %+v err=%v", res301, err)
	}
	if _, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.slug.rename", json.RawMessage(`{"recordId":"`+page.ID+`","newSlug":"/about"}`)); !errors.Is(err, cms.ErrRedirectLoop) {
		t.Fatalf("expected ErrRedirectLoop, got %v", err)
	}

	// 5. Navigation tree build.
	_, _ = svc.CreateRecord(ctx, admin, "ds_cms", site.CollectionNavigation, "n_root", map[string]any{
		"locale": "en", "label": "Home", "href": "/", "order": 1,
	})
	_, _ = svc.CreateRecord(ctx, admin, "ds_cms", site.CollectionNavigation, "n_child", map[string]any{
		"locale": "en", "label": "Company", "href": "/company", "parentId": "n_root", "order": 1,
	})
	treeRes, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.tree.build", json.RawMessage(`{"locale":"en"}`))
	if err != nil {
		t.Fatalf("tree.build: %v", err)
	}
	nodes := treeRes.(map[string]any)["tree"].([]cms.NavNode)
	if len(nodes) != 1 || len(nodes[0].Children) != 1 {
		t.Fatalf("expected 1 root with 1 child, got %+v", nodes)
	}
	if len(mod.MCPTools()) != 5 {
		t.Fatalf("expected 5 MCP tools, got %d", len(mod.MCPTools()))
	}
}

func TestCustomEntityV3SchemaRunsWithContentProfile(t *testing.T) {
	customModel := json.RawMessage(`{
  "$schema": "urn:smarty-cab:entity:3",
  "version": 3,
  "name": "knowledge-base",
  "collections": [
    {
      "name": "articles",
      "fields": [
        {"name": "path", "type": "string", "required": true},
        {"name": "lang", "type": "string", "required": true},
        {"name": "heading", "type": "string", "required": true},
        {"name": "content", "type": "string"},
        {"name": "state", "type": "string", "required": true},
        {"name": "liveAt", "type": "string"}
      ]
    },
    {
      "name": "snapshots",
      "fields": [
        {"name": "articleId", "type": "string", "required": true},
        {"name": "articleVersion", "type": "integer", "required": true},
        {"name": "state", "type": "string", "required": true},
        {"name": "path", "type": "string", "required": true},
        {"name": "lang", "type": "string", "required": true},
        {"name": "heading", "type": "string", "required": true},
        {"name": "content", "type": "string"},
        {"name": "capturedAt", "type": "string", "required": true}
      ]
    },
    {
      "name": "aliases",
      "fields": [
        {"name": "lang", "type": "string", "required": true},
        {"name": "fromPath", "type": "string", "required": true},
        {"name": "toPath", "type": "string", "required": true},
        {"name": "httpCode", "type": "integer", "required": true}
      ]
    }
  ]
}`)
	profile := cms.ContentProfile{
		Name:                    "kb",
		ContentCollection:       "articles",
		RevisionsCollection:     "snapshots",
		RedirectsCollection:     "aliases",
		SlugField:               "path",
		LocaleField:             "lang",
		TitleField:              "heading",
		BodyField:               "content",
		StatusField:             "state",
		PublishedAtField:        "liveAt",
		RevisionContentRefField: "articleId",
		RevisionVersionField:    "articleVersion",
		RevisionRecordedAtField: "capturedAt",
		RedirectFromField:       "fromPath",
		RedirectToField:         "toPath",
		RedirectCodeField:       "httpCode",
	}
	svc, _, admin := setupCMS(t, customModel, &profile)
	ctx := context.Background()

	art, err := svc.CreateRecord(ctx, admin, "ds_cms", "articles", "art_1", map[string]any{
		"path":    "/docs/intro",
		"lang":    "en",
		"heading": "Intro",
		"content": "Welcome",
		"state":   cms.StatusDraft,
	})
	if err != nil {
		t.Fatalf("create article: %v", err)
	}
	if _, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.publish", json.RawMessage(`{"recordId":"`+art.ID+`"}`)); err != nil {
		t.Fatalf("publish custom article: %v", err)
	}
	if _, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.slug.rename", json.RawMessage(`{"recordId":"`+art.ID+`","newSlug":"/docs/getting-started"}`)); err != nil {
		t.Fatalf("rename custom article path: %v", err)
	}
	res, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"/docs/intro"}`))
	if err != nil || res.(cms.RouteResolution).StatusCode != 301 || res.(cms.RouteResolution).RedirectTo != "/docs/getting-started" {
		t.Fatalf("expected 301 alias -> /docs/getting-started, got %+v err=%v", res, err)
	}
}

func TestNewModuleValidatesProfile(t *testing.T) {
	if _, err := cms.NewModule(nil, cms.ContentProfile{}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for empty ContentProfile, got %v", err)
	}
}
