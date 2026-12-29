package cms_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/cms/pkg/presets/site"
	"github.com/fastygo/server/pkg/domain"
)

func TestFullRollbackRestoresCustomFields(t *testing.T) {
	svc, _, admin := setupCMS(t, site.EntityModel(), nil)
	ctx := context.Background()
	id := strings.Repeat("p", 60)
	_, err := svc.CreateRecord(ctx, admin, "ds_cms", "pages", id, map[string]any{
		"slug": "/a", "locale": "en", "title": "A", "status": cms.StatusDraft, "template": "landing",
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.publish", json.RawMessage(`{"recordId":"`+id+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	pub := out.(domain.Record)
	revs, _ := svc.ListRecords(ctx, admin, "ds_cms", "revisions")
	if len(revs) != 1 || len(revs[0].ID) > 63 {
		t.Fatalf("revision ids: %+v", revs)
	}
	if _, err := svc.PatchRecord(ctx, admin, "ds_cms", "pages", id, map[string]any{"template": "blog", "body": "added"}, pub.Version); err != nil {
		t.Fatal(err)
	}
	out, err = svc.ExecuteAction(ctx, admin, "ds_cms", "cms.rollback", json.RawMessage(`{"recordId":"`+id+`","revisionId":"`+revs[0].ID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	got := out.(domain.Record).Data
	if got["template"] != "landing" || got["body"] != nil || got["publishedAt"] != pub.Data["publishedAt"] {
		t.Fatalf("incomplete rollback: %+v", got)
	}
}
