package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"omniquota/internal/quota"
)

func TestQuickstart(t *testing.T) {
	t.Chdir("../..")
	handler, err := demo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	request := func(key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/quota", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if request("unknown").Code != 401 {
		t.Fatal("unexpected access")
	}
	deadline := time.Now().Add(3 * time.Second)
	for _, mode := range []string{"aggregate", "anonymous", "aliases", "detailed"} {
		key := "demo-only-" + mode + "-key"
		w := request(key)
		for w.Code == 503 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
			w = request(key)
		}
		var v quota.Response
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Mode != mode {
			t.Fatalf("unexpected %s response: %s", mode, w.Body)
		}
		if strings.Contains(w.Body.String(), "@") != (mode == "detailed") {
			t.Fatalf("incorrect email disclosure for %s", mode)
		}
		want := []float64{80, 20}
		if mode == "aggregate" {
			want = []float64{50}
		}
		if len(v.Items) != len(want) {
			t.Fatalf("unexpected %s item count", mode)
		}
		for i, item := range v.Items {
			if item.Remaining == nil || *item.Remaining != want[i] || item.State != "fresh" {
				t.Fatalf("unexpected %s reading: %s", mode, w.Body)
			}
		}
	}
}
