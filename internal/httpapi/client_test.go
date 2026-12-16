package httpapi

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"omniquota/internal/quota"
)

func TestProxyProfile(t *testing.T) {
	var calls atomic.Int32
	var open atomic.Bool
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.RequestURI() != "/v1/models" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected request")
		}
		switch r.Header.Get("Authorization") {
		case "":
			if !open.Load() {
				w.WriteHeader(401)
				return
			}
		case "Bearer valid":
		case "Bearer redirect":
			http.Redirect(w, r, "/other", 302)
			return
		case "Bearer malformed":
			fmt.Fprint(w, "{}")
			return
		default:
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"object":"list","data":[]}`)
	}))
	defer api.Close()
	h := Handler{Cache: &Cache{ready: true}, Clients: map[[32]byte]quota.Profile{sha256.Sum256([]byte("owner")): {Mode: "detailed"}},
		Proxy: NewClientAuth(api.URL, quota.Profile{Mode: "aggregate"}, map[[32]byte]bool{sha256.Sum256([]byte("blocked")): true})}
	check := func(key string, want int, n int32) {
		t.Helper()
		calls.Store(0)
		req := httptest.NewRequest("GET", "/v1/quota?profile=owner", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Cookie", "private")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want || calls.Load() != n || key != "owner" && strings.Contains(w.Body.String(), "detailed") {
			t.Errorf("%s: %d (%d calls)", key, w.Code, calls.Load())
		}
	}
	check("owner", 200, 0)
	check("blocked", 401, 0)
	check("valid", 200, 2)
	check("valid", 200, 2)
	check("invalid", 401, 2)
	check("bad key", 401, 0)
	check("redirect", 503, 2)
	check("malformed", 503, 2)
	open.Store(true)
	check("valid", 503, 1)
}
