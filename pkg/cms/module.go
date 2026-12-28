package cms

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/fastygo/cms/pkg/schema"
	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/ports"
	"github.com/fastygo/server/pkg/service"
)

var _ ports.Module = (*Module)(nil)

// RouteResolution is the client-agnostic routing DTO returned by cms.routes.resolve.
type RouteResolution struct {
	Kind         string         `json:"kind"` // "page" | "redirect" | "not_found"
	StatusCode   int            `json:"statusCode"`
	Locale       string         `json:"locale"`
	Slug         string         `json:"slug"`
	RedirectTo   string         `json:"redirectTo,omitempty"`
	Page         *domain.Record `json:"page,omitempty"`
}

// NavNode is a deterministic hierarchical navigation node returned by cms.tree.build.
type NavNode struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Href     string    `json:"href"`
	Order    int       `json:"order"`
	Children []NavNode `json:"children,omitempty"`
}

// Module implements fastygo/server's ports.Module for headless CMS workflows.
type Module struct {
	svc *service.CoreService
}

func NewModule(svc *service.CoreService) *Module {
	return &Module{svc: svc}
}

func (m *Module) Name() string { return "cms" }

func (m *Module) Actions() map[string]ports.ActionHandler {
	return map[string]ports.ActionHandler{
		"publish":        m.handlePublish,
		"unpublish":      m.handleUnpublish,
		"transition":     m.handleTransition,
		"rollback":       m.handleRollback,
		"slug.rename":    m.handleSlugRename,
		"routes.resolve": m.handleResolveRoute,
		"tree.build":     m.handleBuildTree,
	}
}

func (m *Module) ActionCapabilities() map[string]domain.Capability {
	return map[string]domain.Capability{
		"publish":        domain.CapRecordsWrite,
		"unpublish":      domain.CapRecordsWrite,
		"transition":     domain.CapRecordsWrite,
		"rollback":       domain.CapRecordsWrite,
		"slug.rename":    domain.CapRecordsWrite,
		"routes.resolve": domain.CapRecordsRead,
		"tree.build":     domain.CapRecordsRead,
	}
}

func (m *Module) MCPTools() []ports.MCPToolSpec {
	return []ports.MCPToolSpec{
		{Name: "cms.publish", Description: "Publish a CMS page and record an immutable revision", RequiredCap: domain.CapRecordsWrite, Action: "cms.publish"},
		{Name: "cms.unpublish", Description: "Unpublish a CMS page back to draft", RequiredCap: domain.CapRecordsWrite, Action: "cms.unpublish"},
		{Name: "cms.rollback", Description: "Roll back a CMS page to a prior revision", RequiredCap: domain.CapRecordsWrite, Action: "cms.rollback"},
		{Name: "cms.routes.resolve", Description: "Resolve a locale and slug against redirects and published pages", RequiredCap: domain.CapRecordsRead, Action: "cms.routes.resolve"},
		{Name: "cms.tree.build", Description: "Build a sorted navigation tree for a locale", RequiredCap: domain.CapRecordsRead, Action: "cms.tree.build"},
	}
}

func (m *Module) handlePublish(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		PageID  string `json:"pageId"`
		Version int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || in.PageID == "" {
		return nil, fmt.Errorf("%w: pageId is required", domain.ErrValidation)
	}
	return m.transitionPage(ctx, req.Principal, req.DatasetID, in.PageID, in.Version, StatusPublished, "cms.published")
}

func (m *Module) handleUnpublish(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		PageID  string `json:"pageId"`
		Version int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || in.PageID == "" {
		return nil, fmt.Errorf("%w: pageId is required", domain.ErrValidation)
	}
	return m.transitionPage(ctx, req.Principal, req.DatasetID, in.PageID, in.Version, StatusDraft, "cms.unpublished")
}

