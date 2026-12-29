package cms

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/ports"
)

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

func (m *Module) handleResolveRoute(ctx context.Context, req ports.ActionRequest) (any, error) {
	var in struct {
		Locale string `json:"locale"`
		Slug   string `json:"slug"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil || strings.TrimSpace(in.Locale) == "" {
		return nil, fmt.Errorf("%w: locale and slug are required", domain.ErrValidation)
	}
	slug := NormalizeSlug(in.Slug)

	// 1. The live owner of the path wins over any redirect.
	owner, ok, err := m.pathOwner(ctx, req.Principal, req.DatasetID, in.Locale, slug, "")
	if err != nil {
		return nil, err
	}
	if ok {
		return RouteResolution{
			Kind:       "page",
			StatusCode: 200,
			Locale:     in.Locale,
			Slug:       slug,
			Page:       &owner,
		}, nil
	}

	// 2. Redirects apply only to paths no live page owns.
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
