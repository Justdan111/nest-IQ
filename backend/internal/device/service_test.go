package device

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"nestiq/backend/internal/auth"
	"nestiq/backend/internal/provider"
	"nestiq/backend/internal/realtime"
	"nestiq/backend/internal/testdb"
)

// recorder stands in for the hub and keeps what would have been sent.
type recorder struct {
	events chan realtime.Event
}

func (r recorder) Publish(_ []uuid.UUID, e realtime.Event) { r.events <- e }

func (r recorder) next(t *testing.T, wantType string) realtime.Event {
	t.Helper()
	select {
	case e := <-r.events:
		if e.Type != wantType {
			t.Fatalf("got event %+v, want %s", e, wantType)
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatalf("no %s event", wantType)
		panic("unreachable")
	}
}

// fake is a provider whose behaviour each test decides.
type fake struct {
	events  chan provider.StateEvent
	execute func(ctx context.Context, f *fake, c provider.Command) error
}

func (f *fake) Discover(context.Context) ([]provider.Discovered, error) { return nil, nil }
func (f *fake) Subscribe(context.Context) (<-chan provider.StateEvent, error) {
	return f.events, nil
}
func (f *fake) Execute(ctx context.Context, _ string, c provider.Command) error {
	return f.execute(ctx, f, c)
}
func (f *fake) report(c provider.Command) {
	f.events <- provider.StateEvent{ExternalID: "light-1", Online: true, State: map[string]json.RawMessage{c.Capability: c.Value}}
}

type fixture struct {
	pool     *pgxpool.Pool
	service  *Service
	sent     recorder
	user     uuid.UUID
	deviceID uuid.UUID
}

func setup(t *testing.T, execute func(context.Context, *fake, provider.Command) error) *fixture {
	t.Helper()
	t.Parallel()
	pool := testdb.New(t)
	accounts, err := auth.NewService(pool, auth.NewTokens("0123456789abcdef0123456789abcdef"), func(uuid.UUID) {})
	if err != nil {
		t.Fatal(err)
	}
	session, err := accounts.Register(t.Context(), "Dan", "dan@example.com", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	sent := recorder{make(chan realtime.Event, 100)}
	f := &fake{events: make(chan provider.StateEvent, 10), execute: execute}
	service := NewService(slog.New(slog.NewTextHandler(io.Discard, nil)), pool, sent,
		func(string) (provider.Provider, error) { return f, nil })
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		service.Shutdown(ctx)
	})

	fx := &fixture{pool: pool, service: service, sent: sent, user: session.User.ID}
	if err := pool.QueryRow(t.Context(), "SELECT id FROM devices WHERE type = 'light'").Scan(&fx.deviceID); err != nil {
		t.Fatal(err)
	}
	return fx
}

func (fx *fixture) tap(t *testing.T, key, value string) Command {
	t.Helper()
	c, err := fx.service.Send(t.Context(), fx.user, fx.deviceID, key, "power", json.RawMessage(value))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	return c
}

func (fx *fixture) status(t *testing.T, id uuid.UUID) (status string, code *string) {
	t.Helper()
	if err := fx.pool.QueryRow(t.Context(), "SELECT status, error FROM commands WHERE id = $1", id).Scan(&status, &code); err != nil {
		t.Fatal(err)
	}
	return status, code
}

func works(_ context.Context, f *fake, c provider.Command) error { f.report(c); return nil }

func TestCommandSucceeds(t *testing.T) {
	fx := setup(t, works)
	c := fx.tap(t, "k1", "true")
	if c.Status != "pending" {
		t.Errorf("replied %+v", c)
	}
	state := fx.sent.next(t, "device.state")
	if string(state.State) != `{"power": true, "brightness": 100}` || *state.DeviceID != fx.deviceID || state.Version != 2 {
		t.Errorf("state event %s version %d", state.State, state.Version)
	}
	if r := fx.sent.next(t, "command.result"); r.Status != "done" || *r.CommandID != c.ID || r.Error != "" {
		t.Errorf("result %+v", r)
	}
	if status, code := fx.status(t, c.ID); status != "done" || code != nil {
		t.Errorf("saved as %s %v", status, code)
	}
}

