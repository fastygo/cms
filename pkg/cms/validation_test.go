package cms_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/cms/pkg/presets/site"
	"github.com/fastygo/server/pkg/domain"
)

func TestActionInputValidation(t *testing.T) {
	ctx := context.Background()
	svc, mod, admin := setupCMS(t, site.EntityModel(), nil)
	if mod.Profile().ContentCollection != "pages" {
		t.Fatalf("profile: %+v", mod.Profile())
	}
	for _, id := range []string{"a", "b"} {
		if _, err := svc.CreateRecord(ctx, admin, "ds_cms", "pages", id, map[string]any{"slug": "/" + id, "locale": "en", "title": id, "status": cms.StatusDraft}); err != nil {
			t.Fatal(err)
		}
	}
	act := func(name, body string) (any, error) {
		return svc.ExecuteAction(ctx, admin, "ds_cms", "cms."+name, json.RawMessage(body))
	}
	if _, err := act("publish", `{"pageId":"a"}`); err != nil {
		t.Fatal(err)
	}
	revs, _ := svc.ListRecords(ctx, admin, "ds_cms", "revisions")
	for _, c := range []struct{ action, body string }{
		{"publish", `{"version":"x"}`}, {"publish", `{}`},
		{"unpublish", `{"version":"x"}`}, {"unpublish", `{}`},
		{"transition", `{"version":"x"}`}, {"transition", `{"recordId":"a"}`},
		{"transition", `{"recordId":"a","toStatus":"in_review"}`},
		{"rollback", `{"version":"x"}`}, {"rollback", `{"recordId":"a"}`},
		{"rollback", `{"recordId":"b","revisionId":"` + revs[0].ID + `"}`},
		{"slug.rename", `{"version":"x"}`}, {"slug.rename", `{"recordId":"a"}`},
		{"routes.resolve", `{}`}, {"tree.build", `{}`},
	} {
		if _, err := act(c.action, c.body); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%s %s: got %v", c.action, c.body, err)
		}
	}
	for _, c := range []struct{ action, body string }{
		{"publish", `{"recordId":"missing"}`},
		{"rollback", `{"recordId":"missing","revisionId":"r"}`},
		{"rollback", `{"recordId":"a","revisionId":"missing"}`},
		{"slug.rename", `{"recordId":"missing","newSlug":"/x"}`},
	} {
		if _, err := act(c.action, c.body); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s %s: got %v", c.action, c.body, err)
		}
	}
	for _, c := range []struct{ action, body string }{
		{"unpublish", `{"recordId":"a","version":99}`},
		{"slug.rename", `{"recordId":"a","newSlug":"/x","version":99}`},
		{"rollback", `{"recordId":"a","revisionId":"` + revs[0].ID + `","version":99}`},
	} {
		if _, err := act(c.action, c.body); !errors.Is(err, domain.ErrVersionConflict) {
			t.Errorf("%s %s: got %v", c.action, c.body, err)
		}
	}
	if out, err := act("slug.rename", `{"recordId":"a","newSlug":"A/"}`); err != nil || out.(domain.Record).Version != 2 {
		t.Fatalf("no-op rename: %+v %v", out, err)
	}
	if cms.CanTransition("unknown", cms.StatusDraft) || cms.NormalizeSlug(" / ") != "/" {
		t.Fatal("lifecycle helpers")
	}
}
