// Package device lists devices, runs commands and saves what devices report.
package device

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nestiq/backend/internal/provider"
	"nestiq/backend/internal/realtime"
	"nestiq/backend/internal/store"
)

const commandTimeout = 5 * time.Second

var (
	ErrNotFound    = errors.New("not found")
	ErrUnsupported = errors.New("the device does not support this")
	ErrKeyReused   = errors.New("idempotency key was used for another command")
)

// Publisher is the part of the realtime hub this package needs.
type Publisher interface {
	Publish(userIDs []uuid.UUID, event realtime.Event)
}

type Command struct {
	ID       uuid.UUID `json:"id"`
	DeviceID uuid.UUID `json:"device_id"`
	Status   string    `json:"status"`
	Error    string    `json:"error,omitempty"`
}

// job is an accepted command on its way to the device.
type job struct {
	id         uuid.UUID
	homeID     uuid.UUID
	deviceID   uuid.UUID
	externalID string
	provider   provider.Provider
	command    provider.Command
	deadline   time.Time
}

// expectation is what the running command of a device is waiting to hear.
type expectation struct {
	command   provider.Command
	confirmed chan struct{}
}

type Service struct {
	logger      *slog.Logger
	pool        *pgxpool.Pool
	queries     *store.Queries
	publisher   Publisher
	newProvider func(name string) (provider.Provider, error)
	timeout     time.Duration // shortened in tests

	ctx       context.Context // ends when the service has shut down
	cancel    context.CancelFunc
	running   sync.WaitGroup // commands
	listeners sync.WaitGroup // one per connection

	mu          sync.Mutex // guards the maps below
	connections map[uuid.UUID]provider.Provider
	queues      map[uuid.UUID][]job // by device; present while a worker runs
	expected    map[uuid.UUID]expectation
}

func NewService(logger *slog.Logger, pool *pgxpool.Pool, publisher Publisher, newProvider func(name string) (provider.Provider, error)) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		logger: logger, pool: pool, queries: store.New(pool), publisher: publisher,
		newProvider: newProvider, timeout: commandTimeout,
		ctx: ctx, cancel: cancel,
		connections: make(map[uuid.UUID]provider.Provider),
		queues:      make(map[uuid.UUID][]job),
		expected:    make(map[uuid.UUID]expectation),
	}
}

