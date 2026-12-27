package auth

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nestiq/backend/internal/testdb"
	"nestiq/backend/internal/web"
)

type api struct {
	t       *testing.T
	pool    *pgxpool.Pool
	service *Service
	http.Handler
}

func newAPI(t *testing.T) *api {
	pool := testdb.New(t)
	tokens := NewTokens(testSecret)
	service, err := NewService(pool, tokens, func(uuid.UUID) {})
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), service, web.ClientIP("")).Routes(r)
	return &api{t, pool, service, r}
}

func (a *api) send(method, path, token, body string) (int, string) {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (a *api) session(path, body string, wantStatus int) Session {
	a.t.Helper()
	status, reply := a.send("POST", path, "", body)
	if status != wantStatus {
		a.t.Fatalf("%s: got %d %s", path, status, reply)
	}
	var s Session
	if err := json.Unmarshal([]byte(reply), &s); err != nil {
		a.t.Fatal(err)
	}
	return s
}

func (a *api) register() Session {
	a.t.Helper()
	return a.session("/auth/register", `{"name":"Dan","email":"dan@example.com","password":"correct horse"}`, 201)
}

func (a *api) refresh(token string) (int, string) {
	a.t.Helper()
	return a.send("POST", "/auth/refresh", "", `{"refresh_token":"`+token+`"}`)
}

func (a *api) count(query string) (n int) {
	a.t.Helper()
	if err := a.pool.QueryRow(a.t.Context(), query).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

func TestRegisterThenMe(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	s := a.session("/auth/register", `{"name":"  Dan  ","email":" Dan@Example.com ","password":"correct horse"}`, 201)
	if s.User.Name != "Dan" || s.User.Email != "dan@example.com" || s.ExpiresIn != 900 {
		t.Errorf("got %+v", s)
	}
	status, me := a.send("GET", "/me", s.AccessToken, "")
	if status != 200 || !strings.Contains(me, `"email":"dan@example.com"`) || strings.Contains(me, "password") {
		t.Errorf("me: %d %s", status, me)
	}
	// The starter home, with its owner and one simulated light.
	if n := a.count(`SELECT count(*) FROM devices d JOIN home_members m USING (home_id)
		JOIN connections c ON c.id = d.connection_id
		WHERE m.role = 'owner' AND c.provider = 'sim' AND d.type = 'light'`); n != 1 {
		t.Errorf("starter lights = %d", n)
	}
	// Neither secret is stored as it was sent.
	if n := a.count(`SELECT count(*) FROM users WHERE password_hash LIKE '$argon2id$v=19$m=19456,t=2,p=1$%'`); n != 1 {
		t.Error("password is not stored as argon2id")
	}
}

func TestRegisterRejectsBadInput(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for name, tt := range map[string]struct{ body, field string }{
		"no name":           {`{"name":" ","email":"a@example.com","password":"correct horse"}`, "name"},
		"long name":         {`{"name":"` + strings.Repeat("a", 101) + `","email":"a@example.com","password":"correct horse"}`, "name"},
		"null byte in name": {`{"name":"a\u0000b","email":"a@example.com","password":"correct horse"}`, "name"},
		"no email":          {`{"name":"Dan","password":"correct horse"}`, "email"},
		"not an email":      {`{"name":"Dan","email":"dan","password":"correct horse"}`, "email"},
		"email with a name": {`{"name":"Dan","email":"Dan <dan@example.com>","password":"correct horse"}`, "email"},
		"short password":    {`{"name":"Dan","email":"a@example.com","password":"1234567"}`, "password"},
		"huge password":     {`{"name":"Dan","email":"a@example.com","password":"` + strings.Repeat("a", 129) + `"}`, "password"},
	} {
		t.Run(name, func(t *testing.T) {
			status, body := a.send("POST", "/auth/register", "", tt.body)
			if status != 400 || !strings.Contains(body, `"field":"`+tt.field+`"`) {
				t.Errorf("got %d %s", status, body)
			}
		})
	}
	if n := a.count(`SELECT count(*) FROM users`); n != 0 {
		t.Errorf("%d users were created", n)
	}
}

func TestRegisterTwice(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.register()
	status, body := a.send("POST", "/auth/register", "", `{"name":"X","email":"DAN@example.com","password":"another password"}`)
	if status != 409 || !strings.Contains(body, "email_taken") {
		t.Errorf("got %d %s", status, body)
	}
	if n := a.count(`SELECT count(*) FROM homes`); n != 1 {
		t.Errorf("homes = %d: the failed sign-up left one behind", n)
	}
}

func TestLogin(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.register()
	a.session("/auth/login", `{"email":" DAN@example.com","password":"correct horse"}`, 200)

	_, wrongPassword := a.send("POST", "/auth/login", "", `{"email":"dan@example.com","password":"wrong"}`)
	status, unknownEmail := a.send("POST", "/auth/login", "", `{"email":"nobody@example.com","password":"wrong"}`)
	if status != 401 || wrongPassword != unknownEmail || !strings.Contains(unknownEmail, "invalid_credentials") {
		t.Errorf("replies differ: %s vs %s", wrongPassword, unknownEmail)
	}
	if status, _ := a.send("POST", "/auth/login", "", `{"email":"a\u0000@example.com","password":"wrong"}`); status != 401 {
		t.Errorf("null byte: got %d", status)
	}
}

// An unknown email must cost a password check too, or the reply time would
// reveal which emails have accounts.
func TestLoginTimeDoesNotRevealAccounts(t *testing.T) {
	a := newAPI(t)
	a.register()
	fastest := func(email string) time.Duration {
		best := time.Hour
		for range 4 {
			start := time.Now()
			a.service.Login(t.Context(), email, "wrong")
			best = min(best, time.Since(start))
		}
		return best
	}
	known, unknown := fastest("dan@example.com"), fastest("nobody@example.com")
	if unknown < known/3 {
		t.Errorf("unknown email %s, known email %s", unknown, known)
	}
}

func (a *api) loginFrom(ip, password string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"email":"DAN@example.com","password":"`+password+`"}`))
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	return rec
}

func TestWrongPasswordsBlockOnlyTheirSender(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.register()
	for range loginsPerEmailAndIP {
		a.loginFrom("203.0.113.1", "wrong")
	}
	blocked := a.loginFrom("203.0.113.1", "correct horse")
	if blocked.Code != 429 || blocked.Header().Get("Retry-After") == "" {
		t.Errorf("attacker: got %d, Retry-After %q", blocked.Code, blocked.Header().Get("Retry-After"))
	}
	if owner := a.loginFrom("198.51.100.7", "correct horse"); owner.Code != 200 {
		t.Errorf("the owner was locked out: got %d", owner.Code)
	}
}

// Guessing one account from many addresses still meets a limit, and one
// address alone can never reach it.
func TestLoginsPerEmailHaveACeiling(t *testing.T) {
	t.Parallel()
	if perAddress := attemptsPerIP * int(loginWindow/ipWindow); loginsPerEmail <= perAddress {
		t.Fatalf("one address can send %d, enough to block an account at %d", perAddress, loginsPerEmail)
	}
	h := NewHandler(slog.New(slog.DiscardHandler), nil, web.ClientIP(""))
	for range loginsPerEmail {
		h.byEmail.Allow("dan@example.com")
	}
	rec := httptest.NewRecorder()
	h.login(rec, httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"email":"dan@example.com","password":"x"}`)))
	if rec.Code != 429 {
		t.Errorf("got %d", rec.Code)
	}
}

