package cms

import (
	"errors"
	"fmt"
	"strings"

	"github.com/fastygo/server/pkg/domain"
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
