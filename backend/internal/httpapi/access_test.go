package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"

	"nestiq/backend/internal/auth"
	"nestiq/backend/internal/device"
	"nestiq/backend/internal/home"
	"nestiq/backend/internal/provider"
	"nestiq/backend/internal/realtime"
	"nestiq/backend/internal/testdb"
	"nestiq/backend/internal/web"
)

const testSecret = "0123456789abcdef0123456789abcdef"

type system struct {
	t      *testing.T
	router chi.Router
	server *httptest.Server
	hub    *realtime.Hub
}

// newSystem is the whole API, wired as in main, with the real simulator.
func newSystem(t *testing.T) *system {
	t.Helper()
	pool, log := testdb.New(t), quietLogger()
	hub, tokens := realtime.NewHub(), auth.NewTokens(testSecret)
	accounts, err := auth.NewService(pool, tokens, hub.CloseSession)
	if err != nil {
		t.Fatal(err)
	}
	devices := device.NewService(log, pool, hub, func(string) (provider.Provider, error) {
		return provider.NewSim(provider.SimNormal), nil
	})
	accountRoutes := auth.NewHandler(log, accounts, web.ClientIP(""))
	router := NewRouter(log, databaseUp,
		accountRoutes.Routes,
		home.NewHandler(log, pool, accountRoutes.RequireUser).Routes,
		device.NewHandler(log, devices, accountRoutes.RequireUser).Routes,
		realtime.NewHandler(log, hub, tokens, accounts.SessionActive).Routes,
	)
	server := httptest.NewServer(router)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		devices.Shutdown(ctx)
		hub.Shutdown(ctx)
		server.Close()
	})
	return &system{t, router, server, hub}
}