func (m *Module) handleTransition(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		PageID  string `json:"pageId"`
		Version int64  `json:"version"`
		To      string `json:"to"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || in.PageID == "" || in.To == "" {
		return nil, fmt.Errorf("%w: pageId and to are required", domain.ErrValidation)
	}
	return m.transitionPage(ctx, req.Principal, req.DatasetID, in.PageID, in.Version, in.To, "cms.status.changed")
}

func (m *Module) transitionPage(ctx context.Context, p domain.Principal, datasetID, pageID string, version int64, targetStatus, topic string) (domain.Record, error) {
	page, err := m.svc.GetRecord(ctx, p, datasetID, schema.CollectionPages, pageID)
	if err != nil {
		return domain.Record{}, err
	}
	if version == 0 {
		version = page.Version
	}
	curStatus := fmt.Sprint(page.Data["status"])
	if err := ValidateTransition(curStatus, targetStatus); err != nil {
		return domain.Record{}, err
	}
	patch := map[string]any{"status": targetStatus}
	if targetStatus == StatusPublished {
		patch["publishedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	updated, err := m.svc.PatchRecord(ctx, p, datasetID, schema.CollectionPages, pageID, patch, version)
	if err != nil {
		return domain.Record{}, err
	}
	if err := m.recordRevision(ctx, p, datasetID, updated); err != nil {
		return domain.Record{}, err
	}
	m.enqueueEvent(ctx, datasetID, topic, map[string]any{
		"pageId":  updated.ID,
		"status":  targetStatus,
		"version": updated.Version,
	})
	return updated, nil
}

func (m *Module) handleRollback(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		PageID     string `json:"pageId"`
		RevisionID string `json:"revisionId"`
		Version    int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || in.PageID == "" || in.RevisionID == "" {
		return nil, fmt.Errorf("%w: pageId and revisionId are required", domain.ErrValidation)
	}
	rev, err := m.svc.GetRecord(ctx, req.Principal, req.DatasetID, schema.CollectionRevisions, in.RevisionID)
	if err != nil {
		return nil, err
	}
	if fmt.Sprint(rev.Data["pageId"]) != in.PageID {
		return nil, fmt.Errorf("%w: revision %q does not belong to page %q", domain.ErrValidation, in.RevisionID, in.PageID)
	}
	page, err := m.svc.GetRecord(ctx, req.Principal, req.DatasetID, schema.CollectionPages, in.PageID)
	if err != nil {
		return nil, err
	}
	expectedVer := in.Version
	if expectedVer == 0 {
		expectedVer = page.Version
	}
	patch := map[string]any{
		"slug":   rev.Data["slug"],
		"locale": rev.Data["locale"],
		"title":  rev.Data["title"],
		"body":   rev.Data["body"],
		"status": rev.Data["status"],
	}
	updated, err := m.svc.PatchRecord(ctx, req.Principal, req.DatasetID, schema.CollectionPages, in.PageID, patch, expectedVer)
	if err != nil {
		return nil, err
	}
	if err := m.recordRevision(ctx, req.Principal, req.DatasetID, updated); err != nil {
		return nil, err
	}
	m.enqueueEvent(ctx, req.DatasetID, "cms.rolled_back", map[string]any{
		"pageId":     updated.ID,
		"revisionId": in.RevisionID,
		"version":    updated.Version,
	})
	return updated, nil
}

func (m *Module) handleSlugRename(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		PageID  string `json:"pageId"`
		NewSlug string `json:"newSlug"`
		Version int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || in.PageID == "" || strings.TrimSpace(in.NewSlug) == "" {
		return nil, fmt.Errorf("%w: pageId and newSlug are required", domain.ErrValidation)
	}
	page, err := m.svc.GetRecord(ctx, req.Principal, req.DatasetID, schema.CollectionPages, in.PageID)
	if err != nil {
		return nil, err
	}
	oldSlug := NormalizeSlug(fmt.Sprint(page.Data["slug"]))
	newSlug := NormalizeSlug(in.NewSlug)
	locale := fmt.Sprint(page.Data["locale"])
	if oldSlug == newSlug {
		return page, nil
	}

	// Reject redirect loops fail-closed.
	redirects, err := m.svc.ListRecords(ctx, req.Principal, req.DatasetID, schema.CollectionRedirects)
	if err != nil {
		return nil, err
	}
	for _, r := range redirects {
		if fmt.Sprint(r.Data["locale"]) == locale &&
			NormalizeSlug(fmt.Sprint(r.Data["fromSlug"])) == newSlug &&
			NormalizeSlug(fmt.Sprint(r.Data["toSlug"])) == oldSlug {
			return nil, fmt.Errorf("%w: %w (%s <-> %s)", domain.ErrValidation, ErrRedirectLoop, oldSlug, newSlug)
		}
	}

	ver := in.Version
	if ver == 0 {
		ver = page.Version
	}
	updated, err := m.svc.PatchRecord(ctx, req.Principal, req.DatasetID, schema.CollectionPages, in.PageID, map[string]any{
		"slug": newSlug,
	}, ver)
	if err != nil {
		return nil, err
	}
	if fmt.Sprint(updated.Data["status"]) == StatusPublished {
		_, err = m.svc.CreateRecord(ctx, req.Principal, req.DatasetID, schema.CollectionRedirects, "", map[string]any{
			"locale":   locale,
			"fromSlug": oldSlug,
			"toSlug":   newSlug,
			"code":     301,
		})
		if err != nil {
			return nil, err
		}
	}
	_ = m.recordRevision(ctx, req.Principal, req.DatasetID, updated)
	return updated, nil
}

func (m *Module) handleResolveRoute(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		Locale string `json:"locale"`
		Slug   string `json:"slug"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || strings.TrimSpace(in.Locale) == "" {
		return nil, fmt.Errorf("%w: locale is required", domain.ErrValidation)
	}
	slug := NormalizeSlug(in.Slug)

	redirects, err := m.svc.ListRecords(ctx, req.Principal, req.DatasetID, schema.CollectionRedirects)
	if err != nil {
		return nil, err
	}
	for _, r := range redirects {
		if fmt.Sprint(r.Data["locale"]) == in.Locale && NormalizeSlug(fmt.Sprint(r.Data["fromSlug"])) == slug {
			code := 301
			if v, ok := asInt(r.Data["code"]); ok && v > 0 {
				code = v
			}
			return RouteResolution{
				Kind:       "redirect",
				StatusCode: code,
				Locale:     in.Locale,
				Slug:       slug,
				RedirectTo: NormalizeSlug(fmt.Sprint(r.Data["toSlug"])),
			}, nil
		}
	}

	pages, err := m.svc.ListRecords(ctx, req.Principal, req.DatasetID, schema.CollectionPages)
	if err != nil {
		return nil, err
	}
	for i := range pages {
		p := pages[i]
		if fmt.Sprint(p.Data["locale"]) == in.Locale &&
			NormalizeSlug(fmt.Sprint(p.Data["slug"])) == slug &&
			fmt.Sprint(p.Data["status"]) == StatusPublished {
			copyRec := p
			return RouteResolution{
				Kind:       "page",
				StatusCode: 200,
				Locale:     in.Locale,
				Slug:       slug,
				Page:       &copyRec,
			}, nil
		}
	}

	return RouteResolution{
		Kind:       "not_found",
		StatusCode: 404,
		Locale:     in.Locale,
		Slug:       slug,
	}, nil
}

