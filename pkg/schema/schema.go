package schema

import (
	"encoding/json"

	"github.com/fastygo/server/pkg/entity"
)

const (
	CollectionPages      = "pages"
	CollectionRevisions  = "revisions"
	CollectionRedirects  = "redirects"
	CollectionNavigation = "navigation"
	CollectionMediaRefs  = "media_refs"
)

// DefaultEntityModel returns the canonical Entity v3 schema for fastygo/cms.
func DefaultEntityModel() json.RawMessage {
	return json.RawMessage(`{
  "$schema": "urn:smarty-cab:entity:3",
  "version": 3,
  "name": "fastygo-cms",
  "collections": [
    {
      "name": "pages",
      "fields": [
        {"name": "slug", "type": "string", "required": true},
        {"name": "locale", "type": "string", "required": true},
        {"name": "title", "type": "string", "required": true},
        {"name": "body", "type": "string"},
        {"name": "status", "type": "string", "required": true},
        {"name": "publishedAt", "type": "string"},
        {"name": "template", "type": "string"}
      ]
    },
    {
      "name": "revisions",
      "fields": [
        {"name": "pageId", "type": "string", "required": true},
        {"name": "pageVersion", "type": "integer", "required": true},
        {"name": "status", "type": "string", "required": true},
        {"name": "slug", "type": "string", "required": true},
        {"name": "locale", "type": "string", "required": true},
        {"name": "title", "type": "string", "required": true},
        {"name": "body", "type": "string"},
        {"name": "recordedAt", "type": "string", "required": true}
      ]
    },
    {
      "name": "redirects",
      "fields": [
        {"name": "locale", "type": "string", "required": true},
        {"name": "fromSlug", "type": "string", "required": true},
        {"name": "toSlug", "type": "string", "required": true},
        {"name": "code", "type": "integer", "required": true}
      ]
    },
    {
      "name": "navigation",
      "fields": [
        {"name": "locale", "type": "string", "required": true},
        {"name": "label", "type": "string", "required": true},
        {"name": "href", "type": "string", "required": true},
        {"name": "parentId", "type": "string"},
        {"name": "order", "type": "integer", "required": true}
      ]
    },
    {
      "name": "media_refs",
      "fields": [
        {"name": "digest", "type": "string", "required": true},
        {"name": "mime", "type": "string", "required": true},
        {"name": "sizeBytes", "type": "integer", "required": true},
        {"name": "width", "type": "integer"},
        {"name": "height", "type": "integer"},
        {"name": "alt", "type": "string"}
      ]
    }
  ]
}`)
}

// ParseAndValidate validates the default CMS schema through fastygo/server's Entity v3 Gate.
func ParseAndValidate() (entity.Model, string, error) {
	return entity.NewGate().ParseAndValidate(DefaultEntityModel())
}
