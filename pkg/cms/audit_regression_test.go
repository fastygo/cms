package cms_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/cms/pkg/presets/site"
	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/ports"
	"github.com/fastygo/server/pkg/service"
	"github.com/fastygo/server/pkg/store/memory"
	"github.com/fastygo/server/pkg/store/sqlite"
)

func setupAuditCMS(t *testing.T, st ports.Store) (*service.CoreService, domain.Principal) {
	t.Helper()
	ctx := context.Background()
	p := domain.OfflinePrincipal{}
	svc := service.NewCoreService(st, st, st, st, st)
	mod, err := cms.NewModule(svc, site.Profile())
	if err != nil {
		t.Fatalf("cms.NewModule: %v", err)
	}
	if err := svc.RegisterModule(mod); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	if _, err := svc.CreateDataset(ctx, p, domain.Dataset{
		ID:          "site_audit",
		Name:        "Audit Site",
		EntityModel: site.EntityModel(),
	}); err != nil {
		t.Fatalf("CreateDataset: %v", err)
	}
	return svc, p
}

func TestAuditPublishFailureRollsBackStatus(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		build func(t *testing.T) ports.Store
	}{
		{"memory", func(t *testing.T) ports.Store { return memory.NewStore() }},
		{"sqlite", func(t *testing.T) ports.Store {
			st, err := sqlite.Open(ctx, ":memory:")
			if err != nil {
				t.Fatalf("sqlite.Open: %v", err)
			}
			t.Cleanup(func() { _ = st.Close() })
			return st
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := tc.build(t)
			svc, p := setupAuditCMS(t, st)

			if _, err := svc.CreateRecord(ctx, p, "site_audit", "pages", "p1", map[string]any{
				"slug":   "/home",
				"locale": "en",
				"title":  "Home",
				"body":   "Body",
				"status": cms.StatusDraft,
			}); err != nil {
				t.Fatalf("CreateRecord page: %v", err)
			}

			// Pre-seed conflicting revision ID rev_p1_v2 to force failure after status patch.
			if _, err := svc.CreateRecord(ctx, p, "site_audit", "revisions", "rev_p1_v2", map[string]any{
				"pageId":      "p1",
				"pageVersion": 2,
				"status":      cms.StatusPublished,
				"slug":        "/home",
				"locale":      "en",
				"title":       "Collision",
				"body":        "Collision",
				"recordedAt":  "2026-12-28T00:00:00Z",
			}); err != nil {
				t.Fatalf("CreateRecord collision revision: %v", err)
			}

			if _, err := svc.ExecuteAction(ctx, p, "site_audit", "cms.publish", json.RawMessage(`{"recordId":"p1"}`)); err == nil {
				t.Fatalf("expected publish error on revision ID collision")
			}

			got, err := svc.GetRecord(ctx, p, "site_audit", "pages", "p1")
			if err != nil {
				t.Fatalf("GetRecord p1: %v", err)
			}
			if got.Data["status"] != cms.StatusDraft || got.Version != 1 {
				t.Fatalf("expected rolled-back draft v1, got status=%v version=%d", got.Data["status"], got.Version)
			}
			if st.Len() != 0 {
				t.Fatalf("expected 0 outbox jobs after rollback, got %d", st.Len())
			}
		})
	}
}

func TestAuditDuplicatePublishedSlugRejected(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer st.Close()
	svc, p := setupAuditCMS(t, st)

	if _, err := svc.CreateRecord(ctx, p, "site_audit", "pages", "p1", map[string]any{
		"slug":   "/about",
		"locale": "en",
		"title":  "About 1",
		"body":   "One",
		"status": cms.StatusDraft,
	}); err != nil {
		t.Fatalf("CreateRecord p1: %v", err)
	}
	if _, err := svc.CreateRecord(ctx, p, "site_audit", "pages", "p2", map[string]any{
		"slug":   "about/",
		"locale": "en",
		"title":  "About 2",
		"body":   "Two",
		"status": cms.StatusDraft,
	}); err != nil {
		t.Fatalf("CreateRecord p2: %v", err)
	}
	if _, err := svc.CreateRecord(ctx, p, "site_audit", "pages", "p3", map[string]any{
		"slug":   "/contact",
		"locale": "en",
		"title":  "Contact",
		"body":   "Three",
		"status": cms.StatusDraft,
	}); err != nil {
		t.Fatalf("CreateRecord p3: %v", err)
	}

	if _, err := svc.ExecuteAction(ctx, p, "site_audit", "cms.publish", json.RawMessage(`{"recordId":"p1"}`)); err != nil {
		t.Fatalf("publish p1: %v", err)
	}
	if _, err := svc.ExecuteAction(ctx, p, "site_audit", "cms.publish", json.RawMessage(`{"recordId":"p2"}`)); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("expected ErrDuplicate publishing p2 with colliding normalized slug, got %v", err)
	}
	gotP2, err := svc.GetRecord(ctx, p, "site_audit", "pages", "p2")
	if err != nil || gotP2.Data["status"] != cms.StatusDraft {
		t.Fatalf("expected p2 to remain draft, got %+v err=%v", gotP2, err)
	}

	if _, err := svc.ExecuteAction(ctx, p, "site_audit", "cms.publish", json.RawMessage(`{"recordId":"p3"}`)); err != nil {
		t.Fatalf("publish p3: %v", err)
	}
	if _, err := svc.ExecuteAction(ctx, p, "site_audit", "cms.slug.rename", json.RawMessage(`{"recordId":"p3","newSlug":"/about"}`)); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("expected ErrDuplicate renaming published p3 onto /about, got %v", err)
	}
	gotP3, err := svc.GetRecord(ctx, p, "site_audit", "pages", "p3")
	if err != nil || gotP3.Data["slug"] != "/contact" {
		t.Fatalf("expected p3 slug unchanged after rejected rename, got %+v err=%v", gotP3, err)
	}
}