func (s *system) call(method, path, token, body string) (int, string) {
	s.t.Helper()
	req, _ := http.NewRequest(method, s.server.URL+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", uuid.New().String())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	reply, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(reply)
}

type person struct {
	auth.Session
	home, light string
}

func (s *system) person(email string) person {
	s.t.Helper()
	var p person
	_, body := s.call("POST", "/v1/auth/register", "", `{"name":"P","email":"`+email+`","password":"correct horse"}`)
	json.Unmarshal([]byte(body), &p.Session)
	var homes struct{ Homes []struct{ ID string } }
	_, body = s.call("GET", "/v1/homes", p.AccessToken, "")
	if err := json.Unmarshal([]byte(body), &homes); err != nil || len(homes.Homes) != 1 {
		s.t.Fatalf("homes: %s", body)
	}
	p.home = homes.Homes[0].ID
	var devices struct{ Devices []struct{ ID string } }
	_, body = s.call("GET", "/v1/homes/"+p.home+"/devices", p.AccessToken, "")
	if err := json.Unmarshal([]byte(body), &devices); err != nil || len(devices.Devices) != 2 {
		s.t.Fatalf("devices: %s", body)
	}
	p.light = devices.Devices[0].ID
	return p
}

func (s *system) dial() *websocket.Conn {
	s.t.Helper()
	conn, _, err := websocket.Dial(s.t.Context(), s.server.URL+"/v1/ws", nil)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func (s *system) connect(token string) *websocket.Conn {
	s.t.Helper()
	conn := s.dial()
	if err := wsjson.Write(s.t.Context(), conn, map[string]string{"type": "auth", "token": token}); err != nil {
		s.t.Fatal(err)
	}
	if e := s.read(conn); e["type"] != "ready" {
		s.t.Fatalf("got %v, want ready", e)
	}
	return conn
}

func (s *system) read(conn *websocket.Conn) map[string]any {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 3*time.Second)
	defer cancel()
	var e map[string]any
	if err := wsjson.Read(ctx, conn, &e); err != nil {
		s.t.Fatalf("read: %v", err)
	}
	return e
}

const turnOn = `{"capability":"power","value":true}`

// Routes that work without signing in. Everything else must be in the table in
// TestAnotherUsersThingsAreInvisible.
var publicRoutes = map[string]bool{
	"GET /healthz": true, "GET /readyz": true,
	"POST /v1/auth/register": true, "POST /v1/auth/login": true,
	"POST /v1/auth/refresh": true, "POST /v1/auth/logout": true,
	"GET /v1/ws": true, // checks its first message: see TestSocketNeedsAValidToken
}

func TestAnotherUsersThingsAreInvisible(t *testing.T) {
	t.Parallel()
	s := newSystem(t)
	alice, bob := s.person("alice@example.com"), s.person("bob@example.com")

	// Bob on another phone, signed out while its access token is still fresh.
	var signedOut auth.Session
	_, body := s.call("POST", "/v1/auth/login", "", `{"email":"bob@example.com","password":"correct horse"}`)
	json.Unmarshal([]byte(body), &signedOut)
	s.call("POST", "/v1/auth/logout", "", `{"refresh_token":"`+signedOut.RefreshToken+`"}`)

	// path and body point at Bob's things. A list that takes no id must simply
	// not contain them.
	tests := map[string]struct {
		path, body string
		wantStatus int
	}{
		"GET /v1/me":                           {"/v1/me", "", 200},
		"GET /v1/homes":                        {"/v1/homes", "", 200},
		"GET /v1/homes/{homeID}/devices":       {"/v1/homes/" + bob.home + "/devices", "", 404},
		"POST /v1/devices/{deviceID}/commands": {"/v1/devices/" + bob.light + "/commands", turnOn, 404},
	}

	chi.Walk(s.router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		name := method + " " + route
		if _, tested := tests[name]; !tested && !publicRoutes[name] {
			t.Errorf("%s has no access test: add it to this table", name)
		}
		return nil
	})

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			method, _, _ := strings.Cut(name, " ")
			status, body := s.call(method, tt.path, alice.AccessToken, tt.body)
			if status != tt.wantStatus {
				t.Errorf("Alice got %d %s", status, body)
			}
			for _, secret := range []string{bob.home, bob.light, bob.User.ID.String(), bob.User.Email} {
				if strings.Contains(body, secret) {
					t.Errorf("the reply contains Bob's %s", secret)
				}
			}
			if status, _ := s.call(method, tt.path, "", tt.body); status != 401 {
				t.Errorf("signed out: got %d", status)
			}
			if status, _ := s.call(method, tt.path, signedOut.AccessToken, tt.body); status != 401 {
				t.Errorf("after signing out: got %d", status)
			}
			// The same request works for Bob, so the 404 is about who asks.
			if status, body := s.call(method, tt.path, bob.AccessToken, tt.body); status >= 300 {
				t.Errorf("Bob got %d %s", status, body)
			}
		})
	}
	if missing, _ := s.call("GET", "/v1/homes/not-an-id/devices", alice.AccessToken, ""); missing != 404 {
		t.Errorf("malformed id: got %d", missing)
	}
}

func TestBothPhonesSeeTheChangeAndStrangersDoNot(t *testing.T) {
	t.Parallel()
	s := newSystem(t)
	alice, bob := s.person("alice@example.com"), s.person("bob@example.com")
	phoneA, phoneB, stranger := s.connect(alice.AccessToken), s.connect(alice.AccessToken), s.connect(bob.AccessToken)

	start := time.Now()
	if status, body := s.call("POST", "/v1/devices/"+alice.light+"/commands", alice.AccessToken, turnOn); status != 202 {
		t.Fatalf("got %d %s", status, body)
	}
	for name, phone := range map[string]*websocket.Conn{"A": phoneA, "B": phoneB} {
		e := s.read(phone)
		if e["type"] != "device.state" || e["device_id"] != alice.light || e["state"].(map[string]any)["power"] != true {
			t.Errorf("phone %s got %v", name, e)
		}
		if e := s.read(phone); e["type"] != "command.result" || e["status"] != "done" {
			t.Errorf("phone %s got %v", name, e)
		}
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %s", took)
	}

	// Bob's next event is about his own light, so Alice's never reached him.
	s.call("POST", "/v1/devices/"+bob.light+"/commands", bob.AccessToken, turnOn)
	if e := s.read(stranger); e["device_id"] != bob.light {
		t.Errorf("Bob received %v", e)
	}
}

