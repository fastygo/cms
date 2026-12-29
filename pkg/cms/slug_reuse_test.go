package cms_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/cms/pkg/presets/site"
)

func TestPublishingAtRedirectedSlugClearsRedirect(t *testing.T) {
	for _, mounted := range []bool{false, true} {
		t.Run(fmt.Sprint("mounted=", mounted), func(t *testing.T) {
			svc, _, admin := setupCMS(t, site.EntityModel(), nil)
			ctx := context.Background()
			if mounted {
				if err := svc.MountModule(ctx, admin, "ds_cms", "cms"); err != nil {
					t.Fatal(err)
				}
			}
			act := func(name, body string) any {
				t.Helper()
				out, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms."+name, json.RawMessage(body))
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				return out
			}
			page := func(id, slug string) {
				t.Helper()
				if _, err := svc.CreateRecord(ctx, admin, "ds_cms", "pages", id, map[string]any{"slug": slug, "locale": "en", "title": id, "status": cms.StatusDraft}); err != nil {
					t.Fatal(err)
				}
				act("publish", `{"recordId":"`+id+`"}`)
			}
			route := func(slug string) cms.RouteResolution {
				return act("routes.resolve", `{"locale":"en","slug":"`+slug+`"}`).(cms.RouteResolution)
			}
			page("a", "/old")
			revs, _ := svc.ListRecords(ctx, admin, "ds_cms", "revisions")
			act("slug.rename", `{"recordId":"a","newSlug":"/new"}`)
			if r := route("/old"); r.StatusCode != 301 {
				t.Fatalf("expected redirect: %+v", r)
			}
			page("b", "/old")
			if r := route("/old"); r.StatusCode != 200 || r.Page.ID != "b" {
				t.Fatalf("stale redirect after publish: %+v", r)
			}

			// Renaming a published page onto a redirected slug clears that redirect.
			act("slug.rename", `{"recordId":"b","newSlug":"/b2"}`)
			act("slug.rename", `{"recordId":"a","newSlug":"/old"}`)
			if r := route("/old"); r.StatusCode != 200 || r.Page.ID != "a" {
				t.Fatalf("stale redirect after rename: %+v", r)
			}

			// Rolling back to a published revision clears the redirect at its slug.
			act("slug.rename", `{"recordId":"a","newSlug":"/a3"}`)
			act("rollback", `{"recordId":"a","revisionId":"`+revs[0].ID+`"}`)
			if r := route("/old"); r.StatusCode != 200 || r.Page.ID != "a" {
				t.Fatalf("stale redirect after rollback: %+v", r)
			}
		})
	}
}
