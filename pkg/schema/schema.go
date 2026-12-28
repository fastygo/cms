package schema

import (
	"encoding/json"

	"github.com/fastygo/server/pkg/entity"
)

// ParseAndValidate validates any custom or preset Entity v3 model through fastygo/server's Gate.
func ParseAndValidate(raw json.RawMessage) (entity.Model, string, error) {
	return entity.NewGate().ParseAndValidate(raw)
}
