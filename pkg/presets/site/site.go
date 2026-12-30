package site

import (
	"encoding/json"

	"github.com/fastygo/cms/pkg/cms"
)

const (
	CollectionPages      = "pages"
	CollectionRevisions  = "revisions"
	CollectionRedirects  = "redirects"
	CollectionNavigation = "navigation"
	CollectionMediaRefs  = "media_refs"
	CollectionCategories = "categories"
)

// Profile returns the ContentProfile wiring pkg/cms to the standard site schema.
func Profile() cms.ContentProfile {
	return cms.DefaultProfile()
}

// EntityModel returns the optional standard site Entity v3 schema.
func EntityModel() json.RawMessage {
	return json.RawMessage(`{
  "$schema": "urn:smarty-cab:entity:3",
  "version": 3,
  "name": "fastygo-cms-site",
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
        {"name": "template", "type": "string"},
        {"name": "categoryId", "type": "string"}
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
        {"name": "recordedAt", "type": "string", "required": true},
        {"name": "snapshot", "type": "json"}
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
      "name": "categories",
      "fields": [
        {"name": "slug", "type": "string", "required": true},
        {"name": "locale", "type": "string", "required": true},
        {"name": "title", "type": "string", "required": true},
        {"name": "parent", "type": "string"},
        {"name": "position", "type": "integer", "required": true}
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