// expectClosing checks that the phone is told why in a message, and only then
// disconnected. Some hosting proxies drop the close code.
func expectClosing(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, data, err := conn.Read(ctx); string(data) != `{"type":"closing","code":4401}` {
		t.Errorf("got %q, %v", data, err)
	}
	if _, data, err := conn.Read(ctx); websocket.CloseStatus(err) != realtime.CloseUnauthorized {
		t.Errorf("after the message: got %q, %v", data, err)
	}
}

func TestSocketNeedsAValidToken(t *testing.T) {
	t.Parallel()
	s := newSystem(t)
	alice := s.person("alice@example.com")
	s.call("POST", "/v1/auth/logout", "", `{"refresh_token":"`+alice.RefreshToken+`"}`)

	for name, message := range map[string]string{
		"not json":      `hello`,
		"wrong type":    `{"type":"hello","token":"` + alice.AccessToken + `"}`,
		"bad token":     `{"type":"auth","token":"x"}`,
		"signed out":    `{"type":"auth","token":"` + alice.AccessToken + `"}`,
		"refresh token": `{"type":"auth","token":"` + alice.RefreshToken + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			conn := s.dial()
			conn.Write(t.Context(), websocket.MessageText, []byte(message))
			expectClosing(t, conn)
		})
	}
}

func TestSocketClosesWithoutAuth(t *testing.T) {
	t.Parallel()
	s := newSystem(t)
	conn := s.dial()
	start := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	if _, _, err := conn.Read(ctx); err == nil || ctx.Err() != nil {
		t.Errorf("still open: %v", err)
	}
	if took := time.Since(start); took < 4*time.Second || took > 7*time.Second {
		t.Errorf("closed after %s, want about 5s", took)
	}
}

func TestSignOutClosesOnlyThatPhone(t *testing.T) {
	t.Parallel()
	s := newSystem(t)
	alice := s.person("alice@example.com")
	var second auth.Session
	_, body := s.call("POST", "/v1/auth/login", "", `{"email":"alice@example.com","password":"correct horse"}`)
	json.Unmarshal([]byte(body), &second)
	phoneA, phoneB := s.connect(alice.AccessToken), s.connect(second.AccessToken)

	s.call("POST", "/v1/auth/logout", "", `{"refresh_token":"`+alice.RefreshToken+`"}`)
	expectClosing(t, phoneA)
	s.call("POST", "/v1/devices/"+alice.light+"/commands", second.AccessToken, turnOn)
	if e := s.read(phoneB); e["type"] != "device.state" {
		t.Errorf("phone B got %v", e)
	}
}

func TestSocketClosesWhenTheTokenExpires(t *testing.T) {
	t.Parallel()
	s := newSystem(t)
	alice := s.person("alice@example.com")
	identity, _ := auth.NewTokens(testSecret).Verify(alice.AccessToken)
	short, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": "nestiq", "sub": identity.UserID.String(), "sid": identity.SessionID.String(),
		"exp": time.Now().Add(3 * time.Second).Unix(),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	conn := s.connect(short)
	expectClosing(t, conn)
}

func TestReusedRefreshTokenClosesTheSocket(t *testing.T) {
	t.Parallel()
	s := newSystem(t)
	alice := s.person("alice@example.com")
	phone := s.connect(alice.AccessToken)
	refresh := `{"refresh_token":"` + alice.RefreshToken + `"}`
	if status, _ := s.call("POST", "/v1/auth/refresh", "", refresh); status != 200 {
		t.Fatalf("first refresh: %d", status)
	}
	if status, _ := s.call("POST", "/v1/auth/refresh", "", refresh); status != 401 {
		t.Fatalf("reuse: %d", status)
	}
	expectClosing(t, phone)
}
