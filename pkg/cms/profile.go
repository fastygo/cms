package cms

import (
	"fmt"
	"strings"

	"github.com/fastygo/server/pkg/domain"
)

// ContentProfile configures collection names and field keys for the schema-agnostic CMS module.
type ContentProfile struct {
	Name                 string
	ContentCollection    string
	RevisionsCollection  string // optional: empty disables auto-revisions & rollback
	RedirectsCollection  string // optional: empty disables redirect resolution & auto-301
	NavigationCollection string // optional: empty disables tree.build
	MediaRefsCollection  string // optional

	// Content record field keys.
	SlugField        string
	LocaleField      string
	TitleField       string
	BodyField        string
	StatusField      string
	PublishedAtField string

	// Revision record field keys.
	RevisionContentRefField string
	RevisionVersionField    string
	RevisionRecordedAtField string
	RevisionSnapshotField   string // optional json field holding the complete content record

	// Redirect record field keys.
	RedirectFromField string
	RedirectToField   string
	RedirectCodeField string

	// Navigation record field keys.
	NavLabelField  string
	NavHrefField   string
	NavParentField string
	NavOrderField  string
}

// DefaultProfile returns the standard site profile (pages, revisions, redirects, navigation, media_refs).
func DefaultProfile() ContentProfile {
	return ContentProfile{
		Name:                    "site",
		ContentCollection:       "pages",
		RevisionsCollection:     "revisions",
		RedirectsCollection:     "redirects",
		NavigationCollection:    "navigation",
		MediaRefsCollection:     "media_refs",
		SlugField:               "slug",
		LocaleField:             "locale",
		TitleField:              "title",
		BodyField:               "body",
		StatusField:             "status",
		PublishedAtField:        "publishedAt",
		RevisionContentRefField: "pageId",
		RevisionVersionField:    "pageVersion",
		RevisionRecordedAtField: "recordedAt",
		RevisionSnapshotField:   "snapshot",
		RedirectFromField:       "fromSlug",
		RedirectToField:         "toSlug",
		RedirectCodeField:       "code",
		NavLabelField:           "label",
		NavHrefField:            "href",
		NavParentField:          "parentId",
		NavOrderField:           "order",
	}
}

func (p ContentProfile) normalized() ContentProfile {
	if strings.TrimSpace(p.SlugField) == "" {
		p.SlugField = "slug"
	}
	if strings.TrimSpace(p.LocaleField) == "" {
		p.LocaleField = "locale"
	}
	if strings.TrimSpace(p.TitleField) == "" {
		p.TitleField = "title"
	}
	if strings.TrimSpace(p.BodyField) == "" {
		p.BodyField = "body"
	}
	if strings.TrimSpace(p.StatusField) == "" {
		p.StatusField = "status"
	}
	if strings.TrimSpace(p.PublishedAtField) == "" {
		p.PublishedAtField = "publishedAt"
	}
	if strings.TrimSpace(p.RevisionContentRefField) == "" {
		p.RevisionContentRefField = "pageId"
	}
	if strings.TrimSpace(p.RevisionVersionField) == "" {
		p.RevisionVersionField = "pageVersion"
	}
	if strings.TrimSpace(p.RevisionRecordedAtField) == "" {
		p.RevisionRecordedAtField = "recordedAt"
	}
	if strings.TrimSpace(p.RedirectFromField) == "" {
		p.RedirectFromField = "fromSlug"
	}
	if strings.TrimSpace(p.RedirectToField) == "" {
		p.RedirectToField = "toSlug"
	}
	if strings.TrimSpace(p.RedirectCodeField) == "" {
		p.RedirectCodeField = "code"
	}
	if strings.TrimSpace(p.NavLabelField) == "" {
		p.NavLabelField = "label"
	}
	if strings.TrimSpace(p.NavHrefField) == "" {
		p.NavHrefField = "href"
	}
	if strings.TrimSpace(p.NavParentField) == "" {
		p.NavParentField = "parentId"
	}
	if strings.TrimSpace(p.NavOrderField) == "" {
		p.NavOrderField = "order"
	}
	return p
}

// Validate checks minimal required ContentProfile fields fail-closed.
func (p ContentProfile) Validate() error {
	if strings.TrimSpace(p.ContentCollection) == "" {
		return fmt.Errorf("%w: content profile requires contentCollection", domain.ErrValidation)
	}
	return nil
}
