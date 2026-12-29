package cms

import (
	"context"
	"fmt"
	"strings"

	"github.com/fastygo/server/pkg/domain"
	"github.com/fastygo/server/pkg/ports"
	"github.com/fastygo/server/pkg/service"
)

var _ ports.Module = (*Module)(nil)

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
