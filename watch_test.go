package gobluetti

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestParseFrames(t *testing.T) {
	tests := []struct {
		name string
		msg  string
		want []stompFrame
	}{
		{name: "heartbeat", msg: "\n"},
		{
			name: "connected",
			msg:  "CONNECTED\nversion:1.2\nuser-name:u42\n\n\x00",
			want: []stompFrame{{command: "CONNECTED", headers: map[string]string{"version": "1.2", "user-name": "u42"}}},
		},
		{
			name: "upstream ERROR with escaped colons",
			msg:  "ERROR\nmessage:{\"msgCode\"\\c805,\"message\"\\c\"token expired\"}\n\n\x00",
			want: []stompFrame{{command: "ERROR", headers: map[string]string{"message": `{"msgCode":805,"message":"token expired"}`}}},
		},
		{
			name: "two frames, CRLF, repeated header keeps the first",
			msg:  "\nMESSAGE\r\na:1\r\na:2\r\n\r\nbody1\x00\nMESSAGE\n\nbody2\x00",
			want: []stompFrame{
				{command: "MESSAGE", headers: map[string]string{"a": "1"}, body: "body1"},
				{command: "MESSAGE", headers: map[string]string{}, body: "body2"},
			},
		},
		{name: "backslash escapes", msg: "MESSAGE\nk:a\\\\nb\\nc\n\n\x00", want: []stompFrame{{command: "MESSAGE", headers: map[string]string{"k": "a\\nb\nc"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseFrames(tt.msg)
			if len(got) != len(tt.want) {
				t.Fatalf("parseFrames(%q) = %+v, want %+v", tt.msg, got, tt.want)
			}
			for i := range got {
				g, w := got[i], tt.want[i]
				if g.command != w.command || g.body != w.body || len(g.headers) != len(w.headers) {
					t.Errorf("parseFrames(%q)[%d] = %+v, want %+v", tt.msg, i, g, w)
				}
				for k, v := range w.headers {
					if g.headers[k] != v {
						t.Errorf("parseFrames(%q)[%d] header %q = %q, want %q", tt.msg, i, k, g.headers[k], v)
					}
				}
			}
		})
	}
}

// stompPeer is the server side of one test websocket connection.
type stompPeer struct {
	t  *testing.T
	ws *websocket.Conn
}

func (p stompPeer) next() stompFrame {
	for {
		var msg string
		if err := websocket.Message.Receive(p.ws, &msg); err != nil {
			return stompFrame{command: "EOF"}
		}
		if frames := parseFrames(msg); len(frames) > 0 {
			return frames[0]
		}
	}
}

func (p stompPeer) send(frame string) {
	if err := websocket.Message.Send(p.ws, frame); err != nil {
		p.t.Logf("fake gateway send: %v", err) // the client may already be gone
	}
}

// fakeWatchGateway runs session for every websocket connection; fail(n) can refuse
// attempt n (1-based) with HTTP 503 and a "maintenance page" body before the upgrade.
func fakeWatchGateway(t *testing.T, fail func(n int) bool, session func(n int, p stompPeer)) (url string, attempts func() []time.Time) {
	t.Helper()
	var mu sync.Mutex
	var times []time.Time
	ws := websocket.Handler(func(ws *websocket.Conn) {
		mu.Lock()
		n := len(times)
		mu.Unlock()
		session(n, stompPeer{t: t, ws: ws})
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/edgeiotgw/ws-coordination/websocket" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		times = append(times, time.Now())
		n := len(times)
		mu.Unlock()
		if fail != nil && fail(n) {
			http.Error(w, "maintenance page", http.StatusServiceUnavailable)
			return
		}
		ws.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() []time.Time {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(times)
	}
}

func newWatchClient(gatewayURL string, auth *Auth, tok Token) *Client {
	c := NewClient(auth, &tok)
	c.GatewayURL = gatewayURL
	c.backoff = 20 * time.Millisecond
	c.heartbeat = 20 * time.Millisecond
	return c
}

const connected = "CONNECTED\nversion:1.2\nheart-beat:0,20\nuser-name:u42\n\n\x00"

func notify(sn string) string {
	return "MESSAGE\ndestination:/ws-subscribe/user/u42/notify\n\n{\"data\":{\"message\":{\"deviceSn\":\"" + sn + "\"}}}\x00"
}

func TestWatchSession(t *testing.T) {
	gwURL, _ := fakeWatchGateway(t, nil, func(_ int, p stompPeer) {
		c := p.next()
		want := map[string]string{
			"accept-version": "1.0,1.1,2.0", "Authorization": "acc", "x-os": "open",
			"x-app-key": appKey, "x-app-ver": appVersion, "host": "127.0.0.1",
		}
		for k, v := range want {
			if c.headers[k] != v {
				t.Errorf("CONNECT header %q = %q, want %q", k, c.headers[k], v)
			}
		}
		if c.command != "CONNECT" || c.headers["heart-beat"] == "" {
			t.Errorf("first frame = %+v, want CONNECT with heart-beat", c)
		}
		p.send(connected)
		if s := p.next(); s.command != "SUBSCRIBE" || s.headers["destination"] != "/ws-subscribe/user/u42/notify" || s.headers["ack"] != "auto" {
			t.Errorf("after CONNECTED got %+v, want SUBSCRIBE to /ws-subscribe/user/u42/notify with ack:auto", s)
		}
		var hb string
		if err := websocket.Message.Receive(p.ws, &hb); err != nil || hb != "\n" {
			t.Errorf("heartbeat = %q, %v, want \"\\n\"", hb, err)
		}
		p.send(notify("SN1"))
		p.send("MESSAGE\n\nnot json\x00")
		p.send(notify("SN2"))
		// the flat shape: deviceSn directly in data
		p.send("MESSAGE\ndestination:/ws-subscribe/user/u42/notify\n\n{\"message\":\"OK\",\"data\":{\"deviceSn\":\"SN3\"}}\x00")
		p.next() // wait until the client goes away
	})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var got []string
	err := newWatchClient(gwURL, nil, Token{AccessToken: "acc"}).Watch(ctx, func(sn string) {
		got = append(got, sn)
		if sn == "SN3" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Watch() after cancel error = %v, want context.Canceled", err)
	}
	if !slices.Equal(got, []string{"SN1", "SN2", "SN3"}) {
		t.Errorf("Watch() callbacks = %v, want [SN1 SN2 SN3]", got)
	}
}

func TestWatchReconnects(t *testing.T) {
	tests := []struct {
		name    string
		session func(n int, p stompPeer)
	}{
		{
			name: "CONNECTED without user-name",
			session: func(n int, p stompPeer) {
				p.next()
				if n == 1 {
					p.send("CONNECTED\nversion:1.2\n\n\x00")
					p.next()
					return
				}
				p.send(connected)
				p.next()
				p.send(notify("SN1"))
				p.next()
			},
		},
		{
			name: "silent server",
			session: func(n int, p stompPeer) {
				p.next()
				if n == 1 {
					p.send("CONNECTED\nheart-beat:20,0\nuser-name:u42\n\n\x00") // promises heartbeats, sends none
					p.next()
					time.Sleep(time.Second)
					return
				}
				p.send(connected)
				p.next()
				p.send(notify("SN1"))
				p.next()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gwURL, attempts := fakeWatchGateway(t, nil, tt.session)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			err := newWatchClient(gwURL, nil, Token{AccessToken: "acc"}).Watch(ctx, func(string) { cancel() })
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Watch() error = %v, want context.Canceled after the notification", err)
			}
			if n := len(attempts()); n < 2 {
				t.Errorf("Watch() made %d connections, want a reconnect", n)
			}
		})
	}
}

func TestWatchKeepAlive(t *testing.T) {
	// The gateway cuts a websocket the client left silent for 60s, and CONNECTED
	// can take minutes: newlines must flow before CONNECTED and after heart-beat:0,0.
	type gap struct {
		phase string
		after time.Duration
	}
	gaps := make(chan gap, 8)
	gwURL, _ := fakeWatchGateway(t, nil, func(_ int, p stompPeer) {
		p.next()
		readNewlines := func(phase string) {
			last := time.Now()
			for range 2 {
				var msg string
				if err := websocket.Message.Receive(p.ws, &msg); err != nil || msg != "\n" {
					t.Errorf("%s: got %q, %v, want a newline heartbeat", phase, msg, err)
					return
				}
				gaps <- gap{phase, time.Since(last)}
				last = time.Now()
			}
		}
		readNewlines("before CONNECTED")
		p.send("CONNECTED\nheart-beat:0,0\nuser-name:u42\n\n\x00") // what the BLUETTI gateway sends
		if s := p.next(); s.command != "SUBSCRIBE" {
			t.Errorf("after CONNECTED got %+v, want SUBSCRIBE", s)
		}
		readNewlines("after heart-beat:0,0")
		p.send(notify("SN1"))
		p.next()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := newWatchClient(gwURL, nil, Token{AccessToken: "acc"}).Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled after the notification", err)
	}
	close(gaps)
	n := 0
	for g := range gaps {
		n++
		if g.after > 3*20*time.Millisecond { // one step is 20ms here, 10s in production
			t.Errorf("%s: heartbeat came %v after the previous frame, want about one step (20ms)", g.phase, g.after)
		}
	}
	if n != 4 {
		t.Errorf("got %d heartbeats, want 2 before and 2 after CONNECTED", n)
	}
}

func TestWatchBackoff(t *testing.T) {
	gwURL, attempts := fakeWatchGateway(t, func(n int) bool { return n <= 2 || n == 4 }, func(n int, p stompPeer) {
		p.next()
		p.send(connected)
		p.next()
		if n == 5 {
			p.send(notify("SN1"))
		}
		// attempt 3 drops right after CONNECTED and SUBSCRIBE
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c := newWatchClient(gwURL, nil, Token{AccessToken: "acc"})
	c.backoff = 100 * time.Millisecond
	if err := c.Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled", err)
	}
	at := attempts()
	if len(at) != 5 {
		t.Fatalf("Watch() made %d attempts, want 5", len(at))
	}
	gaps := make([]time.Duration, 4)
	for i := range gaps {
		gaps[i] = at[i+1].Sub(at[i])
	}
	// failed, failed: 1x then 2x; then a session that reached CONNECTED resets to 1x.
	if gaps[0] < 100*time.Millisecond || gaps[1] < 200*time.Millisecond {
		t.Errorf("gaps after two failed dials = %v, %v, want >= 100ms, >= 200ms", gaps[0], gaps[1])
	}
	if gaps[2] < 100*time.Millisecond || gaps[2] >= 200*time.Millisecond {
		t.Errorf("gap after a CONNECTED session = %v, want reset to about 100ms", gaps[2])
	}
}

func TestWatchAuthError(t *testing.T) {
	const renewed = `{"access_token":"new","expires_in":3600}`
	tests := []struct {
		name           string
		msgCode        int
		ssoFirstStatus int // the status of the first refresh answer; 0 means ssoStatus
		ssoStatus      int
		ssoBody        string
		wantLogin      bool
		wantAuths      []string // the token of every CONNECT
	}{
		{name: "805 renewed", msgCode: 805, ssoStatus: http.StatusOK, ssoBody: renewed, wantAuths: []string{"old", "new"}},
		{name: "800 renewed", msgCode: 800, ssoStatus: http.StatusOK, ssoBody: renewed, wantAuths: []string{"old", "new"}},
		{name: "801 renewed", msgCode: 801, ssoStatus: http.StatusOK, ssoBody: renewed, wantAuths: []string{"old", "new"}},
		{name: "803 renewed", msgCode: 803, ssoStatus: http.StatusOK, ssoBody: renewed, wantAuths: []string{"old", "new"}},
		{name: "refresh rejected", msgCode: 805, ssoStatus: http.StatusBadRequest, ssoBody: `{"error":"invalid_grant"}`, wantLogin: true},
		{
			name: "sign-in server unavailable", msgCode: 805, ssoFirstStatus: http.StatusServiceUnavailable,
			ssoStatus: http.StatusOK, ssoBody: renewed, wantAuths: []string{"old", "old", "new"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var refreshes atomic.Int32
			sso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if refreshes.Add(1) == 1 && tt.ssoFirstStatus != 0 {
					w.WriteHeader(tt.ssoFirstStatus)
					return
				}
				w.WriteHeader(tt.ssoStatus)
				_, _ = w.Write([]byte(tt.ssoBody)) // the test reads Watch's result
			}))
			defer sso.Close()
			var auths []string
			var mu sync.Mutex
			gwURL, _ := fakeWatchGateway(t, nil, func(_ int, p stompPeer) {
				c := p.next()
				mu.Lock()
				auths = append(auths, c.headers["Authorization"])
				mu.Unlock()
				if c.headers["Authorization"] == "old" {
					p.send(fmt.Sprintf("ERROR\nmessage:{\"msgCode\"\\c%d,\"message\"\\c\"token expired\"}\n\n\x00", tt.msgCode))
					p.next()
					return
				}
				p.send(connected)
				p.next()
				p.send(notify("SN1"))
				p.next()
			})
			c := newWatchClient(gwURL, &Auth{SSOURL: sso.URL}, Token{AccessToken: "old", RefreshToken: "ref"})
			var saved atomic.Int32
			c.OnToken = func(*Token) { saved.Add(1) }
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			err := c.Watch(ctx, func(string) { cancel() })

			if tt.wantLogin {
				if !errors.Is(err, ErrLoginRequired) {
					t.Errorf("Watch() error = %v, want ErrLoginRequired", err)
				}
				return
			}
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Watch() error = %v, want context.Canceled after the notification", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(auths, tt.wantAuths) || saved.Load() != 1 {
				t.Errorf("CONNECT tokens = %v, OnToken calls = %d, want %v and 1", auths, saved.Load(), tt.wantAuths)
			}
		})
	}
}

func TestWatchFreshTokenRejected(t *testing.T) {
	var refreshes, saved atomic.Int32
	sso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		refreshes.Add(1)
		_, _ = w.Write([]byte(`{"access_token":"new","expires_in":2592000}`)) // the test reads Watch's result
	}))
	defer sso.Close()
	gwURL, attempts := fakeWatchGateway(t, nil, func(n int, p stompPeer) {
		c := p.next()
		if n < 5 {
			p.send("ERROR\nmessage:{\"msgCode\"\\c805}\n\n\x00")
			p.next()
			return
		}
		if got := c.headers["Authorization"]; got != "new" {
			t.Errorf("CONNECT %d token = %q, want the renewed one", n, got)
		}
		p.send(connected)
		p.next()
		p.send(notify("SN1"))
		p.next()
	})
	c := newWatchClient(gwURL, &Auth{SSOURL: sso.URL}, Token{AccessToken: "old", RefreshToken: "ref"})
	c.OnToken = func(*Token) { saved.Add(1) }
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := c.Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Errorf("Watch() error = %v, want context.Canceled after the notification", err)
	}
	if n, m := refreshes.Load(), saved.Load(); n != 1 || m != 1 {
		t.Errorf("Watch() made %d refreshes and %d OnToken calls, want 1 and 1", n, m)
	}
	// CONNECT 1 has the old token and 2 follows at once; 3 to 5 back off.
	times := attempts()
	if len(times) != 5 {
		t.Fatalf("Watch() connected %d times, want 5", len(times))
	}
	for i, want := range []time.Duration{c.backoff, 2 * c.backoff, 4 * c.backoff} {
		if got := times[i+2].Sub(times[i+1]); got < want {
			t.Errorf("delay before CONNECT %d = %v, want at least %v", i+3, got, want)
		}
	}
}

