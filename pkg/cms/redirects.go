package cms

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/ports"
)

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
	err := m.svc.Atomic(ctx, func(txCtx context.Context) error {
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
		owner, err := m.ownsPath(txCtx, req.Principal, req.DatasetID, rec)
		if err != nil {
			return err
		}
		live := m.isPublished(rec)
		if live {
			if err := m.checkPathFree(txCtx, req.Principal, req.DatasetID, id, locale, newSlug); err != nil {
				return err
			}
		}
		// Only the owner of the old public path may leave a redirect behind.
		wantRedirect := owner && m.profile.RedirectsCollection != "" && (in.CreateRedirect == nil || *in.CreateRedirect)
		if wantRedirect {
			if err := m.checkRedirectLoop(txCtx, req.Principal, req.DatasetID, locale, oldSlug, newSlug); err != nil {
				return err
			}
			if err := m.clearRedirects(txCtx, req.Principal, req.DatasetID, locale, oldSlug); err != nil {
				return err
			}
		}
		if live {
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
