package auth

import (
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestAccessTokenRoundTrip(t *testing.T) {
	tokens := NewTokens(testSecret)
	want := Identity{UserID: uuid.New(), SessionID: uuid.New()}
	signed, err := tokens.issueAccess(want, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got, err := tokens.Verify(signed)
	if err != nil || got.UserID != want.UserID || got.SessionID != want.SessionID {
		t.Fatalf("got %+v, %v", got, err)
	}
	if left := time.Until(got.ExpiresAt); left < 14*time.Minute || left > 15*time.Minute {
		t.Errorf("expires in %s", left)
	}
}

func TestVerifyRejects(t *testing.T) {
	tokens := NewTokens(testSecret)
	id := Identity{UserID: uuid.New(), SessionID: uuid.New()}
	valid, _ := tokens.issueAccess(id, time.Now())
	expired, _ := tokens.issueAccess(id, time.Now().Add(-16*time.Minute))
	otherKey, _ := NewTokens("another-secret-another-secret-32").issueAccess(id, time.Now())

	claims := jwt.MapClaims{"iss": issuer, "sub": id.UserID.String(), "sid": id.SessionID.String(), "exp": time.Now().Add(time.Hour).Unix()}
	unsigned, _ := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	delete(claims, "exp")
	noExpiry, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))

	for name, token := range map[string]string{
		"empty": "", "garbage": "a.b.c", "expired": expired, "other key": otherKey,
		"alg none": unsigned, "no expiry": noExpiry, "tampered": valid[:len(valid)-3] + "abc",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := tokens.Verify(token); err == nil {
				t.Error("token was accepted")
			}
		})
	}
}
