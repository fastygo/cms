package cms

import (
	"context"
	"errors"

	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/entity"
	"github.com/fastygo/server/pkg/ports"
)

var _ ports.DatasetModule = (*Module)(nil)

const (
	indexPublishedSlug = "cms_published_slug"
	indexRedirectFrom  = "cms_redirect_from"
	indexNavLocale     = "cms_nav_locale"
)

var (
	textTypes = []string{"string", "text", "enum", "url"}
	timeTypes = []string{"string", "datetime", "timestamp"}
)

// Bind validates the profile against a dataset schema and declares guards and indexes.
func (m *Module) Bind(model entity.Model) (ports.ModuleBinding, error) {
	p := m.profile
	r := model.Require("cms profile " + p.Name)
	c := p.ContentCollection
	r.Collection(c).
		Field(c, p.SlugField, textTypes...).Field(c, p.LocaleField, textTypes...).
		Field(c, p.TitleField, textTypes...).Field(c, p.BodyField).
		Field(c, p.StatusField, textTypes...).Field(c, p.PublishedAtField, timeTypes...).
		Values(c, p.StatusField, StatusDraft, StatusInReview, StatusScheduled, StatusPublished, StatusArchived)
	if rc := p.RevisionsCollection; rc != "" {
		r.Collection(rc).
			Field(rc, p.RevisionContentRefField, "string", "relation", "ulid").
			Field(rc, p.RevisionVersionField, "integer", "number").
			Field(rc, p.RevisionRecordedAtField, timeTypes...).
			Field(rc, p.StatusField, textTypes...).Field(rc, p.SlugField, textTypes...).
			Field(rc, p.LocaleField, textTypes...).Field(rc, p.TitleField, textTypes...).
			Field(rc, p.BodyField, "string", "text").
			Field(rc, p.RevisionSnapshotField, "json").
			Writable(rc, p.RevisionContentRefField, p.RevisionVersionField, p.RevisionRecordedAtField,
				p.StatusField, p.SlugField, p.LocaleField, p.TitleField, p.BodyField, p.RevisionSnapshotField)
		content, _ := model.CollectionByName(c)
		revs, _ := model.CollectionByName(rc)
		if f, ok := revs.FieldByName(p.RevisionSnapshotField); ok && content.HasPII() {
			r.Check(revs.PII || f.IsPII(), "snapshot field %q in %q must be marked pii", f.Name, rc)
		}
	}
	if rc := p.RedirectsCollection; rc != "" {
		r.Collection(rc).
			Field(rc, p.LocaleField, textTypes...).Field(rc, p.RedirectFromField, textTypes...).
			Field(rc, p.RedirectToField, textTypes...).Field(rc, p.RedirectCodeField, "integer", "number").
			Writable(rc, p.LocaleField, p.RedirectFromField, p.RedirectToField, p.RedirectCodeField)
	}
	if nc := p.NavigationCollection; nc != "" {
		r.Collection(nc).
			Field(nc, p.LocaleField, textTypes...).Field(nc, p.NavLabelField).Field(nc, p.NavHrefField).
			Field(nc, p.NavParentField).Field(nc, p.NavOrderField, "integer", "number")
	}
	r.Collection(p.MediaRefsCollection)
	if err := r.Err(); err != nil {
		return ports.ModuleBinding{}, err
	}

	published := map[string]string{p.StatusField: StatusPublished}
	b := ports.ModuleBinding{
		Guards: []ports.WriteGuard{{Collection: c, Fields: map[string]ports.FieldGuard{
			p.StatusField:      {Initial: []string{StatusDraft}},
			p.PublishedAtField: {},
			p.SlugField:        {LockedWhen: published},
			p.LocaleField:      {LockedWhen: published},
		}}},
		Indexes: []domain.IndexSpec{{
			Name: indexPublishedSlug, Collection: c, Fields: []string{p.LocaleField, p.SlugField},
			Normalize: map[string]string{p.SlugField: domain.NormalizePath}, Unique: true, Where: published,
		}},
	}
	if p.RevisionsCollection != "" {
		b.Guards = append(b.Guards, ports.WriteGuard{Collection: p.RevisionsCollection, Managed: true})
	}
	if p.RedirectsCollection != "" {
		b.Indexes = append(b.Indexes, domain.IndexSpec{
			Name: indexRedirectFrom, Collection: p.RedirectsCollection, Fields: []string{p.LocaleField, p.RedirectFromField},
			Normalize: map[string]string{p.RedirectFromField: domain.NormalizePath},
		})
	}
	if p.NavigationCollection != "" {
		b.Indexes = append(b.Indexes, domain.IndexSpec{Name: indexNavLocale, Collection: p.NavigationCollection, Fields: []string{p.LocaleField}})
	}
	return b, nil
}

// find uses a mounted index and falls back to the whole collection when the module is not mounted.
// Callers still filter the result.
func (m *Module) find(ctx context.Context, p domain.Principal, datasetID, collection, index string, values ...any) ([]domain.Record, error) {
	rows, err := m.svc.LookupIndex(ctx, p, datasetID, collection, index, values...)
	if errors.Is(err, domain.ErrNotFound) {
		return m.svc.ListRecords(ctx, p, datasetID, collection)
	}
	return rows, err
}
