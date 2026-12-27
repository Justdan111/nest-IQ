// Package auth handles accounts, sign-in and sessions.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"nestiq/backend/internal/provider"
	"nestiq/backend/internal/store"
)

var (
	ErrEmailTaken         = errors.New("email already has an account")
	ErrInvalidCredentials = errors.New("wrong email or password")
	ErrInvalidSession     = errors.New("session is not valid")
)

type User struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

// Session is what a phone receives when it signs in or refreshes.
type Session struct {
	User         User   `json:"user"`
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
}

type Service struct {
	pool    *pgxpool.Pool
	queries *store.Queries
	tokens  *Tokens
	hasher  *hasher
	// onRevoked is told when a sign-in ends, so its live connection can too.
	onRevoked func(sessionID uuid.UUID)
	now       func() time.Time // replaced in tests
}

func NewService(pool *pgxpool.Pool, tokens *Tokens, onRevoked func(sessionID uuid.UUID)) (*Service, error) {
	hasher, err := newHasher()
	if err != nil {
		return nil, fmt.Errorf("prepare password hashing: %w", err)
	}
	return &Service{pool: pool, queries: store.New(pool), tokens: tokens, hasher: hasher, onRevoked: onRevoked, now: time.Now}, nil
}

// Register creates the user, a starter home and the first session together:
// either all of it is saved or none of it.
func (s *Service) Register(ctx context.Context, name, email, password string) (Session, error) {
	hash, err := s.hasher.hash(ctx, password)
	if err != nil {
		return Session{}, fmt.Errorf("hash password: %w", err)
	}

	var session Session
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		row, err := q.CreateUser(ctx, store.CreateUserParams{Name: name, Email: email, PasswordHash: hash})
		if err != nil {
			return err
		}
		if err := createStarterHome(ctx, q, row.ID); err != nil {
			return err
		}
		session, err = s.issue(ctx, q, User(row), uuid.New())
		return err
	})

	// The unique index decides, not a check beforehand: two sign-ups at the
	// same moment could both pass a check.
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "users_email_key" {
		return Session{}, ErrEmailTaken
	}
	if err != nil {
		return Session{}, fmt.Errorf("register: %w", err)
	}
	return session, nil
}

// createStarterHome gives a new account something to control. Phase 2 replaces
// it with real onboarding.
func createStarterHome(ctx context.Context, q *store.Queries, userID uuid.UUID) error {
	homeID, err := q.CreateHome(ctx, store.CreateHomeParams{Name: "My home", Timezone: "UTC"})
	if err != nil {
		return err
	}
	if err := q.AddHomeMember(ctx, store.AddHomeMemberParams{HomeID: homeID, UserID: userID, Role: "owner"}); err != nil {
		return err
	}
	connectionID, err := q.CreateConnection(ctx, store.CreateConnectionParams{HomeID: homeID, Provider: "sim"})
	if err != nil {
		return err
	}
	devices, err := provider.NewSim(provider.SimNormal).Discover(ctx)
	if err != nil {
		return err
	}
	for _, d := range devices {
		capabilities, err := json.Marshal(d.Capabilities)
		if err != nil {
			return err
		}
		state, err := json.Marshal(d.State)
		if err != nil {
			return err
		}
		if err := q.CreateDevice(ctx, store.CreateDeviceParams{
			HomeID: homeID, ConnectionID: connectionID, ExternalID: d.ExternalID,
			Type: d.Type, Name: d.Name, Capabilities: capabilities, State: state,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	row, err := s.queries.GetUserByEmail(ctx, email)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Session{}, fmt.Errorf("find user: %w", err)
	}

	// Check a password even when there is no account, so both cases take the
	// same time.
	hash := row.PasswordHash
	if !found {
		hash = s.hasher.dummy
	}
	matches, err := s.hasher.matches(ctx, password, hash)
	if err != nil {
		return Session{}, fmt.Errorf("check password: %w", err)
	}
	if !found || !matches {
		return Session{}, ErrInvalidCredentials
	}
	return s.issue(ctx, s.queries, User{ID: row.ID, Name: row.Name, Email: row.Email}, uuid.New())
}

// Refresh swaps a refresh token for a new session.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	var session Session
	var valid bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		session, valid, err = s.rotate(ctx, s.queries.WithTx(tx), refreshToken)
		return err
	})
	if err != nil {
		return Session{}, fmt.Errorf("refresh: %w", err)
	}
	if !valid {
		s.disconnectIfRevoked(ctx, refreshToken)
		return Session{}, ErrInvalidSession
	}
	return session, nil
}

