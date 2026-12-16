package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"omniquota/internal/quota"
)

// ClientAuth validates a caller against the configured proxy's client API.
type ClientAuth struct {
	Profile  quota.Profile
	Blocked  map[[32]byte]bool
	endpoint string
	client   *http.Client
}

func NewClientAuth(source string, profile quota.Profile, blocked map[[32]byte]bool) *ClientAuth {
	return &ClientAuth{Profile: profile, Blocked: blocked, endpoint: strings.TrimRight(source, "/") + "/v1/models",
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

var bearer = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func (a *ClientAuth) validate(ctx context.Context, key string) int {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	// Refuse to authenticate against an open or misrouted models endpoint.
	for _, candidate := range []string{"", key} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.endpoint, nil)
		if err != nil {
			return http.StatusServiceUnavailable
		}
		if candidate != "" {
			req.Header.Set("Authorization", "Bearer "+candidate)
		}
		resp, err := a.client.Do(req)
		if err != nil {
			return http.StatusServiceUnavailable
		}
		if candidate == "" {
			resp.Body.Close()
			if resp.StatusCode != 401 {
				return http.StatusServiceUnavailable
			}
			continue
		}
		defer resp.Body.Close()
		switch resp.StatusCode {
		case 401, 403:
			return http.StatusUnauthorized
		case 200:
			var list struct {
				Object string
				Data   []json.RawMessage
			}
			b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			if err == nil && len(b) < 4<<20 && json.Unmarshal(b, &list) == nil && list.Object == "list" && list.Data != nil {
				return http.StatusOK
			}
		}
	}
	return http.StatusServiceUnavailable
}
