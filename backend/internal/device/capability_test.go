package device

import (
	"encoding/json"
	"testing"
)

func TestValidate(t *testing.T) {
	all := []string{"power", "brightness", "target_temp", "mode"}
	options := map[string][]string{"mode": {"cool", "fan"}}
	for _, tt := range []struct{ capability, value, want string }{
		{"power", " true ", "true"},
		{"brightness", "1", "1"}, {"brightness", "100", "100"}, {"brightness", "050", "50"},
		{"brightness", "0", ""}, {"brightness", "101", ""}, {"brightness", "50.5", ""}, {"brightness", `"50"`, ""},
		{"target_temp", "16", "16"}, {"target_temp", "30", "30"},
		{"target_temp", "15", ""}, {"target_temp", "31", ""}, {"target_temp", "null", ""},
		{"mode", `"cool"`, `"cool"`}, {"mode", `"\u0066an"`, `"fan"`},
		{"mode", `"heat"`, ""}, {"mode", `null`, ""}, {"mode", `["cool"]`, ""},
		{"locked", "false", ""},
	} {
		got, err := validate(all, options, tt.capability, json.RawMessage(tt.value))
		if string(got) != tt.want || (err == nil) != (tt.want != "") {
			t.Errorf("%s %s: got %q, %v", tt.capability, tt.value, got, err)
		}
	}
	if _, err := validate([]string{"power"}, options, "brightness", json.RawMessage("50")); err == nil {
		t.Error("accepted something this device cannot do")
	}
}
