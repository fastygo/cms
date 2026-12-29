package cms

import (
	"context"
	"fmt"

	"github.com/fastygo/server/pkg/domain"
)

// pathOwner returns the published record that owns the public path locale/slug.
// Every routing and redirect decision goes through this lookup.
func (m *Module) pathOwner(ctx context.Context, p domain.Principal, datasetID, locale, rawSlug, excludeID string) (domain.Record, bool, error) {
	norm := NormalizeSlug(rawSlug)
	records, err := m.find(ctx, p, datasetID, m.profile.ContentCollection, indexPublishedSlug, locale, norm)
	if err != nil {
		return domain.Record{}, false, err
	}
	for _, r := range records {
		if r.ID == excludeID || !m.isPublished(r) {
			continue
		}
		if fmt.Sprint(r.Data[m.profile.LocaleField]) == locale && NormalizeSlug(fmt.Sprint(r.Data[m.profile.SlugField])) == norm {
			return r, true, nil
		}
	}
	return domain.Record{}, false, nil
}

func (m *Module) isPublished(r domain.Record) bool {
	return fmt.Sprint(r.Data[m.profile.StatusField]) == StatusPublished
}

// ownsPath reports whether rec is the current owner of its public path.
func (m *Module) ownsPath(ctx context.Context, p domain.Principal, datasetID string, rec domain.Record) (bool, error) {
	if !m.isPublished(rec) {
		return false, nil
	}
	owner, ok, err := m.pathOwner(ctx, p, datasetID, fmt.Sprint(rec.Data[m.profile.LocaleField]), fmt.Sprint(rec.Data[m.profile.SlugField]), "")
	return ok && owner.ID == rec.ID, err
}

// checkPathFree fails when another published record owns locale/slug.
func (m *Module) checkPathFree(ctx context.Context, p domain.Principal, datasetID, id, locale, rawSlug string) error {
	owner, taken, err := m.pathOwner(ctx, p, datasetID, locale, rawSlug, id)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("%w: published slug %q already exists for locale %q (record %q)", domain.ErrDuplicate, NormalizeSlug(rawSlug), locale, owner.ID)
	}
	return nil
}

// claimPath reserves locale/slug for the record id that is about to be published there.
func (m *Module) claimPath(ctx context.Context, p domain.Principal, datasetID, id, locale, rawSlug string) error {
	if err := m.checkPathFree(ctx, p, datasetID, id, locale, rawSlug); err != nil {
		return err
	}
	return m.clearRedirects(ctx, p, datasetID, locale, rawSlug)
}