func TestWatchURL(t *testing.T) {
	tests := []struct {
		base, want string
	}{
		{"https://gw.bluettipower.com", "wss://gw.bluettipower.com/api/edgeiotgw/ws-coordination/websocket"},
		{"http://127.0.0.1:8080/", "ws://127.0.0.1:8080/api/edgeiotgw/ws-coordination/websocket"},
	}
	for _, tt := range tests {
		if got, err := watchURL(tt.base); err != nil || got != tt.want {
			t.Errorf("watchURL(%q) = %q, %v, want %q", tt.base, got, err, tt.want)
		}
	}
	c := NewClient(nil, &Token{})
	if got := c.apiBase(c.tok); !strings.HasPrefix(got, "https://gw.bluettipower.com") {
		t.Errorf("apiBase(no host, no gateway) = %q, want https://gw.bluettipower.com", got)
	}
}

func TestWatchUpdatesWithoutREST(t *testing.T) {
	push := readPush(t, "realtime-main")
	var rest atomic.Int32
	ws := websocket.Handler(func(ws *websocket.Conn) {
		p := stompPeer{t: t, ws: ws}
		p.next()
		p.send(connected)
		p.next()
		p.send("MESSAGE\ndestination:/ws-subscribe/user/u42/notify\n\n" + push + "\x00")
		p.next()
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/edgeiotgw/ws-coordination/websocket" {
			ws.ServeHTTP(w, r)
			return
		}
		rest.Add(1)
		<-r.Context().Done() // the REST API hangs
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var got Update
	err := newWatchClient(srv.URL, nil, Token{AccessToken: "acc"}).WatchUpdates(ctx, func(u Update) {
		got = u
		cancel()
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("WatchUpdates() error = %v, want context.Canceled after the push", err)
	}
	if got.SN != "SN1" || got.Values[FnSOC] != "80" || got.Values[FnACLoadPower] != "480" {
		t.Errorf("WatchUpdates() update = %+v, want SN1 with SOC 80 and AC load 480", got)
	}
	if n := rest.Load(); n != 0 {
		t.Errorf("WatchUpdates() made %d REST requests, want 0", n)
	}
}

func TestWatchSilentSession(t *testing.T) {
	gwURL, attempts := fakeWatchGateway(t, nil, func(n int, p stompPeer) {
		p.next()
		if n == 1 {
			p.send("CONNECTED\nheart-beat:0,0\nuser-name:u42\n\n\x00") // then nothing, as a quiet gateway
			p.next()
			p.next() // reads keep-alives until the client drops the session
			return
		}
		p.send(connected)
		p.next()
		p.send(notify("SN1"))
		p.next()
	})
	var log syncBuffer
	c := newWatchClient(gwURL, nil, Token{AccessToken: "acc"})
	c.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := c.Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled after the notification", err)
	}
	at := attempts()
	if len(at) != 2 {
		t.Fatalf("Watch() made %d connections, want 2", len(at))
	}
	// heart-beat:0,0 announces silence: only the push-liveness rule may end the session.
	if gap, want := at[1].Sub(at[0]), noPushSteps*20*time.Millisecond; gap < want || gap > 2*want {
		t.Errorf("reconnect after a silent heart-beat:0,0 session came after %v, want about %v", gap, want)
	}
	if line := log.String(); !strings.Contains(line, "no push for") {
		t.Errorf("Watch() log = %q, want a session end with \"no push for\"", line)
	}
}

// syncBuffer is a log sink that the session goroutine writes and the test reads.
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestWatchNoPush(t *testing.T) {
	gwURL, attempts := fakeWatchGateway(t, nil, func(n int, p stompPeer) {
		p.next()
		if n == 1 {
			p.send("CONNECTED\nheart-beat:20,0\nuser-name:u42\n\n\x00")
			p.next()
			go func() { _ = p.next() }() // drain keep-alives so the client's writes never block
			for {                        // heartbeats keep the socket busy, but the subscription stays empty
				if websocket.Message.Send(p.ws, "\n") != nil {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		p.send(connected)
		p.next()
		p.send(notify("SN1"))
		p.next()
	})
	var log syncBuffer
	c := newWatchClient(gwURL, nil, Token{AccessToken: "acc"})
	c.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var got []string
	err := c.Watch(ctx, func(sn string) {
		got = append(got, sn)
		cancel()
	})
	if !errors.Is(err, context.Canceled) || !slices.Equal(got, []string{"SN1"}) {
		t.Fatalf("Watch() = %v with callbacks %v, want context.Canceled after [SN1]", err, got)
	}
	at := attempts()
	if len(at) != 2 {
		t.Fatalf("Watch() made %d connections, want 2", len(at))
	}
	if gap, want := at[1].Sub(at[0]), noPushSteps*20*time.Millisecond; gap < want || gap > 2*want {
		t.Errorf("reconnect after a session with heartbeats but no push came after %v, want about %v", gap, want)
	}
	if line := log.String(); !strings.Contains(line, "no push for") || !strings.Contains(line, "connected=true") {
		t.Errorf("Watch() log = %q, want a session end with \"no push for\" and connected=true", line)
	}
}

func TestWatchLog(t *testing.T) {
	gwURL, _ := fakeWatchGateway(t, nil, func(n int, p stompPeer) {
		p.next()
		if n == 1 {
			p.next() // CONNECT unanswered, as the gateway did on 2026-11-30
			return
		}
		p.send(connected)
		p.next()
		p.send(notify("SN1"))
		p.next()
	})
	var log syncBuffer
	c := newWatchClient(gwURL, nil, Token{AccessToken: "secret-access", RefreshToken: "secret-refresh"})
	c.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := c.Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled after the notification", err)
	}
	out := log.String()
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 1 || !strings.Contains(out, "level=INFO") || !strings.Contains(out, "no CONNECTED") ||
		!strings.Contains(out, "connected=false") || !strings.Contains(out, "pushes=0") || !strings.Contains(out, "retry_in=") {
		t.Errorf("Watch() log = %q, want one INFO line: no CONNECTED, connected=false, pushes=0, retry_in", out)
	}
	for _, attr := range []string{`heart_beat=""`, `last_frame=""`, "frames=0", "heartbeats=0", "connect_wait=", "since_last_frame="} {
		if !strings.Contains(out, attr) {
			t.Errorf("Watch() log = %q, want %s", out, attr)
		}
	}
	for _, secret := range []string{"secret-access", "secret-refresh", "u42"} {
		if strings.Contains(out, secret) {
			t.Errorf("Watch() log = %q, must not contain %q", out, secret)
		}
	}
}

func TestWatchLogFrames(t *testing.T) {
	gwURL, _ := fakeWatchGateway(t, nil, func(n int, p stompPeer) {
		p.next()
		if n == 1 {
			p.send(connected)
			p.next() // SUBSCRIBE
			p.send("\n")
			p.send("\n")
			p.send(notify("SN1"))
			return // the gateway closes the websocket
		}
		p.send(connected)
		p.next()
		p.send(notify("SN2"))
		p.next()
	})
	var log syncBuffer
	c := newWatchClient(gwURL, nil, Token{AccessToken: "secret-access"})
	c.Logger = slog.New(slog.NewJSONHandler(&log, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := c.Watch(ctx, func(sn string) {
		if sn == "SN2" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled after the second session's push", err)
	}
	out := log.String()
	first, _, _ := strings.Cut(out, "\n")
	var line struct {
		Connected      bool   `json:"connected"`
		Pushes         int    `json:"pushes"`
		HeartBeat      string `json:"heart_beat"`
		Frames         int    `json:"frames"`
		Heartbeats     int    `json:"heartbeats"`
		LastFrame      string `json:"last_frame"`
		ConnectWait    *int64 `json:"connect_wait"`
		SinceLastFrame *int64 `json:"since_last_frame"`
	}
	if err := json.Unmarshal([]byte(first), &line); err != nil {
		t.Fatalf("Watch() first log line = %q, not JSON: %v", first, err)
	}
	if !line.Connected || line.Pushes != 1 || line.HeartBeat != "0,20" || line.Frames != 4 ||
		line.Heartbeats != 2 || line.LastFrame != "MESSAGE" || line.ConnectWait == nil || line.SinceLastFrame == nil {
		t.Errorf("Watch() first session line = %q, want connected, pushes 1, heart_beat 0,20, frames 4, heartbeats 2, last_frame MESSAGE, connect_wait, since_last_frame", first)
	}
	for _, secret := range []string{"secret-access", "u42", "destination", "/notify"} {
		if strings.Contains(out, secret) {
			t.Errorf("Watch() log = %q, must not contain %q", out, secret)
		}
	}
}

func TestWatchLogAuthRenewal(t *testing.T) {
	sso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"secret-new","expires_in":3600}`)) // the test reads Watch's log
	}))
	defer sso.Close()
	gwURL, _ := fakeWatchGateway(t, nil, func(n int, p stompPeer) {
		p.next()
		if n == 1 {
			p.send("ERROR\nmessage:{\"msgCode\"\\c805,\"message\"\\c\"token expired\"}\n\n\x00")
			p.next()
			return
		}
		p.send(connected)
		p.next()
		p.send(notify("SN1"))
		p.next()
	})
	var log syncBuffer
	c := newWatchClient(gwURL, &Auth{SSOURL: sso.URL}, Token{AccessToken: "secret-old", RefreshToken: "secret-refresh"})
	c.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := c.Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled after the notification", err)
	}
	out := log.String()
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "805") {
		t.Errorf("Watch() log = %q, want a WARN line with the msgCode 805 before the renewal", out)
	}
	if strings.Contains(out, "secret-") {
		t.Errorf("Watch() log = %q, must not contain a token", out)
	}
}

func TestWatchLogRenewalFailure(t *testing.T) {
	var refreshes atomic.Int32
	sso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if refreshes.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"secret-new","expires_in":3600}`)) // the test reads Watch's log
	}))
	defer sso.Close()
	gwURL, _ := fakeWatchGateway(t, nil, func(_ int, p stompPeer) {
		c := p.next()
		if c.headers["Authorization"] == "secret-old" {
			p.send("ERROR\nmessage:{\"msgCode\"\\c805,\"message\"\\c\"token expired\"}\n\n\x00")
			p.next()
			return
		}
		p.send(connected)
		p.next()
		p.send(notify("SN1"))
		p.next()
	})
	var log syncBuffer
	c := newWatchClient(gwURL, &Auth{SSOURL: sso.URL}, Token{AccessToken: "secret-old", RefreshToken: "secret-refresh"})
	c.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := c.Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled after the notification", err)
	}
	out := log.String()
	var failed []string
	for line := range strings.Lines(out) {
		if strings.Contains(line, "token renewal failed") {
			failed = append(failed, line)
		}
	}
	if len(failed) != 1 || !strings.Contains(failed[0], "level=WARN") || !strings.Contains(failed[0], "503") {
		t.Errorf("Watch() log lines about the failed renewal = %q, want one WARN line with HTTP 503", failed)
	}
	for _, secret := range []string{"secret-", "u42", "destination"} {
		if strings.Contains(out, secret) {
			t.Errorf("Watch() log = %q, must not contain %q", out, secret)
		}
	}
}

