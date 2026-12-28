package cms

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/ports"
	"github.com/fastygo/server/pkg/service"
)

var _ ports.Module = (*Module)(nil)

// RouteResolution is the client-agnostic routing DTO returned by cms.routes.resolve.
type RouteResolution struct {
	Kind       string         `json:"kind"` // "page" | "redirect" | "not_found"
	StatusCode int            `json:"statusCode"`
	Locale     string         `json:"locale"`
	Slug       string         `json:"slug"`
	RedirectTo string         `json:"redirectTo,omitempty"`
	Page       *domain.Record `json:"page,omitempty"`
}

// NavNode is a deterministic hierarchical navigation node returned by cms.tree.build.
type NavNode struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Href     string    `json:"href"`
	Order    int       `json:"order"`
	Children []NavNode `json:"children,omitempty"`
}

// Module implements fastygo/server's ports.Module for schema-agnostic headless CMS workflows.
type Module struct {
	svc     *service.CoreService
	profile ContentProfile
}

// NewModule creates a CMS module using the supplied ContentProfile, or DefaultProfile() when omitted.
func NewModule(svc *service.CoreService, profiles ...ContentProfile) (*Module, error) {
	p := DefaultProfile()
	if len(profiles) > 0 {
		p = profiles[0].normalized()
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &Module{svc: svc, profile: p}, nil
}

func (m *Module) Name() string            { return "cms" }
func (m *Module) Profile() ContentProfile { return m.profile }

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
		{Name: "cms.publish", Description: "Publish a content record and record an immutable revision", RequiredCap: domain.CapRecordsWrite, Action: "cms.publish"},
		{Name: "cms.unpublish", Description: "Unpublish a content record back to draft", RequiredCap: domain.CapRecordsWrite, Action: "cms.unpublish"},
		{Name: "cms.rollback", Description: "Roll back a content record to a prior revision", RequiredCap: domain.CapRecordsWrite, Action: "cms.rollback"},
		{Name: "cms.routes.resolve", Description: "Resolve a locale and slug against redirects and published content", RequiredCap: domain.CapRecordsRead, Action: "cms.routes.resolve"},
		{Name: "cms.tree.build", Description: "Build a sorted navigation tree for a locale", RequiredCap: domain.CapRecordsRead, Action: "cms.tree.build"},
	}
}

func resolveID(recordID, pageID string) string {
	if s := strings.TrimSpace(recordID); s != "" {
		return s
	}
	return strings.TrimSpace(pageID)
}

func (m *Module) handlePublish(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		RecordID string `json:"recordId"`
		PageID   string `json:"pageId"`
		Version  int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil {
		return nil, fmt.Errorf("%w: invalid publish payload", domain.ErrValidation)
	}
	id := resolveID(in.RecordID, in.PageID)
	if id == "" {
		return nil, fmt.Errorf("%w: recordId is required", domain.ErrValidation)
	}
	return m.transitionRecord(ctx, req.Principal, req.DatasetID, id, StatusPublished, in.Version)
}

func (m *Module) handleUnpublish(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		RecordID string `json:"recordId"`
		PageID   string `json:"pageId"`
		Version  int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil {
		return nil, fmt.Errorf("%w: invalid unpublish payload", domain.ErrValidation)
	}
	id := resolveID(in.RecordID, in.PageID)
	if id == "" {
		return nil, fmt.Errorf("%w: recordId is required", domain.ErrValidation)
	}
	return m.transitionRecord(ctx, req.Principal, req.DatasetID, id, StatusDraft, in.Version)
}

func (m *Module) handleTransition(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		RecordID string `json:"recordId"`
		PageID   string `json:"pageId"`
		ToStatus string `json:"toStatus"`
		Version  int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil {
		return nil, fmt.Errorf("%w: invalid transition payload", domain.ErrValidation)
	}
	id := resolveID(in.RecordID, in.PageID)
	if id == "" || strings.TrimSpace(in.ToStatus) == "" {
		return nil, fmt.Errorf("%w: recordId and toStatus are required", domain.ErrValidation)
	}
	return m.transitionRecord(ctx, req.Principal, req.DatasetID, id, in.ToStatus, in.Version)
}

