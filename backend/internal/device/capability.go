package device

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
)

// validate checks a command against what the device can do and returns the
// value in one standard form, so equal values are equal bytes.
func validate(capabilities []string, options map[string][]string, capability string, value json.RawMessage) (json.RawMessage, error) {
	if !slices.Contains(capabilities, capability) {
		return nil, ErrUnsupported
	}
	value = bytes.TrimSpace(value)
	switch capability {
	case "power":
		if on := string(value); on == "true" || on == "false" {
			return value, nil
		}
	case "brightness":
		return wholeNumber(value, 1, 100) // off is power, not 0
	case "target_temp":
		return wholeNumber(value, 16, 30)
	case "mode":
		var mode string
		if json.Unmarshal(value, &mode) == nil && slices.Contains(options["mode"], mode) {
			return json.Marshal(mode)
		}
	}
	return nil, ErrUnsupported
}

func wholeNumber(value json.RawMessage, low, high int) (json.RawMessage, error) {
	n, err := strconv.Atoi(string(value))
	if err != nil || n < low || n > high {
		return nil, ErrUnsupported
	}
	return json.RawMessage(strconv.Itoa(n)), nil
}
