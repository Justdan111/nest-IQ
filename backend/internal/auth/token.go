package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

const (
	issuer          = "nestiq"
	accessLifetime  = 15 * time.Minute
	refreshLifetime = 30 * 24 * time.Hour
)

// Identity is who an access token belongs to.
type Identity struct {
	UserID uuid.UUID
	// SessionID is one sign-in on one phone. It is the refresh token family.
	SessionID uuid.UUID
	ExpiresAt time.Time
}

type accessClaims struct {
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

// Tokens signs and checks access tokens.
type Tokens struct{ secret []byte }

func NewTokens(secret string) *Tokens { return &Tokens{secret: []byte(secret)} }

func (t *Tokens) issueAccess(id Identity, now time.Time) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		SessionID: id.SessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   id.UserID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(accessLifetime)),
		},
	}).SignedString(t.secret)
}

// Verify checks the signature, the algorithm, the issuer and the expiry.
func (t *Tokens) Verify(token string) (Identity, error) {
	var claims accessClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return t.secret, nil },
		// Without this a caller could choose "none" and skip the signature.
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Identity{}, fmt.Errorf("verify access token: %w", err)
	}
	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return Identity{}, fmt.Errorf("access token subject: %w", err)
	}
	sessionID, err := uuid.Parse(claims.SessionID)
	if err != nil {
		return Identity{}, fmt.Errorf("access token session: %w", err)
	}
	return Identity{UserID: userID, SessionID: sessionID, ExpiresAt: claims.ExpiresAt.Time}, nil
}

// newRefreshToken returns an unguessable token with at least 128 random bits.
func newRefreshToken() string { return rand.Text() + rand.Text() }

// hashRefreshToken is what the database stores. A fast hash is fine here,
// unlike for passwords, because the token is random and cannot be guessed.
func hashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
