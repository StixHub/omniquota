package httpapi

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"omniquota/internal/quota"
)

func TestQuota(t *testing.T) {
	var calls atomic.Int32
	x := 0.
	cache := &Cache{}
	fetch := func(context.Context) ([]quota.Reading, error) {
		calls.Add(1)
		return []quota.Reading{{ID: "x", Provider: "codex", Scope: "main", Seconds: 3600, Remaining: &x, Observed: time.Now().UTC()}}, nil
	}
	a := quota.Account{ID: "x", Provider: "codex", Alias: "Blue", Email: "demo@example.invalid"}
	clients := map[[32]byte]quota.Profile{
		sha256.Sum256([]byte("owner")): {Mode: "detailed", Fields: []string{"email"}, Accounts: []quota.Account{a}, MaxAge: time.Minute},
		sha256.Sum256([]byte("team")):  {Mode: "aggregate", Accounts: []quota.Account{a}, MaxAge: time.Minute},
	}
	h := Handler{Clients: clients, Cache: cache}
	check := func(auth string, code int, want string) {
		r := httptest.NewRequest("GET", "/v1/quota?profile=owner", nil)
		r.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != code || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, want) || (auth != "Bearer owner" && strings.Contains(body, "demo@")) {
			t.Errorf("%d %s", w.Code, body)
		}
	}
	fail := func(context.Context) ([]quota.Reading, error) { return nil, errors.New("source error") }
	cache.refresh(t.Context(), fail)
	check("Bearer team", 503, "")
	check("Bearer other", 401, "")
	check("Basic owner", 401, "")
	check("", 401, "")
	cache.refresh(t.Context(), fetch)
	check("Bearer owner", 200, "demo@")
	check("Bearer team", 200, `"remaining_percent":0`)
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() { check("Bearer team", 200, `"method":"mean"`) })
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	cache.refresh(t.Context(), fail)
	check("Bearer team", 200, `"remaining_percent":null`)
	check("Bearer owner", 200, `"state":"stale"`)
	delete(clients, sha256.Sum256([]byte("owner")))
	check("Bearer owner", 401, "")
	for _, test := range []struct {
		method, path string
		code         int
	}{{"POST", "/v1/quota", 405}, {"GET", "/v1/other", 404}, {"GET", "/v1/quota", 401}} {
		r := httptest.NewRequest(test.method, test.path, nil)
		r.Header["Authorization"] = []string{"Bearer team", "Bearer team"}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.code {
			t.Error(w.Code)
		}
	}
}

func TestRefreshLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var c Cache
	n := 0
	c.Run(ctx, time.Millisecond, func(context.Context) ([]quota.Reading, error) {
		n++
		if n == 2 {
			cancel()
		}
		return nil, nil
	})
	if _, ok := c.snapshot(); !ok || n != 2 {
		t.Fatal(n)
	}
}
