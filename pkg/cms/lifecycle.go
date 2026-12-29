package cms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/ports"
)

const (
	StatusDraft     = "draft"
	StatusInReview  = "in_review"
	StatusScheduled = "scheduled"
	StatusPublished = "published"
	StatusArchived  = "archived"
)

var (
	ErrInvalidTransition = errors.New("invalid content status transition")
	ErrRedirectLoop      = errors.New("redirect loop detected")
)

var allowedTransitions = map[string]map[string]bool{
	StatusDraft: {
		StatusInReview:  true,
		StatusScheduled: true,
		StatusPublished: true,
		StatusArchived:  true,
	},
	StatusInReview: {
		StatusDraft:     true,
		StatusScheduled: true,
		StatusPublished: true,
		StatusArchived:  true,
	},
	StatusScheduled: {
		StatusDraft:     true,
		StatusPublished: true,
		StatusArchived:  true,
	},
	StatusPublished: {
		StatusDraft:    true,
		StatusArchived: true,
	},
	StatusArchived: {
		StatusDraft: true,
	},
}

// CanTransition returns true if moving from -> to is permitted by ADR-0002.
func CanTransition(from, to string) bool {
	next, ok := allowedTransitions[from]
	if !ok {
		return false
	}
	return next[to]
}

// ValidateTransition returns a typed error when a content status transition is disallowed.
func ValidateTransition(from, to string) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("%w: %w (%s -> %s)", domain.ErrValidation, ErrInvalidTransition, from, to)
	}
	return nil
}

// NormalizeSlug produces a deterministic lowercase slash-prefixed path slug.
func NormalizeSlug(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.Trim(s, "/")
	if s == "" {
		return "/"
	}
	return "/" + s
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
	var updated domain.Record
	err := m.svc.Atomic(ctx, func(txCtx context.Context) error {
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
			if err := m.claimPath(txCtx, p, datasetID, id, locale, slug); err != nil {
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
	err := m.svc.Atomic(ctx, func(txCtx context.Context) error {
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
		if m.isPublished(rev) {
			locale, slug := fmt.Sprint(rev.Data[m.profile.LocaleField]), fmt.Sprint(rev.Data[m.profile.SlugField])
			if err := m.claimPath(txCtx, req.Principal, req.DatasetID, id, locale, slug); err != nil {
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
