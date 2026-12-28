package cms_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/cms/pkg/schema"
	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/mcp"
	"github.com/fastygo/server/pkg/service"
	"github.com/fastygo/server/pkg/store/sqlite"
)

func TestCMSModuleLifecycleRoutingRollbackAndMCP(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()

	svc := service.NewCoreService(st, st, st, st, st)
	if err := svc.RegisterModule(cms.NewModule(svc)); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}

	admin := domain.OfflinePrincipal{}
	if _, err := svc.CreateDataset(ctx, admin, domain.Dataset{
		ID:          "site_main",
		Name:        "Main Site",
		EntityModel: schema.DefaultEntityModel(),
	}); err != nil {
		t.Fatalf("CreateDataset: %v", err)
	}

	// Create draft page.
	page, err := svc.CreateRecord(ctx, admin, "site_main", schema.CollectionPages, "p_home", map[string]any{
		"slug":   "/about",
		"locale": "en",
		"title":  "About Us v1",
		"body":   "Initial body",
		"status": cms.StatusDraft,
	})
	if err != nil {
		t.Fatalf("CreateRecord page: %v", err)
	}

	// Draft page must not resolve publicly.
	resAny, err := svc.ExecuteAction(ctx, admin, "site_main", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"about"}`))
	if err != nil {
		t.Fatalf("resolve draft: %v", err)
	}
	if resAny.(cms.RouteResolution).StatusCode != 404 {
		t.Fatalf("expected 404 for draft page, got %+v", resAny)
	}

	// Publish page -> creates revision + enqueues cms.published job.
	pubAny, err := svc.ExecuteAction(ctx, admin, "site_main", "cms.publish", json.RawMessage(`{"pageId":"p_home","version":1}`))
	if err != nil {
		t.Fatalf("cms.publish: %v", err)
	}
	pub := pubAny.(domain.Record)
	if pub.Data["status"] != cms.StatusPublished || pub.Version != 2 {
		t.Fatalf("unexpected published page: %+v", pub)
	}
	job, ok, err := st.Dequeue(ctx)
	if err != nil || !ok || job.Topic != "cms.published" {
		t.Fatalf("expected cms.published job, got %+v ok=%v err=%v", job, ok, err)
	}

	// Rename slug on published page -> auto-registers 301 redirect.
	renAny, err := svc.ExecuteAction(ctx, admin, "site_main", "cms.slug.rename", json.RawMessage(`{"pageId":"p_home","newSlug":"/company"}`))
	if err != nil {
		t.Fatalf("cms.slug.rename: %v", err)
	}
	if renAny.(domain.Record).Data["slug"] != "/company" {
		t.Fatalf("expected /company slug, got %+v", renAny)
	}

	// Old slug resolves to 301 redirect -> /company.
	oldResAny, err := svc.ExecuteAction(ctx, admin, "site_main", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"/about"}`))
	if err != nil {
		t.Fatalf("resolve old slug: %v", err)
	}
	oldRes := oldResAny.(cms.RouteResolution)
	if oldRes.Kind != "redirect" || oldRes.StatusCode != 301 || oldRes.RedirectTo != "/company" {
		t.Fatalf("expected 301 redirect to /company, got %+v", oldRes)
	}

	// Redirect loop back to /about must fail closed.
	if _, err := svc.ExecuteAction(ctx, admin, "site_main", "cms.slug.rename", json.RawMessage(`{"pageId":"p_home","newSlug":"/about"}`)); !errors.Is(err, cms.ErrRedirectLoop) {
		t.Fatalf("expected ErrRedirectLoop, got %v", err)
	}

	// Rollback to rev_p_home_v2 restores /about title & slug.
	rbAny, err := svc.ExecuteAction(ctx, admin, "site_main", "cms.rollback", json.RawMessage(`{"pageId":"p_home","revisionId":"rev_p_home_v2"}`))
	if err != nil {
		t.Fatalf("cms.rollback: %v", err)
	}
	if rbAny.(domain.Record).Data["slug"] != "/about" {
		t.Fatalf("expected rollback to restore /about, got %+v", rbAny)
	}

	// Invalid transition: archived -> published must fail closed.
	_, err = svc.ExecuteAction(ctx, admin, "site_main", "cms.transition", json.RawMessage(`{"pageId":"p_home","to":"archived"}`))
	if err != nil {
		t.Fatalf("transition to archived: %v", err)
	}
	if _, err := svc.ExecuteAction(ctx, admin, "site_main", "cms.publish", json.RawMessage(`{"pageId":"p_home"}`)); !errors.Is(err, cms.ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition archived->published, got %v", err)
	}

	// Navigation tree build.
	_, _ = svc.CreateRecord(ctx, admin, "site_main", schema.CollectionNavigation, "nav_root", map[string]any{
		"locale": "en", "label": "Docs", "href": "/docs", "parentId": "", "order": 1,
	})
	_, _ = svc.CreateRecord(ctx, admin, "site_main", schema.CollectionNavigation, "nav_child", map[string]any{
		"locale": "en", "label": "Start", "href": "/docs/start", "parentId": "nav_root", "order": 1,
	})

	// MCP exposes cms.* tools cleanly.
	mcpHandler := mcp.NewHandler(svc, nil)
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	rec := httptest.NewRecorder()
	mcpHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "cms.routes.resolve") {
		t.Fatalf("expected cms.routes.resolve in MCP tools/list, got %d %s", rec.Code, rec.Body.String())
	}
	_ = page
}
