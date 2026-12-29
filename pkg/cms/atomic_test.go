package cms_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/ports"
	"github.com/fastygo/server/pkg/store/memory"
)

func TestBusinessActionsRequireTransactions(t *testing.T) {
	ctx := context.Background()
	base := memory.NewStore()
	svc, p := setupAuditCMS(t, struct{ ports.Store }{base})
	if _, err := svc.CreateRecord(ctx, p, "site_audit", "pages", "p1", map[string]any{"slug": "/home", "locale": "en", "title": "Home", "status": cms.StatusDraft}); err != nil {
		t.Fatal(err)
	}
	for action, body := range map[string]string{
		"cms.publish":     `{"recordId":"p1"}`,
		"cms.transition":  `{"recordId":"p1","toStatus":"published"}`,
		"cms.rollback":    `{"recordId":"p1","revisionId":"r"}`,
		"cms.slug.rename": `{"recordId":"p1","newSlug":"/x"}`,
	} {
		if _, err := svc.ExecuteAction(ctx, p, "site_audit", action, json.RawMessage(body)); !errors.Is(err, domain.ErrTransactionRequired) {
			t.Fatalf("%s: %v", action, err)
		}
	}
	got, _ := svc.GetRecord(ctx, p, "site_audit", "pages", "p1")
	if got.Version != 1 || base.Len() != 0 {
		t.Fatalf("partial write: %+v", got)
	}
}
