package cms_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/fastygo/cms/pkg/cms"
	"github.com/fastygo/cms/pkg/presets/site"
)

type routeStep struct {
	action string
	body   string
}

type routeWant struct {
	slug string
	code int
	to   string // page ID for 200, redirect target for 301
}

func TestPublicPathOwnershipLifecycle(t *testing.T) {
	publish := func(id string) routeStep { return routeStep{"publish", `{"recordId":"` + id + `"}`} }
	unpublish := func(id string) routeStep { return routeStep{"unpublish", `{"recordId":"` + id + `"}`} }
	move := func(id, status string) routeStep {
		return routeStep{"transition", `{"recordId":"` + id + `","toStatus":"` + status + `"}`}
	}
	rename := func(id, slug string) routeStep {
		return routeStep{"slug.rename", `{"recordId":"` + id + `","newSlug":"` + slug + `"}`}
	}
	cases := []struct {
		name  string
		steps []routeStep
		want  []routeWant
	}{
		{"draft rename keeps the live page", []routeStep{publish("a"), rename("b", "/draft")},
			[]routeWant{{"/live", 200, "a"}, {"/draft", 404, ""}}},
		{"draft rename of a free path adds no redirect", []routeStep{rename("b", "/draft")},
			[]routeWant{{"/live", 404, ""}}},
		{"review rename adds no redirect", []routeStep{move("b", cms.StatusInReview), rename("b", "/draft")},
			[]routeWant{{"/live", 404, ""}}},
		{"scheduled rename adds no redirect", []routeStep{move("b", cms.StatusScheduled), rename("b", "/draft")},
			[]routeWant{{"/live", 404, ""}}},
		{"archived rename adds no redirect", []routeStep{move("b", cms.StatusArchived), rename("b", "/draft")},
			[]routeWant{{"/live", 404, ""}}},
		{"owner rename redirects", []routeStep{publish("a"), rename("a", "/next")},
			[]routeWant{{"/live", 301, "/next"}, {"/next", 200, "a"}}},
		{"owner rename can skip the redirect", []routeStep{publish("a"), {"slug.rename", `{"recordId":"a","newSlug":"/next","createRedirect":false}`}},
			[]routeWant{{"/live", 404, ""}, {"/next", 200, "a"}}},
		{"unpublished owner no longer redirects", []routeStep{publish("a"), unpublish("a"), publish("b"), rename("a", "/draft")},
			[]routeWant{{"/live", 200, "b"}}},
		{"draft rename leaves an existing redirect", []routeStep{publish("a"), rename("a", "/next"), rename("b", "/draft")},
			[]routeWant{{"/live", 301, "/next"}}},
		{"new owner takes over a redirected path", []routeStep{publish("a"), rename("a", "/next"), publish("b")},
			[]routeWant{{"/live", 200, "b"}}},
		{"live page wins over a stray redirect", []routeStep{publish("a"), {"stray", "/live"}},
			[]routeWant{{"/live", 200, "a"}}},
		{"owner rename replaces a stray redirect", []routeStep{publish("a"), {"stray", "/live"}, rename("a", "/next")},
			[]routeWant{{"/live", 301, "/next"}}},
		{"unpublish frees the path", []routeStep{publish("a"), unpublish("a")},
			[]routeWant{{"/live", 404, ""}}},
	}
	for _, mounted := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/mounted=%v", tc.name, mounted), func(t *testing.T) {
				ctx := context.Background()
				svc, _, admin := setupCMS(t, site.EntityModel(), nil)
				if mounted {
					if err := svc.MountModule(ctx, admin, "ds_cms", "cms"); err != nil {
						t.Fatal(err)
					}
				}
				for _, id := range []string{"a", "b"} {
					if _, err := svc.CreateRecord(ctx, admin, "ds_cms", "pages", id, map[string]any{"slug": "/live", "locale": "en", "title": id, "status": cms.StatusDraft}); err != nil {
						t.Fatal(err)
					}
				}
				for _, s := range tc.steps {
					if s.action == "stray" {
						if _, err := svc.CreateRecord(ctx, admin, "ds_cms", "redirects", "stray", map[string]any{"locale": "en", "fromSlug": s.body, "toSlug": "/elsewhere", "code": 301}); err != nil {
							t.Fatal(err)
						}
						continue
					}
					if _, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms."+s.action, json.RawMessage(s.body)); err != nil {
						t.Fatalf("%s %s: %v", s.action, s.body, err)
					}
				}
				for _, w := range tc.want {
					out, err := svc.ExecuteAction(ctx, admin, "ds_cms", "cms.routes.resolve", json.RawMessage(`{"locale":"en","slug":"`+w.slug+`"}`))
					if err != nil {
						t.Fatal(err)
					}
					r := out.(cms.RouteResolution)
					got := r.RedirectTo
					if r.Page != nil {
						got = r.Page.ID
					}
					if r.StatusCode != w.code || got != w.to {
						t.Fatalf("%s: got %d %q, want %d %q", w.slug, r.StatusCode, got, w.code, w.to)
					}
				}
			})
		}
	}
}
