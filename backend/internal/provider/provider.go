// Package provider is the only place that knows about device brands.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Provider is one connection to a brand. Each home's connection has its own.
type Provider interface {
	// Discover lists what the connection can control.
	Discover(ctx context.Context) ([]Discovered, error)
	// Execute passes a command on. No error means it was accepted, not that
	// the device has changed: that arrives through Subscribe.
	Execute(ctx context.Context, externalID string, c Command) error
	// Subscribe reports every change, including ones made outside the app.
	Subscribe(ctx context.Context) (<-chan StateEvent, error)
}

// ErrOffline means the device cannot be reached.
var ErrOffline = errors.New("device is offline")

type Discovered struct {
	ExternalID   string // the brand's own name for the device
	Type         string
	Name         string
	Capabilities []string
	Options      map[string][]string // for example the modes an AC has
	State        map[string]json.RawMessage
}

type Command struct {
	Capability string          `json:"capability"`
	Value      json.RawMessage `json:"value"`
}

type StateEvent struct {
	ExternalID string
	Online     bool
	State      map[string]json.RawMessage // only what changed
}

// SimMode makes the simulator misbehave on purpose.
type SimMode string

const (
	SimNormal  SimMode = "normal"
	SimSilent  SimMode = "silent"  // accepts commands, then never reports back
	SimOffline SimMode = "offline" // cannot be reached
)

func (m SimMode) Valid() bool { return m == SimNormal || m == SimSilent || m == SimOffline }

const (
	simMinDelay = 100 * time.Millisecond
	simMaxDelay = 400 * time.Millisecond
)
