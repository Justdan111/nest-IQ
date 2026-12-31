// Package connection links a home to a provider and imports its devices.
package connection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nestiq/backend/internal/provider"
	"nestiq/backend/internal/store"
)

var ErrAlreadyAdded = errors.New("this home already has that connection")

// AddToAccount links a provider to the home the account owns.
func AddToAccount(ctx context.Context, pool *pgxpool.Pool, email, name string, p provider.Provider) (devices []provider.Discovered, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		user, err := q.GetUserByEmail(ctx, email)
		if err != nil {
			return fmt.Errorf("find the account: %w", err)
		}
		homes, err := q.ListHomes(ctx, user.ID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(homes, func(h store.ListHomesRow) bool { return h.Role == "owner" })
		if i < 0 {
			return errors.New("the account owns no home")
		}
		exists, err := q.HasConnection(ctx, store.HasConnectionParams{HomeID: homes[i].ID, Provider: name})
		if err != nil {
			return err
		}
		if exists {
			return ErrAlreadyAdded
		}
		devices, err = Add(ctx, q, homes[i].ID, name, p)
		return err
	})
	return devices, err
}

// Add saves the connection and every device it offers. Run it in a
// transaction, so a home never ends up with only half of them.
func Add(ctx context.Context, q *store.Queries, homeID uuid.UUID, name string, p provider.Provider) ([]provider.Discovered, error) {
	devices, err := p.Discover(ctx)
	if err != nil {
		return nil, fmt.Errorf("discover devices: %w", err)
	}
	id, err := q.CreateConnection(ctx, store.CreateConnectionParams{HomeID: homeID, Provider: name})
	if err != nil {
		return nil, err
	}
	for _, d := range devices {
		capabilities, err := json.Marshal(d.Capabilities)
		if err != nil {
			return nil, err
		}
		options := []byte("{}")
		if d.Options != nil {
			if options, err = json.Marshal(d.Options); err != nil {
				return nil, err
			}
		}
		state, err := json.Marshal(d.State)
		if err != nil {
			return nil, err
		}
		if err := q.CreateDevice(ctx, store.CreateDeviceParams{
			HomeID: homeID, ConnectionID: id, ExternalID: d.ExternalID, Type: d.Type, Name: d.Name,
			Capabilities: capabilities, Options: options, State: state,
		}); err != nil {
			return nil, err
		}
	}
	return devices, nil
}
