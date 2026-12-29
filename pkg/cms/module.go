package cms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

func (m *Module) ensurePublishedSlugUnique(ctx context.Context, p domain.Principal, datasetID, excludeID, locale, rawSlug string) error {
	norm := NormalizeSlug(rawSlug)
	records, err := m.find(ctx, p, datasetID, m.profile.ContentCollection, indexPublishedSlug, locale, norm)
	if err != nil {
		return err
	}
	for _, r := range records {
		if r.ID == excludeID {
			continue
		}
		if fmt.Sprint(r.Data[m.profile.StatusField]) != StatusPublished {
			continue
		}
		if fmt.Sprint(r.Data[m.profile.LocaleField]) == locale &&
			NormalizeSlug(fmt.Sprint(r.Data[m.profile.SlugField])) == norm {
			return fmt.Errorf("%w: published slug %q already exists for locale %q (record %q)", domain.ErrDuplicate, norm, locale, r.ID)
		}
	}
	return nil
}

// clearRedirects removes redirects that would shadow a page published at slug.
func (m *Module) clearRedirects(ctx context.Context, p domain.Principal, datasetID, locale, rawSlug string) error {
	rc := m.profile.RedirectsCollection
	if rc == "" {
		return nil
	}
	norm := NormalizeSlug(rawSlug)
	redirects, err := m.find(ctx, p, datasetID, rc, indexRedirectFrom, locale, norm)
	if err != nil {
		return err
	}
	for _, r := range redirects {
		if fmt.Sprint(r.Data[m.profile.LocaleField]) == locale && NormalizeSlug(fmt.Sprint(r.Data[m.profile.RedirectFromField])) == norm {
			if _, err := m.svc.DeleteRecord(ctx, p, datasetID, rc, r.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Module) transitionRecord(ctx context.Context, p domain.Principal, datasetID, id, targetStatus string, expectedVersion int64) (domain.Record, error) {
	var updated domain.Record
	err := m.svc.WithinTx(ctx, func(txCtx context.Context) error {
		rec, err := m.svc.GetRecord(txCtx, p, datasetID, m.profile.ContentCollection, id)
		if err != nil {
			return err
		}
		curStatus := fmt.Sprint(rec.Data[m.profile.StatusField])
		if err := ValidateTransition(curStatus, targetStatus); err != nil {
			return err
		}
		patch := map[string]any{
			m.profile.StatusField: targetStatus,
		}
		if targetStatus == StatusPublished {
			locale := fmt.Sprint(rec.Data[m.profile.LocaleField])
			slug := fmt.Sprint(rec.Data[m.profile.SlugField])
			if err := m.ensurePublishedSlugUnique(txCtx, p, datasetID, id, locale, slug); err != nil {
				return err
			}
			if err := m.clearRedirects(txCtx, p, datasetID, locale, slug); err != nil {
				return err
			}
			patch[m.profile.PublishedAtField] = time.Now().UTC().Format(time.RFC3339Nano)
		}
		exp := expectedVersion
		if exp == 0 {
			exp = rec.Version
		}
		upd, err := m.svc.PatchRecord(txCtx, p, datasetID, m.profile.ContentCollection, id, patch, exp)
		if err != nil {
			return err
		}
		if m.profile.RevisionsCollection != "" {
			if err := m.recordRevision(txCtx, p, datasetID, upd); err != nil {
				return err
			}
		}
		topic := "cms.content.transitioned"
		if targetStatus == StatusPublished {
			topic = "cms.content.published"
		} else if curStatus == StatusPublished && targetStatus == StatusDraft {
			topic = "cms.content.unpublished"
		}
		if err := m.enqueueEvent(txCtx, datasetID, topic, map[string]any{
			"collection": m.profile.ContentCollection,
			"recordId":   upd.ID,
			"version":    upd.Version,
			"fromStatus": curStatus,
			"toStatus":   targetStatus,
		}); err != nil {
			return err
		}
		updated = upd
		return nil
	})
	return updated, err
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
	var updated domain.Record
	err := m.svc.WithinTx(ctx, func(txCtx context.Context) error {
		rec, err := m.svc.GetRecord(txCtx, req.Principal, req.DatasetID, m.profile.ContentCollection, id)
		if err != nil {
			return err
		}
		rev, err := m.svc.GetRecord(txCtx, req.Principal, req.DatasetID, m.profile.RevisionsCollection, in.RevisionID)
		if err != nil {
			return err
		}
		if fmt.Sprint(rev.Data[m.profile.RevisionContentRefField]) != id {
			return fmt.Errorf("%w: revision %q does not belong to record %q", domain.ErrValidation, in.RevisionID, id)
		}
		if fmt.Sprint(rev.Data[m.profile.StatusField]) == StatusPublished {
			locale, slug := fmt.Sprint(rev.Data[m.profile.LocaleField]), fmt.Sprint(rev.Data[m.profile.SlugField])
			if err := m.ensurePublishedSlugUnique(txCtx, req.Principal, req.DatasetID, id, locale, slug); err != nil {
				return err
			}
			if err := m.clearRedirects(txCtx, req.Principal, req.DatasetID, locale, slug); err != nil {
				return err
			}
		}
		patch := map[string]any{
			m.profile.SlugField:   rev.Data[m.profile.SlugField],
			m.profile.LocaleField: rev.Data[m.profile.LocaleField],
			m.profile.TitleField:  rev.Data[m.profile.TitleField],
			m.profile.BodyField:   rev.Data[m.profile.BodyField],
			m.profile.StatusField: rev.Data[m.profile.StatusField],
		}
		if f := m.profile.RevisionSnapshotField; f != "" {
			if snap, ok := rev.Data[f].(map[string]any); ok {
				model, err := m.svc.DatasetModel(txCtx, req.Principal, req.DatasetID)
				if err != nil {
					return err
				}
				col, _ := model.CollectionByName(m.profile.ContentCollection)
				patch = map[string]any{}
				for _, fd := range col.Fields {
					if v, ok := snap[fd.Name]; ok {
						patch[fd.Name] = v
					} else if _, had := rec.Data[fd.Name]; had && !fd.Required {
						patch[fd.Name] = nil
					}
				}
			}
		}
		expected := in.Version
		if expected == 0 {
			expected = rec.Version
		}
		upd, err := m.svc.PatchRecord(txCtx, req.Principal, req.DatasetID, m.profile.ContentCollection, id, patch, expected)
		if err != nil {
			return err
		}
		if err := m.recordRevision(txCtx, req.Principal, req.DatasetID, upd); err != nil {
			return err
		}
		if err := m.enqueueEvent(txCtx, req.DatasetID, "cms.content.rolled_back", map[string]any{
			"collection": m.profile.ContentCollection,
			"recordId":   upd.ID,
			"revisionId": in.RevisionID,
			"version":    upd.Version,
		}); err != nil {
			return err
		}
		updated = upd
		return nil
	})
	if err != nil {
		return nil, err
	}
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
	var updated domain.Record
	err := m.svc.WithinTx(ctx, func(txCtx context.Context) error {
		rec, err := m.svc.GetRecord(txCtx, req.Principal, req.DatasetID, m.profile.ContentCollection, id)
		if err != nil {
			return err
		}
		oldSlug := NormalizeSlug(fmt.Sprint(rec.Data[m.profile.SlugField]))
		newSlug := NormalizeSlug(in.NewSlug)
		locale := fmt.Sprint(rec.Data[m.profile.LocaleField])
		if oldSlug == newSlug {
			updated = rec
			return nil
		}
		if fmt.Sprint(rec.Data[m.profile.StatusField]) == StatusPublished {
			if err := m.ensurePublishedSlugUnique(txCtx, req.Principal, req.DatasetID, id, locale, newSlug); err != nil {
				return err
			}
		}
		wantRedirect := m.profile.RedirectsCollection != "" && (in.CreateRedirect == nil || *in.CreateRedirect)
		if wantRedirect {
			if err := m.checkRedirectLoop(txCtx, req.Principal, req.DatasetID, locale, oldSlug, newSlug); err != nil {
				return err
			}
		}
		if fmt.Sprint(rec.Data[m.profile.StatusField]) == StatusPublished {
			if err := m.clearRedirects(txCtx, req.Principal, req.DatasetID, locale, newSlug); err != nil {
				return err
			}
		}
		expected := in.Version
		if expected == 0 {
			expected = rec.Version
		}
		upd, err := m.svc.PatchRecord(txCtx, req.Principal, req.DatasetID, m.profile.ContentCollection, id, map[string]any{
			m.profile.SlugField: newSlug,
		}, expected)
		if err != nil {
			return err
		}
		if wantRedirect {
			_, err := m.svc.CreateRecord(txCtx, req.Principal, req.DatasetID, m.profile.RedirectsCollection, "", map[string]any{
				m.profile.LocaleField:       locale,
				m.profile.RedirectFromField: oldSlug,
				m.profile.RedirectToField:   newSlug,
				m.profile.RedirectCodeField: 301,
			})
			if err != nil {
				return err
			}
		}
		if err := m.enqueueEvent(txCtx, req.DatasetID, "cms.slug.renamed", map[string]any{
			"collection": m.profile.ContentCollection,
			"recordId":   upd.ID,
			"locale":     locale,
			"version":    upd.Version,
			"oldSlug":    oldSlug,
			"newSlug":    newSlug,
		}); err != nil {
			return err
		}
		updated = upd
		return nil
	})
	if err != nil {
		return nil, err
	}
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
		redirects, err := m.find(ctx, req.Principal, req.DatasetID, m.profile.RedirectsCollection, indexRedirectFrom, in.Locale, slug)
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
	records, err := m.find(ctx, req.Principal, req.DatasetID, m.profile.ContentCollection, indexPublishedSlug, in.Locale, slug)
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
	items, err := m.find(ctx, req.Principal, req.DatasetID, m.profile.NavigationCollection, indexNavLocale, in.Locale)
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
	revID := revisionID(rec.ID, rec.Version)
	data := map[string]any{
		m.profile.RevisionContentRefField: rec.ID,
		m.profile.RevisionVersionField:    int(rec.Version),
		m.profile.StatusField:             fmt.Sprint(rec.Data[m.profile.StatusField]),
		m.profile.SlugField:               fmt.Sprint(rec.Data[m.profile.SlugField]),
		m.profile.LocaleField:             fmt.Sprint(rec.Data[m.profile.LocaleField]),
		m.profile.TitleField:              fmt.Sprint(rec.Data[m.profile.TitleField]),
		m.profile.BodyField:               fmt.Sprint(rec.Data[m.profile.BodyField]),
		m.profile.RevisionRecordedAtField: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if f := m.profile.RevisionSnapshotField; f != "" {
		snap := make(map[string]any, len(rec.Data))
		for k, v := range rec.Data {
			snap[k] = v
		}
		data[f] = snap
	}
	_, err := m.svc.CreateRecord(ctx, p, datasetID, m.profile.RevisionsCollection, revID, data)
	return err
}

// revisionID stays within the 63-character record ID limit of every driver.
func revisionID(id string, version int64) string {
	rev := fmt.Sprintf("rev_%s_v%d", id, version)
	if len(rev) <= 63 {
		return rev
	}
	sum := sha256.Sum256([]byte(id))
	return fmt.Sprintf("rev_%s_v%d", hex.EncodeToString(sum[:16]), version)
}

func (m *Module) enqueueEvent(ctx context.Context, datasetID, topic string, payload map[string]any) error {
	if m.svc.Jobs() == nil {
		return nil
	}
	key := ""
	if v, ok := payload["version"]; ok {
		key = fmt.Sprintf("%s:%v:%v", topic, payload["recordId"], v)
	}
	return m.svc.PublishEvent(ctx, datasetID, topic, key, payload)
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