func TestSignUpIsRateLimitedPerAddress(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for range attemptsPerIP {
		a.send("POST", "/auth/register", "", `{}`)
	}
	if status, _ := a.send("POST", "/auth/register", "", `{}`); status != 429 {
		t.Errorf("got %d", status)
	}
}

func TestRefreshRotates(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first := a.register()
	status, body := a.refresh(first.RefreshToken)
	if status != 200 {
		t.Fatalf("got %d %s", status, body)
	}
	var second Session
	json.Unmarshal([]byte(body), &second)
	if second.RefreshToken == first.RefreshToken {
		t.Error("the refresh token did not change")
	}
	if status, _ := a.send("GET", "/me", second.AccessToken, ""); status != 200 {
		t.Errorf("me after refresh: %d", status)
	}
	if status, _ := a.refresh(second.RefreshToken); status != 200 {
		t.Errorf("second refresh: %d", status)
	}
}

func TestReusedRefreshTokenRevokesOnlyThatSignIn(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	phoneA := a.register()
	phoneB := a.session("/auth/login", `{"email":"dan@example.com","password":"correct horse"}`, 200)
	_, body := a.refresh(phoneA.RefreshToken)
	var newA Session
	json.Unmarshal([]byte(body), &newA)

	if status, _ := a.refresh(phoneA.RefreshToken); status != 401 {
		t.Errorf("reused token: got %d", status)
	}
	if status, _ := a.refresh(newA.RefreshToken); status != 401 {
		t.Errorf("newest token of the stolen family: got %d", status)
	}
	if status, _ := a.refresh(phoneB.RefreshToken); status != 200 {
		t.Errorf("the other phone was signed out: %d", status)
	}
}