// disconnectIfRevoked runs after the transaction, once other connections can
// see that the sign-in has ended.
func (s *Service) disconnectIfRevoked(ctx context.Context, refreshToken string) {
	// Carry on even if the phone has already hung up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	familyID, err := s.queries.GetRefreshTokenFamily(ctx, hashRefreshToken(refreshToken))
	if err != nil {
		return // an unknown token has no connection to end
	}
	if active, err := s.SessionActive(ctx, familyID); err == nil && !active {
		s.onRevoked(familyID)
	}
}

// SessionActive reports whether a sign-in has not been signed out or revoked.
func (s *Service) SessionActive(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	return s.queries.IsSessionActive(ctx, sessionID)
}

// rotate must run in a transaction. A refused token is reported as valid=false
// and not as an error, because an error would undo the revocation.
func (s *Service) rotate(ctx context.Context, q *store.Queries, refreshToken string) (session Session, valid bool, err error) {
	familyID, found, err := lockFamily(ctx, q, refreshToken)
	if err != nil || !found {
		return Session{}, false, err
	}
	// Read the token only now that nobody else can change this sign-in.
	token, err := q.GetRefreshToken(ctx, hashRefreshToken(refreshToken))
	if err != nil {
		return Session{}, false, err
	}
	if token.UsedAt != nil {
		// Used before, so someone has a copy of it. Revoke the whole sign-in.
		return Session{}, false, q.RevokeRefreshTokenFamily(ctx, familyID)
	}
	if token.RevokedAt != nil || !s.now().Before(token.ExpiresAt) {
		return Session{}, false, nil
	}

	if err := q.MarkRefreshTokenUsed(ctx, token.ID); err != nil {
		return Session{}, false, err
	}
	user, err := q.GetUser(ctx, token.UserID)
	if err != nil {
		return Session{}, false, err
	}
	session, err = s.issue(ctx, q, User(user), familyID)
	return session, err == nil, err
}

// Logout revokes one sign-in. An unknown token is not an error.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		familyID, found, err := lockFamily(ctx, q, refreshToken)
		if err != nil || !found {
			return err
		}
		return q.RevokeRefreshTokenFamily(ctx, familyID)
	})
	if err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	s.disconnectIfRevoked(ctx, refreshToken)
	return nil
}

// lockFamily finds which sign-in a token belongs to and makes other changes to
// that sign-in wait until this transaction ends.
func lockFamily(ctx context.Context, q *store.Queries, refreshToken string) (familyID uuid.UUID, found bool, err error) {
	familyID, err = q.GetRefreshTokenFamily(ctx, hashRefreshToken(refreshToken))
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.UUID{}, false, nil
	}
	if err != nil {
		return uuid.UUID{}, false, err
	}
	return familyID, true, q.LockFamily(ctx, familyID)
}

func (s *Service) User(ctx context.Context, id uuid.UUID) (User, error) {
	row, err := s.queries.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrInvalidSession // the account was deleted
	}
	if err != nil {
		return User{}, fmt.Errorf("get user: %w", err)
	}
	return User(row), nil
}

func (s *Service) issue(ctx context.Context, q *store.Queries, user User, sessionID uuid.UUID) (Session, error) {
	now := s.now()
	access, err := s.tokens.issueAccess(Identity{UserID: user.ID, SessionID: sessionID}, now)
	if err != nil {
		return Session{}, fmt.Errorf("sign access token: %w", err)
	}
	refresh := newRefreshToken()
	if err := q.CreateRefreshToken(ctx, store.CreateRefreshTokenParams{
		UserID:    user.ID,
		FamilyID:  sessionID,
		TokenHash: hashRefreshToken(refresh),
		ExpiresAt: now.Add(refreshLifetime),
	}); err != nil {
		return Session{}, fmt.Errorf("save refresh token: %w", err)
	}
	return Session{User: user, AccessToken: access, ExpiresIn: int(accessLifetime.Seconds()), RefreshToken: refresh}, nil
}