func (s *Service) List(ctx context.Context, userID, homeID uuid.UUID) ([]store.ListDevicesRow, error) {
	member, err := s.queries.IsHomeMember(ctx, store.IsHomeMemberParams{HomeID: homeID, UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("check membership: %w", err)
	}
	if !member {
		return nil, ErrNotFound
	}
	devices, err := s.queries.ListDevices(ctx, store.ListDevicesParams{HomeID: homeID, UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	return devices, nil
}

// Send saves a command as pending and returns. The device acts afterwards.
func (s *Service) Send(ctx context.Context, userID, deviceID uuid.UUID, key, capability string, value json.RawMessage) (Command, error) {
	deadline := time.Now().Add(s.timeout)

	device, err := s.queries.GetDeviceForUser(ctx, store.GetDeviceForUserParams{DeviceID: deviceID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Command{}, ErrNotFound
	}
	if err != nil {
		return Command{}, fmt.Errorf("get device: %w", err)
	}
	var capabilities []string
	if err := json.Unmarshal(device.Capabilities, &capabilities); err != nil {
		return Command{}, fmt.Errorf("read capabilities: %w", err)
	}
	var options map[string][]string
	if err := json.Unmarshal(device.Options, &options); err != nil {
		return Command{}, fmt.Errorf("read options: %w", err)
	}
	value, err = validate(capabilities, options, capability, value)
	if err != nil {
		return Command{}, err
	}
	command := provider.Command{Capability: capability, Value: value}
	connection, err := s.connect(device.ConnectionID, device.Provider)
	if err != nil {
		return Command{}, fmt.Errorf("connect to %s: %w", device.Provider, err)
	}

	payload, err := json.Marshal(command)
	if err != nil {
		return Command{}, err
	}
	saved, err := s.queries.CreateCommand(ctx, store.CreateCommandParams{
		DeviceID: deviceID, UserID: userID, IdempotencyKey: key, Payload: payload,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return s.repeated(ctx, userID, deviceID, key, command)
	}
	if err != nil {
		return Command{}, fmt.Errorf("save command: %w", err)
	}

	s.enqueue(job{
		id: saved.ID, homeID: device.HomeID, deviceID: deviceID, externalID: device.ExternalID,
		provider: connection, command: command, deadline: deadline,
	})
	return Command{ID: saved.ID, DeviceID: deviceID, Status: "pending"}, nil
}

// repeated answers a request whose key was seen before, for example because
// the phone lost the first reply and tried again.
func (s *Service) repeated(ctx context.Context, userID, deviceID uuid.UUID, key string, command provider.Command) (Command, error) {
	first, err := s.queries.GetCommandByKey(ctx, store.GetCommandByKeyParams{UserID: userID, IdempotencyKey: key})
	if err != nil {
		return Command{}, fmt.Errorf("get command: %w", err)
	}
	var original provider.Command
	if err := json.Unmarshal(first.Payload, &original); err != nil {
		return Command{}, fmt.Errorf("read command: %w", err)
	}
	if first.DeviceID != deviceID || original.Capability != command.Capability || !bytes.Equal(original.Value, command.Value) {
		return Command{}, ErrKeyReused
	}
	reply := Command{ID: first.ID, DeviceID: first.DeviceID, Status: first.Status}
	if first.Error != nil {
		reply.Error = *first.Error
	}
	return reply, nil
}

// Listen starts hearing from every real device, so that changes made outside
// the app show up before anyone has sent a command.
func (s *Service) Listen(ctx context.Context) error {
	connections, err := s.queries.ListRealConnections(ctx)
	if err != nil {
		return fmt.Errorf("list connections: %w", err)
	}
	for _, c := range connections {
		if _, err := s.connect(c.ID, c.Provider); err != nil {
			s.logger.Error("connect", "connection_id", c.ID, "provider", c.Provider, "error", err)
		}
	}
	return nil
}

// connect returns the connection's provider, and starts listening to it the
// first time.
func (s *Service) connect(id uuid.UUID, name string) (provider.Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.connections[id]; ok {
		return p, nil
	}
	p, err := s.newProvider(name)
	if err != nil {
		return nil, err
	}
	events, err := p.Subscribe(s.ctx)
	if err != nil {
		return nil, err
	}
	s.connections[id] = p
	s.listeners.Go(func() {
		for {
			select {
			case event, ok := <-events:
				if !ok {
					return
				}
				if err := s.apply(id, event); err != nil {
					s.logger.Error("save device state", "connection_id", id, "error", err)
				}
			case <-s.ctx.Done():
				return
			}
		}
	})
	return p, nil
}

// enqueue runs each device's commands one after another, so quick taps end on
// the last one. Different devices do not wait for each other.
func (s *Service) enqueue(j job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	queue, busy := s.queues[j.deviceID]
	s.queues[j.deviceID] = append(queue, j)
	if busy {
		return // the device's worker will get to it
	}
	s.running.Go(func() {
		for {
			next, ok := s.dequeue(j.deviceID)
			if !ok {
				return
			}
			s.execute(next)
		}
	})
}

func (s *Service) dequeue(deviceID uuid.UUID) (job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	queue := s.queues[deviceID]
	if len(queue) == 0 {
		delete(s.queues, deviceID)
		return job{}, false
	}
	s.queues[deviceID] = queue[1:]
	return queue[0], true
}

func (s *Service) execute(j job) {
	err := s.runAndConfirm(j)
	if errors.Is(err, context.Canceled) {
		return // shutting down: FailInterrupted deals with it at the next start
	}
	status, code := "done", ""
	switch {
	case err == nil:
	case errors.Is(err, provider.ErrOffline):
		status, code = "failed", "offline"
	case errors.Is(err, context.DeadlineExceeded):
		status, code = "failed", "timeout"
	default:
		s.logger.Error("run command", "command_id", j.id, "error", err)
		status, code = "failed", "failed"
	}

	ctx, cancel := context.WithTimeout(s.ctx, commandTimeout)
	defer cancel()
	params := store.FinishCommandParams{ID: j.id, Status: status}
	if code != "" {
		params.Error = &code
	}
	if err := s.queries.FinishCommand(ctx, params); err != nil {
		s.logger.Error("save command result", "command_id", j.id, "error", err)
	}
	if err := s.publish(ctx, j.homeID, realtime.Event{
		Type: "command.result", CommandID: &j.id, DeviceID: &j.deviceID, Status: status, Error: code,
	}); err != nil {
		s.logger.Error("publish command result", "command_id", j.id, "error", err)
	}
}

// runAndConfirm passes the command on, then waits for the device to report the
// value that was asked for.
func (s *Service) runAndConfirm(j job) error {
	ctx, cancel := context.WithDeadline(s.ctx, j.deadline)
	defer cancel()

	confirmed := make(chan struct{})
	s.mu.Lock()
	s.expected[j.deviceID] = expectation{command: j.command, confirmed: confirmed}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.expected, j.deviceID)
		s.mu.Unlock()
	}()

	if err := j.provider.Execute(ctx, j.externalID, j.command); err != nil {
		return err
	}
	select {
	case <-confirmed:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// apply saves what a device reported and tells every phone in the home.
func (s *Service) apply(connectionID uuid.UUID, event provider.StateEvent) error {
	ctx, cancel := context.WithTimeout(s.ctx, commandTimeout)
	defer cancel()

	patch := []byte("{}")
	if len(event.State) > 0 {
		var err error
		if patch, err = json.Marshal(event.State); err != nil {
			return err
		}
	}

	var device store.LockDeviceByExternalIDRow
	var updated store.UpdateDeviceStateRow
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		var err error
		device, err = q.LockDeviceByExternalID(ctx, store.LockDeviceByExternalIDParams{
			ConnectionID: connectionID, ExternalID: event.ExternalID,
		})
		if err != nil {
			return err
		}
		updated, err = q.UpdateDeviceState(ctx, store.UpdateDeviceStateParams{ID: device.ID, Patch: patch, Online: event.Online})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // a device nobody imported
	}
	if err != nil {
		return err
	}

	if event.Online != device.Online {
		if err := s.publish(ctx, device.HomeID, realtime.Event{
			Type: "device.online", DeviceID: &device.ID, Online: &event.Online, Version: updated.Version,
		}); err != nil {
			return err
		}
	}
	if len(event.State) > 0 {
		if err := s.publish(ctx, device.HomeID, realtime.Event{
			Type: "device.state", DeviceID: &device.ID, State: updated.State, Version: updated.Version,
		}); err != nil {
			return err
		}
	}
	s.confirm(device.ID, event)
	return nil
}

// confirm tells a waiting command that the device now has the value it wanted.
func (s *Service) confirm(deviceID uuid.UUID, event provider.StateEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, waiting := s.expected[deviceID]
	if waiting && bytes.Equal(event.State[e.command.Capability], e.command.Value) {
		close(e.confirmed)
		delete(s.expected, deviceID)
	}
}

func (s *Service) publish(ctx context.Context, homeID uuid.UUID, event realtime.Event) error {
	// Asked every time, so someone removed from a home stops hearing at once.
	members, err := s.queries.ListHomeMemberIDs(ctx, homeID)
	if err != nil {
		return fmt.Errorf("list members: %w", err)
	}
	s.publisher.Publish(members, event)
	return nil
}

// FailInterrupted ends commands that an earlier run of the server left
// unfinished.
func (s *Service) FailInterrupted(ctx context.Context, startedAt time.Time) error {
	count, err := s.queries.FailCommandsBefore(ctx, startedAt)
	if err == nil && count > 0 {
		s.logger.Info("failed interrupted commands", "count", count)
	}
	return err
}

// Shutdown lets running commands finish until ctx ends, then stops listening.
// Call it once no new commands can arrive.
func (s *Service) Shutdown(ctx context.Context) {
	finished := make(chan struct{})
	go func() { s.running.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-ctx.Done():
	}
	s.cancel()
	<-finished
	s.listeners.Wait()
}