func TestSameKeyRunsOnce(t *testing.T) {
	var mu sync.Mutex
	runs := 0
	fx := setup(t, func(_ context.Context, f *fake, c provider.Command) error {
		mu.Lock()
		runs++
		mu.Unlock()
		f.report(c)
		return nil
	})
	first := fx.tap(t, "same", "true")
	fx.sent.next(t, "device.state")
	fx.sent.next(t, "command.result")
	second := fx.tap(t, "same", "true")
	if second.ID != first.ID || second.Status != "done" {
		t.Errorf("second reply %+v", second)
	}
	mu.Lock()
	defer mu.Unlock()
	if runs != 1 {
		t.Errorf("ran %d times", runs)
	}
	_, err := fx.service.Send(t.Context(), fx.user, fx.deviceID, "same", "power", json.RawMessage("false"))
	if !errors.Is(err, ErrKeyReused) {
		t.Errorf("same key, other command: got %v", err)
	}
}

func TestQuickTapsEndOnTheLastOne(t *testing.T) {
	first := true
	fx := setup(t, func(_ context.Context, f *fake, c provider.Command) error {
		if first { // the first is slow, so running them together would reorder them
			first = false
			time.Sleep(200 * time.Millisecond)
		}
		f.report(c)
		return nil
	})
	for i, value := range []string{"true", "false", "true", "false"} {
		fx.tap(t, string(rune('a'+i)), value)
	}
	var last realtime.Event
	for range 4 {
		last = fx.sent.next(t, "device.state")
		fx.sent.next(t, "command.result")
	}
	var state struct{ Power bool }
	json.Unmarshal(last.State, &state)
	if state.Power || last.Version != 5 {
		t.Errorf("ended on %s version %d", last.State, last.Version)
	}
}

func TestSilentDeviceTimesOut(t *testing.T) {
	fx := setup(t, func(context.Context, *fake, provider.Command) error { return nil })
	fx.service.timeout = 200 * time.Millisecond
	c := fx.tap(t, "k1", "true")
	if r := fx.sent.next(t, "command.result"); r.Status != "failed" || r.Error != "timeout" {
		t.Errorf("result %+v", r)
	}
	if status, code := fx.status(t, c.ID); status != "failed" || code == nil || *code != "timeout" {
		t.Errorf("saved as %s %v", status, code)
	}
}

// Some brands block instead of returning. The deadline must reach them.
func TestStuckProviderTimesOut(t *testing.T) {
	fx := setup(t, func(ctx context.Context, _ *fake, _ provider.Command) error { <-ctx.Done(); return ctx.Err() })
	fx.service.timeout = 200 * time.Millisecond
	fx.tap(t, "k1", "true")
	if r := fx.sent.next(t, "command.result"); r.Error != "timeout" {
		t.Errorf("result %+v", r)
	}
}

func TestOfflineThenBack(t *testing.T) {
	offline := true
	fx := setup(t, func(_ context.Context, f *fake, c provider.Command) error {
		if offline {
			offline = false
			f.events <- provider.StateEvent{ExternalID: "light-1", Online: false}
			return provider.ErrOffline
		}
		f.report(c)
		return nil
	})
	fx.tap(t, "k1", "true")
	// These two come from different goroutines, so either may be first.
	got := map[string]realtime.Event{}
	for range 2 {
		select {
		case e := <-fx.sent.events:
			got[e.Type] = e
		case <-time.After(5 * time.Second):
			t.Fatalf("only got %v", got)
		}
	}
	if e, ok := got["device.online"]; !ok || *e.Online {
		t.Errorf("online event %+v", e)
	}
	if got["command.result"].Error != "offline" {
		t.Errorf("result %+v", got["command.result"])
	}

	fx.tap(t, "k2", "true")
	if e := fx.sent.next(t, "device.online"); !*e.Online {
		t.Error("did not come back online")
	}
	fx.sent.next(t, "device.state")
	fx.sent.next(t, "command.result")
}

// A light changed by hand, with no command from the app.
func TestChangeMadeOutsideTheApp(t *testing.T) {
	var brand *fake
	fx := setup(t, func(_ context.Context, f *fake, c provider.Command) error { brand = f; f.report(c); return nil })
	fx.tap(t, "k1", "true")
	fx.sent.next(t, "device.state")
	fx.sent.next(t, "command.result")
	brand.report(provider.Command{Capability: "power", Value: json.RawMessage("false")})
	fx.sent.next(t, "device.state")
	brand.events <- provider.StateEvent{ExternalID: "not-imported", Online: true, State: map[string]json.RawMessage{"power": json.RawMessage("true")}}
	brand.report(provider.Command{Capability: "power", Value: json.RawMessage("true")})
	if e := fx.sent.next(t, "device.state"); *e.DeviceID != fx.deviceID {
		t.Errorf("got %+v", e)
	}
}

