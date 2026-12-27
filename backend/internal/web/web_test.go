package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestDecodeRejectsBadBodies(t *testing.T) {
	tests := map[string]string{
		"empty":         ``,
		"not json":      `hello`,
		"wrong type":    `{"name":5}`,
		"unknown field": `{"name":"a","admin":true}`,
		"two values":    `{"name":"a"}{"name":"b"}`,
		"too large":     `{"name":"` + strings.Repeat("a", maxBodyBytes) + `"}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			var dst struct {
				Name string `json:"name"`
			}
			rec := httptest.NewRecorder()
			if Decode(rec, httptest.NewRequest("POST", "/", strings.NewReader(body)), &dst) {
				t.Fatal("body was accepted")
			}
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"invalid_input"`) {
				t.Errorf("got %d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestDecodeAcceptsAGoodBody(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}
	if !Decode(httptest.NewRecorder(), httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"a"}`)), &dst) || dst.Name != "a" {
		t.Fatalf("got %+v", dst)
	}
}

func TestLimiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // fake clock
		l := NewLimiter(2, time.Minute)
		for range 2 {
			if ok, _ := l.Allow("a"); !ok {
				t.Fatal("blocked too early")
			}
		}
		time.Sleep(15 * time.Second)
		if ok, wait := l.Allow("a"); ok || wait != 45*time.Second {
			t.Fatalf("third attempt: allowed=%v wait=%s", ok, wait)
		}
		if ok, _ := l.Allow("b"); !ok {
			t.Fatal("one key blocked another")
		}
		time.Sleep(45 * time.Second)
		if ok, _ := l.Allow("a"); !ok {
			t.Fatal("still blocked after the window")
		}
		l.Allow("a")
		l.Reset("a")
		if ok, _ := l.Allow("a"); !ok {
			t.Fatal("still blocked after Reset")
		}
	})
}

func TestLimiterForgetsOldKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := NewLimiter(1, time.Minute)
		for i := range 1000 {
			l.Allow(string(rune(i)))
		}
		time.Sleep(2 * time.Minute)
		l.Allow("new")
		if len(l.windows) != 1 {
			t.Fatalf("still holding %d keys", len(l.windows))
		}
	})
}

func TestClientIP(t *testing.T) {
	for remote, want := range map[string]string{
		"203.0.113.5:1234":            "203.0.113.5",
		"[::ffff:203.0.113.5]:1234":   "203.0.113.5",
		"[2001:db8:1:2:aaaa::1]:1234": "2001:db8:1:2::/64",
		"[2001:db8:1:2:bbbb::9]:99":   "2001:db8:1:2::/64", // same network, same key
		"[2001:db8:1:3::1]:1234":      "2001:db8:1:3::/64",
		"[fe80::1%eth0]:1234":         "fe80::/64",
		"not an address":              "not an address",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = remote
		if got := ClientIP("")(r); got != want {
			t.Errorf("%s: got %s, want %s", remote, got, want)
		}
	}
}

func TestClientIPBehindAProxy(t *testing.T) {
	const proxy = "100.64.0.2"
	for name, tt := range map[string]struct {
		values []string
		want   string
	}{
		"IPv4":           {[]string{"203.0.113.5"}, "203.0.113.5"},
		"IPv6":           {[]string{"2001:db8:1:2:aaaa::1"}, "2001:db8:1:2::/64"},
		"missing":        {nil, proxy},
		"not an address": {[]string{"hello"}, proxy},
		"a list":         {[]string{"203.0.113.5, 198.51.100.7"}, proxy},
		"sent twice":     {[]string{"203.0.113.5", "198.51.100.7"}, proxy},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = proxy + ":4000"
		r.Header["X-Real-Ip"] = tt.values
		if got := ClientIP("X-Real-IP")(r); got != tt.want {
			t.Errorf("%s: got %s, want %s", name, got, tt.want)
		}
		if got := ClientIP("")(r); got != proxy {
			t.Errorf("%s: the header was trusted without being configured: %s", name, got)
		}
	}
}