func (m *Module) transitionRecord(ctx context.Context, p domain.Principal, datasetID, id, targetStatus string, expectedVersion int64) (domain.Record, error) {
	rec, err := m.svc.GetRecord(ctx, p, datasetID, m.profile.ContentCollection, id)
	if err != nil {
		return domain.Record{}, err
	}
	curStatus := fmt.Sprint(rec.Data[m.profile.StatusField])
	if err := ValidateTransition(curStatus, targetStatus); err != nil {
		return domain.Record{}, err
	}
	patch := map[string]any{
		m.profile.StatusField: targetStatus,
	}
	if targetStatus == StatusPublished {
		patch[m.profile.PublishedAtField] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if expectedVersion == 0 {
		expectedVersion = rec.Version
	}
	updated, err := m.svc.PatchRecord(ctx, p, datasetID, m.profile.ContentCollection, id, patch, expectedVersion)
	if err != nil {
		return domain.Record{}, err
	}
	if m.profile.RevisionsCollection != "" {
		if err := m.recordRevision(ctx, p, datasetID, updated); err != nil {
			return domain.Record{}, err
		}
	}
	topic := "cms.content.transitioned"
	if targetStatus == StatusPublished {
		topic = "cms.content.published"
	} else if curStatus == StatusPublished && targetStatus == StatusDraft {
		topic = "cms.content.unpublished"
	}
	m.enqueueEvent(ctx, datasetID, topic, map[string]any{
		"collection": m.profile.ContentCollection,
		"recordId":   updated.ID,
		"version":    updated.Version,
		"fromStatus": curStatus,
		"toStatus":   targetStatus,
	})
	return updated, nil
}

func (m *Module) handleRollback(ctx context.Context, req ports.ActionRequest) (any, error) {
	if m.profile.RevisionsCollection == "" {
		return nil, fmt.Errorf("%w: revisionsCollection is not configured in content profile", domain.ErrValidation)
	}
	var in struct {
		RecordID   string `json:"recordId"`
		PageID     string `json:"pageId"`
		RevisionID string `json:"revisionId"`
		Version    int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil {
		return nil, fmt.Errorf("%w: invalid rollback payload", domain.ErrValidation)
	}
	id := resolveID(in.RecordID, in.PageID)
	if id == "" || strings.TrimSpace(in.RevisionID) == "" {
		return nil, fmt.Errorf("%w: recordId and revisionId are required", domain.ErrValidation)
	}
	rec, err := m.svc.GetRecord(ctx, req.Principal, req.DatasetID, m.profile.ContentCollection, id)
	if err != nil {
		return nil, err
	}
	rev, err := m.svc.GetRecord(ctx, req.Principal, req.DatasetID, m.profile.RevisionsCollection, in.RevisionID)
	if err != nil {
		return nil, err
	}
	if fmt.Sprint(rev.Data[m.profile.RevisionContentRefField]) != id {
		return nil, fmt.Errorf("%w: revision %q does not belong to record %q", domain.ErrValidation, in.RevisionID, id)
	}
	patch := map[string]any{
		m.profile.SlugField:   rev.Data[m.profile.SlugField],
		m.profile.LocaleField: rev.Data[m.profile.LocaleField],
		m.profile.TitleField:  rev.Data[m.profile.TitleField],
		m.profile.BodyField:   rev.Data[m.profile.BodyField],
		m.profile.StatusField: rev.Data[m.profile.StatusField],
	}
	expected := in.Version
	if expected == 0 {
		expected = rec.Version
	}
	updated, err := m.svc.PatchRecord(ctx, req.Principal, req.DatasetID, m.profile.ContentCollection, id, patch, expected)
	if err != nil {
		return nil, err
	}
	if err := m.recordRevision(ctx, req.Principal, req.DatasetID, updated); err != nil {
		return nil, err
	}
	m.enqueueEvent(ctx, req.DatasetID, "cms.content.rolled_back", map[string]any{
		"collection": m.profile.ContentCollection,
		"recordId":   updated.ID,
		"revisionId": in.RevisionID,
		"version":    updated.Version,
	})
	return updated, nil
}

func (m *Module) handleSlugRename(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		RecordID       string `json:"recordId"`
		PageID         string `json:"pageId"`
		NewSlug        string `json:"newSlug"`
		CreateRedirect *bool  `json:"createRedirect"`
		Version        int64  `json:"version"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil {
		return nil, fmt.Errorf("%w: invalid slug.rename payload", domain.ErrValidation)
	}
	id := resolveID(in.RecordID, in.PageID)
	if id == "" || strings.TrimSpace(in.NewSlug) == "" {
		return nil, fmt.Errorf("%w: recordId and newSlug are required", domain.ErrValidation)
	}
	rec, err := m.svc.GetRecord(ctx, req.Principal, req.DatasetID, m.profile.ContentCollection, id)
	if err != nil {
		return nil, err
	}
	oldSlug := NormalizeSlug(fmt.Sprint(rec.Data[m.profile.SlugField]))
	newSlug := NormalizeSlug(in.NewSlug)
	locale := fmt.Sprint(rec.Data[m.profile.LocaleField])
	if oldSlug == newSlug {
		return rec, nil
	}

	wantRedirect := m.profile.RedirectsCollection != "" && (in.CreateRedirect == nil || *in.CreateRedirect)
	if wantRedirect {
		if err := m.checkRedirectLoop(ctx, req.Principal, req.DatasetID, locale, oldSlug, newSlug); err != nil {
			return nil, err
		}
	}

	expected := in.Version
	if expected == 0 {
		expected = rec.Version
	}
	updated, err := m.svc.PatchRecord(ctx, req.Principal, req.DatasetID, m.profile.ContentCollection, id, map[string]any{
		m.profile.SlugField: newSlug,
	}, expected)
	if err != nil {
		return nil, err
	}
	if wantRedirect {
		_, err := m.svc.CreateRecord(ctx, req.Principal, req.DatasetID, m.profile.RedirectsCollection, "", map[string]any{
			m.profile.LocaleField:       locale,
			m.profile.RedirectFromField: oldSlug,
			m.profile.RedirectToField:   newSlug,
			m.profile.RedirectCodeField: 301,
		})
		if err != nil {
			return nil, err
		}
	}
	m.enqueueEvent(ctx, req.DatasetID, "cms.slug.renamed", map[string]any{
		"collection": m.profile.ContentCollection,
		"recordId":   updated.ID,
		"locale":     locale,
		"oldSlug":    oldSlug,
		"newSlug":    newSlug,
	})
	return updated, nil
}

func (m *Module) checkRedirectLoop(ctx context.Context, p domain.Principal, datasetID, locale, fromSlug, toSlug string) error {
	redirects, err := m.svc.ListRecords(ctx, p, datasetID, m.profile.RedirectsCollection)
	if err != nil {
		return err
	}
	nextBySlug := map[string]string{fromSlug: toSlug}
	for _, r := range redirects {
		if fmt.Sprint(r.Data[m.profile.LocaleField]) != locale {
			continue
		}
		f := NormalizeSlug(fmt.Sprint(r.Data[m.profile.RedirectFromField]))
		t := NormalizeSlug(fmt.Sprint(r.Data[m.profile.RedirectToField]))
		if f != fromSlug {
			nextBySlug[f] = t
		}
	}
	visited := map[string]bool{fromSlug: true}
	cur := toSlug
	for hops := 0; hops < 32; hops++ {
		if visited[cur] {
			return fmt.Errorf("%w: %w (%s -> %s)", domain.ErrValidation, ErrRedirectLoop, fromSlug, toSlug)
		}
		visited[cur] = true
		nxt, ok := nextBySlug[cur]
		if !ok {
			return nil
		}
		cur = nxt
	}
	return fmt.Errorf("%w: %w (hop limit exceeded)", domain.ErrValidation, ErrRedirectLoop)
}

func (m *Module) handleResolveRoute(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		Locale string `json:"locale"`
		Slug   string `json:"slug"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || strings.TrimSpace(in.Locale) == "" {
		return nil, fmt.Errorf("%w: locale and slug are required", domain.ErrValidation)
	}
	slug := NormalizeSlug(in.Slug)

	// 1. Redirects take precedence when configured.
	if m.profile.RedirectsCollection != "" {
		redirects, err := m.svc.ListRecords(ctx, req.Principal, req.DatasetID, m.profile.RedirectsCollection)
		if err != nil {
			return nil, err
		}
		for _, r := range redirects {
			if fmt.Sprint(r.Data[m.profile.LocaleField]) == in.Locale &&
				NormalizeSlug(fmt.Sprint(r.Data[m.profile.RedirectFromField])) == slug {
				code := 301
				if c, ok := asInt(r.Data[m.profile.RedirectCodeField]); ok && c >= 300 && c < 400 {
					code = c
				}
				return RouteResolution{
					Kind:       "redirect",
					StatusCode: code,
					Locale:     in.Locale,
					Slug:       slug,
					RedirectTo: NormalizeSlug(fmt.Sprint(r.Data[m.profile.RedirectToField])),
				}, nil
			}
		}
	}

	// 2. Published content records.
	records, err := m.svc.ListRecords(ctx, req.Principal, req.DatasetID, m.profile.ContentCollection)
	if err != nil {
		return nil, err
	}
	for i := range records {
		r := records[i]
		if fmt.Sprint(r.Data[m.profile.LocaleField]) == in.Locale &&
			NormalizeSlug(fmt.Sprint(r.Data[m.profile.SlugField])) == slug &&
			fmt.Sprint(r.Data[m.profile.StatusField]) == StatusPublished {
			return RouteResolution{
				Kind:       "page",
				StatusCode: 200,
				Locale:     in.Locale,
				Slug:       slug,
				Page:       &r,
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
	if m.profile.NavigationCollection == "" {
		return nil, fmt.Errorf("%w: navigationCollection is not configured in content profile", domain.ErrValidation)
	}
	var in struct {
		Locale string `json:"locale"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || strings.TrimSpace(in.Locale) == "" {
		return nil, fmt.Errorf("%w: locale is required", domain.ErrValidation)
	}
	items, err := m.svc.ListRecords(ctx, req.Principal, req.DatasetID, m.profile.NavigationCollection)
	if err != nil {
		return nil, err
	}
	byParent := map[string][]NavNode{}
	for _, it := range items {
		if fmt.Sprint(it.Data[m.profile.LocaleField]) != in.Locale {
			continue
		}
		parent := ""
		if p, ok := it.Data[m.profile.NavParentField]; ok && p != nil {
			parent = strings.TrimSpace(fmt.Sprint(p))
		}
		order, _ := asInt(it.Data[m.profile.NavOrderField])
		byParent[parent] = append(byParent[parent], NavNode{
			ID:    it.ID,
			Label: fmt.Sprint(it.Data[m.profile.NavLabelField]),
			Href:  fmt.Sprint(it.Data[m.profile.NavHrefField]),
			Order: order,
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

func (m *Module) recordRevision(ctx context.Context, p domain.Principal, datasetID string, rec domain.Record) error {
	revID := fmt.Sprintf("rev_%s_v%d", rec.ID, rec.Version)
	_, err := m.svc.CreateRecord(ctx, p, datasetID, m.profile.RevisionsCollection, revID, map[string]any{
		m.profile.RevisionContentRefField: rec.ID,
		m.profile.RevisionVersionField:    int(rec.Version),
		m.profile.StatusField:             fmt.Sprint(rec.Data[m.profile.StatusField]),
		m.profile.SlugField:               fmt.Sprint(rec.Data[m.profile.SlugField]),
		m.profile.LocaleField:             fmt.Sprint(rec.Data[m.profile.LocaleField]),
		m.profile.TitleField:              fmt.Sprint(rec.Data[m.profile.TitleField]),
		m.profile.BodyField:               fmt.Sprint(rec.Data[m.profile.BodyField]),
		m.profile.RevisionRecordedAtField: time.Now().UTC().Format(time.RFC3339Nano),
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
