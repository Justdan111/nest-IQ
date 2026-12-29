package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// bulb is a pretend CozyLife light that answers over a real connection.
type bulb struct {
	mu     sync.Mutex
	id     string
	kind   string
	data   map[string]int
	mute   bool // accepts connections, never answers
	stuck  bool // agrees to everything, changes nothing
	refuse bool
	writes []string
}

func (b *bulb) with(f func()) { b.mu.Lock(); defer b.mu.Unlock(); f() }

func startBulb(t *testing.T) (*bulb, *CozyLife, net.Listener) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	b := &bulb{id: "bulb-1", kind: "01", data: map[string]int{"1": 0, "2": 0, "3": 500, "4": 1000}}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go b.serve(conn)
		}
	}()
	light := NewCozyLife("127.0.0.1")
	light.address, light.interval = listener.Addr().String(), 20*time.Millisecond
	return b, light, listener
}

func (b *bulb) serve(conn net.Conn) {
	defer conn.Close()
	lines := bufio.NewScanner(conn)
	for lines.Scan() {
		var request struct {
			Cmd int
			Sn  string
			Msg struct{ Data map[string]int }
		}
		json.Unmarshal(lines.Bytes(), &request)
		b.mu.Lock()
		message, result := map[string]any{}, 0
		switch request.Cmd {
		case 0:
			message = map[string]any{"did": b.id, "dtp": b.kind, "pid": "x"}
		case 2:
			message = map[string]any{"attr": []int{1, 2, 3, 4}, "data": b.data}
		case 3:
			b.writes = append(b.writes, lines.Text())
			if b.refuse {
				result = 1
			} else if !b.stuck {
				for k, v := range request.Msg.Data {
					b.data[k] = v
				}
			}
		}
		reply, _ := json.Marshal(map[string]any{"cmd": request.Cmd, "pv": 0, "sn": request.Sn, "msg": message, "res": result})
		mute := b.mute
		b.mu.Unlock()
		if mute {
			continue
		}
		// News nobody asked for comes first, as from the real thing.
		conn.Write([]byte(`{"cmd":10,"pv":0,"sn":"1","msg":{"attr":[1],"data":{"1":9}}}` + "\r\nnot json\r\n"))
		conn.Write(append(reply, "\r\n"...))
	}
}

func command(capability, value string) Command {
	return Command{Capability: capability, Value: json.RawMessage(value)}
}

func nextEvent(t *testing.T, events <-chan StateEvent) StateEvent {
	t.Helper()
	select {
	case e := <-events:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
		panic("unreachable")
	}
}

func TestCozyLifeDiscover(t *testing.T) {
	b, light, _ := startBulb(t)
	found, err := light.Discover(t.Context())
	if err != nil || len(found) != 1 {
		t.Fatalf("got %+v, %v", found, err)
	}
	d := found[0]
	if d.ExternalID != "bulb-1" || d.Type != "light" || strings.Join(d.Capabilities, " ") != "power brightness" ||
		string(d.State["power"]) != "false" || string(d.State["brightness"]) != "100" {
		t.Errorf("got %+v", d)
	}
	b.with(func() { delete(b.data, "4") })
	if found, _ := light.Discover(t.Context()); strings.Join(found[0].Capabilities, " ") != "power" {
		t.Errorf("a light that cannot dim: got %v", found[0].Capabilities)
	}
	b.with(func() { b.kind = "00" })
	if _, err := light.Discover(t.Context()); err == nil {
		t.Error("a plug was accepted as a light")
	}
}

func TestCozyLifeCommands(t *testing.T) {
	b, light, _ := startBulb(t)
	for _, tt := range []struct {
		command           Command
		power, brightness string
		level             int
	}{
		{command("power", "true"), "true", "100", 1000},
		{command("brightness", "1"), "true", "1", 10},
		{command("power", "false"), "false", "1", 10},
		{command("brightness", "37"), "true", "37", 370}, // also switches it on
	} {
		if err := light.Execute(t.Context(), "bulb-1", tt.command); err != nil {
			t.Fatalf("%+v: %v", tt.command, err)
		}
		e := nextEvent(t, light.events)
		if !e.Online || string(e.State["power"]) != tt.power || string(e.State["brightness"]) != tt.brightness {
			t.Errorf("%s %s: got %s", tt.command.Capability, tt.command.Value, e.State)
		}
		b.with(func() {
			if b.data["4"] != tt.level {
				t.Errorf("the light is at %d, want %d", b.data["4"], tt.level)
			}
		})
	}
}

// Changed in the CozyLife app, then switched off at the wall, then back.
func TestCozyLifeChangesMadeElsewhere(t *testing.T) {
	b, light, listener := startBulb(t)
	events, err := light.Subscribe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	nextEvent(t, events) // what it is now
	b.with(func() { b.data["1"] = 1; b.data["4"] = 355 })
	if e := nextEvent(t, events); string(e.State["power"]) != "true" || string(e.State["brightness"]) != "36" {
		t.Errorf("got %s", e.State)
	}
	select {
	case e := <-events:
		t.Errorf("nothing changed, but got %+v", e)
	case <-time.After(150 * time.Millisecond):
	}
	listener.Close()
	if e := nextEvent(t, events); e.Online || e.ExternalID != "bulb-1" {
		t.Errorf("got %+v", e)
	}
	back, err := net.Listen("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer back.Close()
	go func() {
		for conn, err := back.Accept(); err == nil; conn, err = back.Accept() {
			go b.serve(conn)
		}
	}()
	if e := nextEvent(t, events); !e.Online || string(e.State["power"]) != "true" {
		t.Errorf("got %+v", e)
	}
}

func TestCozyLifeFailures(t *testing.T) {
	t.Run("unplugged", func(t *testing.T) {
		_, light, listener := startBulb(t)
		listener.Close()
		if err := light.Execute(t.Context(), "bulb-1", turnOn); !errors.Is(err, ErrOffline) {
			t.Errorf("got %v", err)
		}
		if e := nextEvent(t, light.events); e.Online || e.ExternalID != "bulb-1" {
			t.Errorf("got %+v", e)
		}
	})
	t.Run("never answers", func(t *testing.T) {
		t.Parallel()
		b, light, _ := startBulb(t)
		b.mute = true
		start := time.Now()
		if err := light.Execute(t.Context(), "bulb-1", turnOn); !errors.Is(err, ErrOffline) {
			t.Errorf("got %v", err)
		}
		if took := time.Since(start); took > cozyTimeout+time.Second {
			t.Errorf("took %s", took)
		}
	})
	t.Run("agrees but does nothing", func(t *testing.T) {
		t.Parallel()
		b, light, _ := startBulb(t)
		b.stuck = true
		if err := light.Execute(t.Context(), "bulb-1", turnOn); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("refuses", func(t *testing.T) {
		b, light, _ := startBulb(t)
		b.refuse = true
		if err := light.Execute(t.Context(), "bulb-1", turnOn); err == nil || errors.Is(err, ErrOffline) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		b, light, _ := startBulb(t)
		b.mute = true
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(50*time.Millisecond, cancel)
		if err := light.Execute(ctx, "bulb-1", turnOn); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	})
	// The router can give the address to another device.
	t.Run("another device at the address", func(t *testing.T) {
		b, light, _ := startBulb(t)
		if err := light.Execute(t.Context(), "bulb-2", turnOn); err == nil {
			t.Error("switched the wrong light")
		}
		b.with(func() {
			if len(b.writes) != 0 {
				t.Errorf("sent %v", b.writes)
			}
		})
	})
}
