package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net"
	"strconv"
	"sync"
	"time"
)

const (
	cozyPort     = "5555"
	cozyTimeout  = 3 * time.Second // for one conversation with the light
	cozyInterval = 5 * time.Second // between checks for changes made elsewhere

	// The light's own numbers for commands and values.
	cozyInfo, cozyQuery, cozySet = 0, 2, 3
	cozyPower, cozyBrightness    = "1", "4"
	cozyLightType                = "01"
)

// CozyLife controls one CozyLife light directly over the home network. The
// light speaks JSON, one message per line, and has no password: anyone on the
// same Wi-Fi can control it.
type CozyLife struct {
	address  string // host:port
	interval time.Duration
	events   chan StateEvent

	mu     sync.Mutex // one conversation at a time; guards the fields below
	id     string
	last   map[string]json.RawMessage
	online bool
	known  bool // whether last and online have been reported yet
}

var _ Provider = (*CozyLife)(nil)

// NewCozyLife takes the light's address on the home network.
func NewCozyLife(ip string) *CozyLife {
	return &CozyLife{address: net.JoinHostPort(ip, cozyPort), interval: cozyInterval, events: make(chan StateEvent, 16)}
}

type cozyMessage struct {
	Command int    `json:"cmd"`
	Version int    `json:"pv"`
	Serial  string `json:"sn"`
	Result  int    `json:"res,omitempty"`
	Message struct {
		DeviceID   string                     `json:"did,omitempty"`
		DeviceType string                     `json:"dtp,omitempty"`
		Attributes []int                      `json:"attr,omitempty"`
		Data       map[string]json.RawMessage `json:"data,omitempty"`
	} `json:"msg"`
}

