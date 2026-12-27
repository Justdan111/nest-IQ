package provider

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

var turnOn = Command{Capability: "power", Value: json.RawMessage("true")}

func TestSimReportsTheNewStateAfterADelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sim := NewSim(SimNormal)
		events, _ := sim.Subscribe(t.Context())
		start := time.Now()
		if err := sim.Execute(t.Context(), "light-1", turnOn); err != nil {
			t.Fatal(err)
		}
		e := <-events
		if e.ExternalID != "light-1" || !e.Online || string(e.State["power"]) != "true" {
			t.Errorf("got %+v", e)
		}
		if took := time.Since(start); took < simMinDelay || took > simMaxDelay {
			t.Errorf("took %s", took)
		}
	})
}

func TestSimOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sim := NewSim(SimOffline)
		events, _ := sim.Subscribe(t.Context())
		if err := sim.Execute(t.Context(), "light-1", turnOn); !errors.Is(err, ErrOffline) {
			t.Errorf("got %v", err)
		}
		if e := <-events; e.Online || e.State != nil {
			t.Errorf("got %+v", e)
		}
	})
}

func TestSimSilentNeverReports(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sim := NewSim(SimSilent)
		events, _ := sim.Subscribe(t.Context())
		if err := sim.Execute(t.Context(), "light-1", turnOn); err != nil {
			t.Fatal(err)
		}
		select {
		case e := <-events:
			t.Errorf("got %+v", e)
		case <-time.After(time.Hour):
		}
	})
}

func TestSimStopsWhenCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := NewSim(SimNormal).Execute(ctx, "light-1", turnOn); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	})
}
