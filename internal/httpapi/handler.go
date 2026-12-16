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
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != "/v1/quota" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	profile, ok := h.Clients[sha256.Sum256([]byte(key))]
	if !ok || key == "" || !strings.EqualFold(scheme, "Bearer") || len(r.Header.Values("Authorization")) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	rows, ready := h.Cache.snapshot()
	if !ready {
		http.Error(w, "quota unavailable", http.StatusServiceUnavailable)
		return
	}
	body, err := json.Marshal(quota.View(profile, rows, time.Now()))
	if err != nil {
		http.Error(w, "quota unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}
