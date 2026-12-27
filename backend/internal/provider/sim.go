package provider

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"time"
)

// Sim is a home full of pretend devices.
type Sim struct {
	mode   SimMode
	events chan StateEvent
}

// This line makes the compiler check that *Sim has every Provider method.
var _ Provider = (*Sim)(nil)

func NewSim(mode SimMode) *Sim {
	return &Sim{mode: mode, events: make(chan StateEvent, 16)}
}

func (s *Sim) Discover(context.Context) ([]Discovered, error) {
	return []Discovered{{
		ExternalID:   "light-1",
		Type:         "light",
		Name:         "Lamp",
		Capabilities: []string{"power"},
		State:        map[string]json.RawMessage{"power": json.RawMessage("false")},
	}}, nil
}

func (s *Sim) Subscribe(context.Context) (<-chan StateEvent, error) { return s.events, nil }

func (s *Sim) Execute(ctx context.Context, externalID string, c Command) error {
	if s.mode == SimSilent {
		return nil
	}
	select {
	case <-time.After(simMinDelay + rand.N(simMaxDelay-simMinDelay)):
	case <-ctx.Done():
		return ctx.Err()
	}

	event := StateEvent{ExternalID: externalID, Online: s.mode != SimOffline}
	if event.Online {
		event.State = map[string]json.RawMessage{c.Capability: c.Value}
	}
	select {
	case s.events <- event:
	case <-ctx.Done():
		return ctx.Err()
	}
	if !event.Online {
		return ErrOffline
	}
	return nil
}