func TestUnsupportedCommands(t *testing.T) {
	fx := setup(t, works)
	for name, tt := range map[string]struct{ capability, value string }{
		"unknown capability":   {"locked", "false"},
		"known, not on device": {"target_temp", "20"},
		"wrong type":           {"power", `"on"`},
		"null":                 {"power", "null"},
		"number":               {"power", "1"},
		"missing":              {"power", ""},
	} {
		_, err := fx.service.Send(t.Context(), fx.user, fx.deviceID, name, tt.capability, json.RawMessage(tt.value))
		if !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestCommandsLeftByACrashAreFailed(t *testing.T) {
	fx := setup(t, func(context.Context, *fake, provider.Command) error { return nil })
	c := fx.tap(t, "k1", "true") // still waiting, as if the server died here
	if err := fx.service.FailInterrupted(t.Context(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if status, _ := fx.status(t, c.ID); status != "pending" {
		t.Errorf("a newer command was touched: %s", status)
	}
	if err := fx.service.FailInterrupted(t.Context(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if status, code := fx.status(t, c.ID); status != "failed" || *code != "interrupted" {
		t.Errorf("saved as %s %v", status, code)
	}
}

func TestShutdownWaitsForRunningCommands(t *testing.T) {
	fx := setup(t, func(_ context.Context, f *fake, c provider.Command) error {
		time.Sleep(300 * time.Millisecond)
		f.report(c)
		return nil
	})
	c := fx.tap(t, "k1", "true")
	fx.service.Shutdown(t.Context())
	if status, _ := fx.status(t, c.ID); status != "done" {
		t.Errorf("saved as %s", status)
	}
}

// The simulator's AC, all the way through.
func TestAirConditioner(t *testing.T) {
	fx := setup(t, nil)
	fx.service.newProvider = func(string) (provider.Provider, error) { return provider.NewSim(provider.SimNormal), nil }
	if err := fx.pool.QueryRow(t.Context(), "SELECT id FROM devices WHERE type = 'ac'").Scan(&fx.deviceID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []provider.Command{
		{Capability: "target_temp", Value: json.RawMessage("19")},
		{Capability: "mode", Value: json.RawMessage(`"fan"`)},
	} {
		if _, err := fx.service.Send(t.Context(), fx.user, fx.deviceID, c.Capability, c.Capability, c.Value); err != nil {
			t.Fatal(err)
		}
	}
	fx.sent.next(t, "device.state")
	fx.sent.next(t, "command.result")
	last := fx.sent.next(t, "device.state")
	var state struct {
		Power      bool
		TargetTemp int `json:"target_temp"`
		Mode       string
	}
	json.Unmarshal(last.State, &state)
	if state.Power || state.TargetTemp != 19 || state.Mode != "fan" { // setting it up does not switch it on
		t.Errorf("got %s", last.State)
	}
	if r := fx.sent.next(t, "command.result"); r.Status != "done" {
		t.Errorf("result %+v", r)
	}
	if _, err := fx.service.Send(t.Context(), fx.user, fx.deviceID, "heat", "mode", json.RawMessage(`"heat"`)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a mode it does not have: got %v", err)
	}
}

// A real light changed by hand must show up before anyone uses the app.
func TestListenHearsRealDevicesFirst(t *testing.T) {
	fx := setup(t, works)
	if _, err := fx.pool.Exec(t.Context(), "UPDATE connections SET provider = 'cozylife'"); err != nil {
		t.Fatal(err)
	}
	brand := &fake{events: make(chan provider.StateEvent, 1)}
	fx.service.newProvider = func(string) (provider.Provider, error) { return brand, nil }
	if err := fx.service.Listen(t.Context()); err != nil {
		t.Fatal(err)
	}
	brand.report(provider.Command{Capability: "power", Value: json.RawMessage("true")})
	if e := fx.sent.next(t, "device.state"); *e.DeviceID != fx.deviceID {
		t.Errorf("got %+v", e)
	}
}
