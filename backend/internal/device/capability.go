package device

import (
	"bytes"
	"encoding/json"
	"slices"
)

// validate checks a command against what the device can do and returns the
// value in one standard form, so equal values are equal bytes. Phase 3 adds
// the other capabilities here.
func validate(capabilities []string, capability string, value json.RawMessage) (json.RawMessage, error) {
	if !slices.Contains(capabilities, capability) {
		return nil, ErrUnsupported
	}
	value = bytes.TrimSpace(value)
	switch capability {
	case "power":
		if on := string(value); on == "true" || on == "false" {
			return value, nil
		}
	}
	return nil, ErrUnsupported
}
