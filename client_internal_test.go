package gobluetti

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// TestDefaultAPITimeout pins the default the documentation promises: a gateway
// that accepts a request and never answers holds a call for 30 seconds, while
// SSO keeps its own default.
func TestDefaultAPITimeout(t *testing.T) {
	if got := apiHTTPClient.Timeout; got != 30*time.Second {
		t.Errorf("default API client timeout = %v, want 30s", got)
	}
	if apiHTTPClient == defaultHTTPClient {
		t.Error("API and SSO share one default client, want separate defaults")
	}
}

// TestFreshTokenRejected covers a token the client itself renewed: within 5
// minutes the cloud rejecting it is an outage, not a reason to renew again.
func TestFreshTokenRejected(t *testing.T) {
	var rejecting atomic.Bool
	var calls, refreshes atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		if rejecting.Load() {
			_, _ = io.WriteString(w, `{"msgId":"m","msgCode":800}`) // the test reads the client's result
			return
		}
		_, _ = io.WriteString(w, `{"msgId":"m","msgCode":0,"data":[]}`)
	})
	mux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, _ *http.Request) {
		refreshes.Add(1)
		_, _ = io.WriteString(w, `{"access_token":"new","expires_in":2592000}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := NewClient(&Auth{SSOURL: srv.URL}, &Token{AccessToken: "old", RefreshToken: "ref"})
	c.GatewayURL = srv.URL

	steps := []struct {
		name          string
		rejecting     bool
		age           time.Duration // since the last renewal; 0 leaves it as it is
		wantErr       bool
		wantCalls     int32
		wantRefreshes int32
	}{
		{name: "caller's token rejected, renewed one too", rejecting: true, wantErr: true, wantCalls: 2, wantRefreshes: 1},
		{name: "fresh token rejected", rejecting: true, age: time.Minute, wantErr: true, wantCalls: 1},
		{name: "the cloud recovers", age: 2 * time.Minute, wantCalls: 1},
		{name: "token rejected after 6 minutes", rejecting: true, age: 6 * time.Minute, wantErr: true, wantCalls: 2, wantRefreshes: 1},
	}
	for _, st := range steps {
		if st.age != 0 {
			c.renewed = time.Now().Add(-st.age)
		}
		rejecting.Store(st.rejecting)
		calls.Store(0)
		refreshes.Store(0)
		_, err := c.Devices(t.Context())
		if (err != nil) != st.wantErr {
			t.Fatalf("%s: Devices() error = %v, want an error = %t", st.name, err, st.wantErr)
		}
		if apiErr, isAPI := errors.AsType[*APIError](err); st.wantErr && (!isAPI || apiErr.MsgCode != 800 || errors.Is(err, ErrLoginRequired)) {
			t.Errorf("%s: Devices() error = %v, want *APIError with MsgCode 800 and not ErrLoginRequired", st.name, err)
		}
		if n, m := calls.Load(), refreshes.Load(); n != st.wantCalls || m != st.wantRefreshes {
			t.Errorf("%s: %d gateway calls and %d refreshes, want %d and %d", st.name, n, m, st.wantCalls, st.wantRefreshes)
		}
	}
}