func TestSimultaneousRefreshHasOneWinner(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	s := a.register()
	var wg sync.WaitGroup
	statuses := make([]int, 5)
	for i := range statuses {
		wg.Go(func() { statuses[i], _ = a.refresh(s.RefreshToken) })
	}
	wg.Wait()
	wins := 0
	for _, status := range statuses {
		if status == 200 {
			wins++
		} else if status != 401 {
			t.Errorf("unexpected status %d", status)
		}
	}
	if wins != 1 {
		t.Errorf("winners = %d, statuses %v", wins, statuses)
	}
}

// While one refresh is still being saved, a sign-out or a reused token must
// wait for it. Otherwise the token it is creating would escape being revoked.
func TestRevokingWaitsForARefreshInProgress(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		path       string
		useOld     bool
		wantStatus int
	}{
		"sign-out":         {"/auth/logout", false, 204},
		"reused old token": {"/auth/refresh", true, 401},
		"same token twice": {"/auth/refresh", false, 401},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			old := a.register()
			_, body := a.refresh(old.RefreshToken)
			var current Session
			json.Unmarshal([]byte(body), &current)

			// A refresh that has done its work but not committed yet.
			tx, err := a.pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(t.Context())
			newest, valid, err := a.service.rotate(t.Context(), a.service.queries.WithTx(tx), current.RefreshToken)
			if err != nil || !valid {
				t.Fatalf("rotate: %v, valid %v", err, valid)
			}

			token := current.RefreshToken
			if tt.useOld {
				token = old.RefreshToken
			}
			status := make(chan int, 1)
			go func() {
				code, _ := a.send("POST", tt.path, "", `{"refresh_token":"`+token+`"}`)
				status <- code
			}()
			select {
			case code := <-status:
				t.Fatalf("did not wait: got %d", code)
			case <-time.After(300 * time.Millisecond):
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			if code := <-status; code != tt.wantStatus {
				t.Errorf("got %d, want %d", code, tt.wantStatus)
			}
			if code, _ := a.refresh(newest.RefreshToken); code != 401 {
				t.Errorf("the token created meanwhile still works: %d", code)
			}
		})
	}
}

func TestRefreshTokenExpires(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	s := a.register()
	a.service.now = func() time.Time { return time.Now().Add(refreshLifetime + time.Minute) }
	if status, _ := a.refresh(s.RefreshToken); status != 401 {
		t.Errorf("got %d", status)
	}
}

func TestLogout(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	s := a.register()
	for _, token := range []string{s.RefreshToken, s.RefreshToken, "unknown"} {
		if status, _ := a.send("POST", "/auth/logout", "", `{"refresh_token":"`+token+`"}`); status != 204 {
			t.Errorf("logout: got %d", status)
		}
	}
	if status, _ := a.refresh(s.RefreshToken); status != 401 {
		t.Errorf("refresh after logout: got %d", status)
	}
}

func TestMeNeedsAValidToken(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	s := a.register()
	for name, token := range map[string]string{"none": "", "garbage": "x", "refresh token": s.RefreshToken} {
		if status, body := a.send("GET", "/me", token, ""); status != 401 || !strings.Contains(body, "unauthorized") {
			t.Errorf("%s: got %d %s", name, status, body)
		}
	}
	if _, err := a.pool.Exec(t.Context(), "DELETE FROM users"); err != nil {
		t.Fatal(err)
	}
	if status, _ := a.send("GET", "/me", s.AccessToken, ""); status != 401 {
		t.Errorf("deleted user: got %d", status)
	}
}