func (m *Module) handleBuildTree(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		Locale string `json:"locale"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || strings.TrimSpace(in.Locale) == "" {
		return nil, fmt.Errorf("%w: locale is required", domain.ErrValidation)
	}
	items, err := m.svc.ListRecords(ctx, req.Principal, req.DatasetID, schema.CollectionNavigation)
	if err != nil {
		return nil, err
	}

	byParent := make(map[string][]NavNode)
	for _, it := range items {
		if fmt.Sprint(it.Data["locale"]) != in.Locale {
			continue
		}
		ord, _ := asInt(it.Data["order"])
		parent := ""
		if p, ok := it.Data["parentId"].(string); ok {
			parent = p
		}
		byParent[parent] = append(byParent[parent], NavNode{
			ID:    it.ID,
			Label: fmt.Sprint(it.Data["label"]),
			Href:  fmt.Sprint(it.Data["href"]),
			Order: ord,
		})
	}
	var build func(parent string) []NavNode
	build = func(parent string) []NavNode {
		nodes := byParent[parent]
		sort.Slice(nodes, func(i, j int) bool {
			if nodes[i].Order != nodes[j].Order {
				return nodes[i].Order < nodes[j].Order
			}
			return nodes[i].ID < nodes[j].ID
		})
		for i := range nodes {
			nodes[i].Children = build(nodes[i].ID)
		}
		return nodes
	}
	return map[string]any{"locale": in.Locale, "tree": build("")}, nil
}

func (m *Module) recordRevision(ctx context.Context, p domain.Principal, datasetID string, page domain.Record) error {
	revID := fmt.Sprintf("rev_%s_v%d", page.ID, page.Version)
	_, err := m.svc.CreateRecord(ctx, p, datasetID, schema.CollectionRevisions, revID, map[string]any{
		"pageId":      page.ID,
		"pageVersion": int(page.Version),
		"status":      fmt.Sprint(page.Data["status"]),
		"slug":        fmt.Sprint(page.Data["slug"]),
		"locale":      fmt.Sprint(page.Data["locale"]),
		"title":       fmt.Sprint(page.Data["title"]),
		"body":        fmt.Sprint(page.Data["body"]),
		"recordedAt":  time.Now().UTC().Format(time.RFC3339Nano),
	})
	return err
}

func (m *Module) enqueueEvent(ctx context.Context, datasetID, topic string, payload map[string]any) {
	if m.svc.Jobs() == nil {
		return
	}
	raw, _ := json.Marshal(payload)
	_ = m.svc.Jobs().Enqueue(ctx, domain.Job{
		ID:        fmt.Sprintf("job_%d", time.Now().UnixNano()),
		DatasetID: datasetID,
		Topic:     topic,
		Payload:   raw,
	})
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}
