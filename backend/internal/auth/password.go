package auth

import (
	"context"

	"github.com/alexedwards/argon2id"
)

// The minimum OWASP recommends: 19 MiB of memory, two passes, one thread.
var argonParams = &argon2id.Params{Memory: 19 * 1024, Iterations: 2, Parallelism: 1, SaltLength: 16, KeyLength: 32}

// hasher limits how many passwords are processed at once. Each one needs
// 19 MiB, so a burst of sign-ins could otherwise use up the server's memory.
type hasher struct {
	slots chan struct{}
	dummy string // the hash checked when an email has no account
}

func newHasher() (*hasher, error) {
	dummy, err := argon2id.CreateHash("no account has this password", argonParams)
	if err != nil {
		return nil, err
	}
	return &hasher{slots: make(chan struct{}, 4), dummy: dummy}, nil
}

func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer h.release()
	return argon2id.CreateHash(password, argonParams)
}

func (h *hasher) matches(ctx context.Context, password, hash string) (bool, error) {
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer h.release()
	return argon2id.ComparePasswordAndHash(password, hash)
}

func (h *hasher) acquire(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done(): // the phone gave up waiting
		return ctx.Err()
	}
}

func (h *hasher) release() { <-h.slots }