func TestWatchSlowConnected(t *testing.T) {
	gwURL, attempts := fakeWatchGateway(t, nil, func(_ int, p stompPeer) {
		p.next()
		time.Sleep(10 * 20 * time.Millisecond) // 10 steps of the floor: past the old 3-step wait, as the gateway's 86-158 s
		p.send(connected)
		p.next()
		p.send(notify("SN1"))
		p.next()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := newWatchClient(gwURL, nil, Token{AccessToken: "acc"}).Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled after the notification", err)
	}
	if n := len(attempts()); n != 1 {
		t.Errorf("Watch() made %d connections for a CONNECTED that came late, want 1", n)
	}
}

func TestWatchRejectedUpgrade(t *testing.T) {
	gwURL, attempts := fakeWatchGateway(t, func(n int) bool { return n == 1 }, func(_ int, p stompPeer) {
		p.next()
		p.send(connected)
		p.next()
		p.send(notify("SN1"))
		p.next()
	})
	var log syncBuffer
	c := newWatchClient(gwURL, nil, Token{AccessToken: "acc"})
	c.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := c.Watch(ctx, func(string) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled after the second attempt's push", err)
	}
	if n := len(attempts()); n != 2 {
		t.Errorf("Watch() made %d attempts, want 2: a refused upgrade, then a session", n)
	}
	out := log.String()
	if !strings.Contains(out, "HTTP 503 Service Unavailable") || !strings.Contains(out, "connected=false") {
		t.Errorf("Watch() log = %q, want the refused upgrade as HTTP 503 Service Unavailable with connected=false", out)
	}
	if strings.Contains(out, "maintenance") {
		t.Errorf("Watch() log = %q, must not contain the response body", out)
	}
}

// rawGateway accepts TCP connections and hands each one to serve, which owns it.
func rawGateway(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	return "http://" + ln.Addr().String()
}

func TestWatchTruncatedStatusLine(t *testing.T) {
	var n atomic.Int32
	gwURL := rawGateway(t, func(conn net.Conn) {
		defer func() { _ = conn.Close() }() // the test is over either way
		n.Add(1)
		_, _ = conn.Read(make([]byte, 4096)) // the upgrade request
		_, _ = conn.Write([]byte("HTTP/1.1 50"))
	})
	var log syncBuffer
	c := newWatchClient(gwURL, nil, Token{AccessToken: "acc"})
	c.Logger = slog.New(slog.NewTextHandler(&log, nil))
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := c.Watch(ctx, func(string) {}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Watch() error = %v, want context.DeadlineExceeded", err)
	}
	if got := n.Load(); got < 2 {
		t.Errorf("Watch() made %d attempts, want >= 2", got)
	}
	out := log.String()
	if !strings.Contains(out, "dial:") || strings.Contains(out, "upgrade rejected") {
		t.Errorf("Watch() log = %q, want dial errors without an upgrade status", out)
	}
}

func TestWatchCancelDuringUpgrade(t *testing.T) {
	held := make(chan struct{})
	gwURL := rawGateway(t, func(conn net.Conn) {
		defer func() { _ = conn.Close() }() // the test is over either way
		_, _ = conn.Read(make([]byte, 4096))
		close(held)
		<-t.Context().Done() // never answer the upgrade
	})
	c := newWatchClient(gwURL, nil, Token{AccessToken: "acc"})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-held
		cancel()
	}()
	start := time.Now()
	if err := c.Watch(ctx, func(string) {}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch() error = %v, want context.Canceled", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Watch() returned %v after cancel during the upgrade, want promptly", d)
	}
}
