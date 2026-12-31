package httpapi

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"omniquota/internal/quota"
)

type Handler struct {
	Clients map[[32]byte]quota.Profile
	Cache   *Cache
	Proxy   *ClientAuth
	Current func() bool
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	isT3 := r.URL.Path == "/v1/quota/t3"
	if !isT3 && r.URL.Path != "/v1/quota" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	digest := sha256.Sum256([]byte(key))
	profile, ok := h.Clients[digest]
	if !strings.EqualFold(scheme, "Bearer") || len(r.Header.Values("Authorization")) != 1 || !bearer.MatchString(key) {
		ok = false
	} else if !ok && h.Proxy != nil && !h.Proxy.Blocked[digest] {
		switch h.Proxy.validate(r.Context(), key) {
		case http.StatusOK:
			profile, ok = h.Proxy.Profile, true
		case http.StatusServiceUnavailable:
			http.Error(w, "authentication unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	rows, ready := h.Cache.snapshot()
	if !ready {
		http.Error(w, "quota unavailable", http.StatusServiceUnavailable)
		return
	}
	view := quota.View(profile, rows, time.Now())
	var payload any = view
	if isT3 {
		result := t3View(profile, view)
		if len(result.Accounts) == 0 {
			http.Error(w, "quota unavailable", http.StatusServiceUnavailable)
			return
		}
		payload = result
	}
	body, err := json.Marshal(payload)
	if err != nil || (h.Current != nil && !h.Current()) {
		http.Error(w, "quota unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}