func (c *CozyLife) Discover(ctx context.Context) ([]Discovered, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var found Discovered
	err := c.talk(ctx, func(_ context.Context, talk *cozyTalk) error {
		info, err := talk.identify()
		if err != nil {
			return err
		}
		if info.Message.DeviceType != cozyLightType {
			return fmt.Errorf("this CozyLife device is not a light (type %q)", info.Message.DeviceType)
		}
		state, err := talk.state()
		if err != nil {
			return err
		}
		found = Discovered{
			ExternalID: info.Message.DeviceID, Type: "light", Name: "CozyLife light",
			Capabilities: []string{"power"}, State: state,
		}
		if _, ok := state["brightness"]; ok {
			found.Capabilities = append(found.Capabilities, "brightness")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return []Discovered{found}, nil
}

// Subscribe checks the light regularly, because it can also be changed from
// the CozyLife app or lose power at the wall.
func (c *CozyLife) Subscribe(ctx context.Context) (<-chan StateEvent, error) {
	go func() {
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		for {
			c.check(ctx)
			select {
			case <-ticker.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return c.events, nil
}

func (c *CozyLife) check(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var state map[string]json.RawMessage
	err := c.talk(ctx, func(_ context.Context, talk *cozyTalk) (err error) {
		if err = c.remember(talk); err != nil {
			return err
		}
		state, err = talk.state()
		return err
	})
	if ctx.Err() == nil {
		c.report(ctx, state, err == nil, false)
	}
}

func (c *CozyLife) Execute(ctx context.Context, externalID string, command Command) error {
	values, err := cozyValues(command)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var state map[string]json.RawMessage
	err = c.talk(ctx, func(ctx context.Context, talk *cozyTalk) error {
		if err := c.remember(talk); err != nil {
			return err
		}
		if externalID != c.id {
			return fmt.Errorf("a different CozyLife device answers at this address")
		}
		if err := talk.set(values); err != nil {
			return err
		}
		// Ask what it really did, rather than trust the reply. It can take a
		// moment to catch up.
		for {
			if state, err = talk.state(); err != nil {
				return err
			}
			if string(state[command.Capability]) == string(command.Value) {
				return nil
			}
			select {
			case <-time.After(200 * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	})
	if errors.Is(err, ErrOffline) || err == nil {
		if c.id == "" {
			c.id = externalID // never reached since the start, so not asked yet
		}
		c.report(ctx, state, err == nil, true)
	}
	return err
}

// remember asks every time which light this is, so that commands for one light never
// reach another that was given its address.
func (c *CozyLife) remember(talk *cozyTalk) error {
	info, err := talk.identify()
	if err != nil {
		return err
	}
	if c.id != "" && c.id != info.Message.DeviceID {
		return errors.New("a different CozyLife device answers at this address")
	}
	c.id = info.Message.DeviceID
	return nil
}

// report sends an event if something changed, or always after a command.
func (c *CozyLife) report(ctx context.Context, state map[string]json.RawMessage, online, always bool) {
	same := c.known && c.online == online &&
		(!online || maps.EqualFunc(c.last, state, func(a, b json.RawMessage) bool { return string(a) == string(b) }))
	if (same && !always) || c.id == "" {
		return
	}
	event := StateEvent{ExternalID: c.id, Online: online}
	if online {
		event.State = state
		c.last = state
	}
	c.known, c.online = true, online
	select {
	case c.events <- event:
	case <-ctx.Done():
	}
}

// cozyValues translates a command into the light's own numbers.
func cozyValues(c Command) (map[string]json.RawMessage, error) {
	switch c.Capability {
	case "power":
		if string(c.Value) == "true" {
			return map[string]json.RawMessage{cozyPower: json.RawMessage("1")}, nil
		}
		return map[string]json.RawMessage{cozyPower: json.RawMessage("0")}, nil
	case "brightness":
		percent, err := strconv.Atoi(string(c.Value))
		if err != nil {
			return nil, err
		}
		// 1-100 becomes 10-1000. Dimming a light also switches it on.
		return map[string]json.RawMessage{
			cozyPower: json.RawMessage("1"), cozyBrightness: json.RawMessage(strconv.Itoa(percent * 10)),
		}, nil
	}
	return nil, fmt.Errorf("a CozyLife light has no %q", c.Capability)
}

// cozyTalk is one conversation over an open connection.
type cozyTalk struct {
	conn  net.Conn
	lines *bufio.Scanner
}

// talk opens a connection, runs f and hangs up. Any network problem means the
// light cannot be reached.
func (c *CozyLife) talk(parent context.Context, f func(context.Context, *cozyTalk) error) error {
	ctx, cancel := context.WithTimeout(parent, cozyTimeout)
	defer cancel()
	offline := func(err error) error {
		if parent.Err() != nil {
			return parent.Err()
		}
		return fmt.Errorf("%w: %v", ErrOffline, err)
	}

	conn, err := new(net.Dialer).DialContext(ctx, "tcp", c.address)
	if err != nil {
		return offline(err)
	}
	defer conn.Close()
	// Closing the connection interrupts a read that is waiting.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	lines := bufio.NewScanner(conn)
	lines.Buffer(nil, 16*1024) // a broken device cannot fill our memory
	err = f(ctx, &cozyTalk{conn: conn, lines: lines})
	var broken *cozyBroken
	if errors.As(err, &broken) {
		return offline(err)
	}
	return err
}

// cozyBroken is a failure of the connection, not a refusal by the light.
type cozyBroken struct{ error }

func (t *cozyTalk) ask(command int, attributes []int, data map[string]json.RawMessage) (cozyMessage, error) {
	request := cozyMessage{Command: command, Serial: strconv.FormatInt(time.Now().UnixNano()/1000, 10)}
	request.Message.Attributes, request.Message.Data = attributes, data
	line, err := json.Marshal(request)
	if err != nil {
		return cozyMessage{}, err
	}
	if _, err := t.conn.Write(append(line, "\r\n"...)); err != nil {
		return cozyMessage{}, &cozyBroken{err}
	}
	// The light also sends news nobody asked for. Skip to our reply.
	for t.lines.Scan() {
		var reply cozyMessage
		if json.Unmarshal(t.lines.Bytes(), &reply) != nil || reply.Serial != request.Serial || reply.Command != command {
			continue
		}
		if reply.Result != 0 {
			return cozyMessage{}, fmt.Errorf("the light refused command %d with code %d", command, reply.Result)
		}
		return reply, nil
	}
	err = t.lines.Err()
	if err == nil {
		err = errors.New("the light hung up")
	}
	return cozyMessage{}, &cozyBroken{err}
}

func (t *cozyTalk) identify() (cozyMessage, error) {
	info, err := t.ask(cozyInfo, nil, nil)
	if err == nil && info.Message.DeviceID == "" {
		return info, errors.New("the device did not say what it is")
	}
	return info, err
}

func (t *cozyTalk) set(values map[string]json.RawMessage) error {
	var attributes []int
	for key := range values {
		n, err := strconv.Atoi(key)
		if err != nil {
			return err
		}
		attributes = append(attributes, n)
	}
	_, err := t.ask(cozySet, attributes, values)
	return err
}

// state asks for every value and translates the ones we know.
func (t *cozyTalk) state() (map[string]json.RawMessage, error) {
	reply, err := t.ask(cozyQuery, []int{0}, nil)
	if err != nil {
		return nil, err
	}
	power, err := strconv.Atoi(string(reply.Message.Data[cozyPower]))
	if err != nil {
		return nil, fmt.Errorf("the light did not say whether it is on: %w", err)
	}
	state := map[string]json.RawMessage{"power": json.RawMessage(strconv.FormatBool(power > 0))}
	if level, err := strconv.Atoi(string(reply.Message.Data[cozyBrightness])); err == nil && level >= 0 {
		percent := min(100, max(1, int(math.Round(float64(level)/10))))
		state["brightness"] = json.RawMessage(strconv.Itoa(percent))
	}
	return state, nil
}
