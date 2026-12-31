package gobluetti

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

const (
	watchPath       = "/api/edgeiotgw/ws-coordination/websocket"
	connectTimeout  = 30 * time.Second // the websocket dial
	connectedSteps  = 30               // waiting for CONNECTED: 30x the heartbeat floor (5 min); the gateway took up to 158s
	noPushSteps     = 60               // a session without a MESSAGE for 60x the floor (10 min) is resubscribed
	maxBackoffSteps = 30               // the reconnect delay grows to 30x the first one
)

// errWatchAuth marks a STOMP ERROR that upstream treats as a token problem.
var errWatchAuth = errors.New("authentication error")

// MessageRealtimeStatus is the [Update.Type] of the cloud's periodic device
// reports, which carry readings.
const MessageRealtimeStatus = "DEVICE_REALTIME_STATUS"

// Update is one device notification pushed by the cloud. A push carries only
// some readings: the device alternates between reports of its main readings
// and of its battery pack, so a field missing from Values or Fields is not in
// this push, not zero. Merge updates into the last known state.
type Update struct {
	SN   string
	Type string    // the cloud's message type, for example [MessageRealtimeStatus]; may be empty
	Time time.Time // when the device reported, from the push; zero if it has none

	// Values holds readings by function code, for example [FnSOC]. Only a
	// [MessageRealtimeStatus] push has them, and only for the codes whose push
	// fields are known: SOC, the grid, AC, PV and DC powers, the AC output
	// switch, and the battery time left.
	Values map[string]string

	// Fields holds every reading of the push as text, under the cloud's own
	// field names, for example "batteryVoltage". The names are the cloud's and
	// may change with it.
	Fields map[string]string
}

// pushCodes maps realtime push fields to the function codes whose
// values they matched in a capture from an AP300.
var pushCodes = map[string]string{
	"batterySoc":   FnSOC,
	"powerGridIn":  FnGridPower,
	"powerAcOut":   FnACLoadPower,
	"powerPvIn":    FnPVPower,
	"powerDcOut":   FnDCLoadPower,
	"acSwitch":     FnACOutput,
	"dsgEmptyTime": FnDischargeTime,
}

// pushTimeZone is the zone of payload.timestamp, which carries none: China
// Standard Time, without daylight saving.
var pushTimeZone = time.FixedZone("UTC+8", 8*60*60)

// Watch reports device changes in real time. It calls onChange with the
// serial number of every device the cloud says has changed. It works like
// [Client.WatchUpdates] and drops what the push says about the new state.
func (c *Client) Watch(ctx context.Context, onChange func(sn string)) error {
	return c.WatchUpdates(ctx, func(u Update) { onChange(u.SN) })
}

// WatchUpdates reports device state in real time, from the cloud's pushes
// alone: it makes no REST request. The cloud's REST API can be down for hours
// while pushes keep arriving about once a minute.
//
// onUpdate runs on the goroutine that reads the websocket, one call at a time,
// in arrival order. Keep it fast: copy what you need and return, and do REST
// calls or other slow work elsewhere. A slow onUpdate delays later pushes, and
// one that blocks for minutes makes the session look dead.
//
// WatchUpdates keeps a websocket subscription open and reconnects with backoff
// after any failure, and after 10 minutes without a push even when the
// connection itself looks alive. It returns only when ctx is done, or with an
// error matching [ErrLoginRequired] when the token cannot be renewed. A renewal
// that fails for a temporary reason, such as SSO being down, is retried with
// the reconnect backoff, and so is a token the cloud rejects although it was
// renewed less than 5 minutes ago. Set [Client.Logger] to see why sessions end.
func (c *Client) WatchUpdates(ctx context.Context, onUpdate func(Update)) error {
	delay := c.backoff
	for {
		tok := c.freshToken(ctx)
		st, err := c.watchSession(ctx, tok, onUpdate)
		if ctx.Err() != nil {
			return fmt.Errorf("gobluetti: watch: %w", ctx.Err())
		}
		if errors.Is(err, errWatchAuth) {
			if c.Logger != nil {
				c.Logger.WarnContext(ctx, "gobluetti: watch: token rejected", "err", err)
			}
			_, renewErr := c.renew(ctx, tok)
			if renewErr == nil {
				continue // reconnect at once with the new token
			}
			if ctx.Err() != nil || errors.Is(renewErr, ErrLoginRequired) {
				return renewErr
			}
			if c.Logger != nil {
				c.Logger.WarnContext(ctx, "gobluetti: watch: token renewal failed", "err", renewErr)
			}
		}
		if st.connected {
			delay = c.backoff
		}
		if c.Logger != nil {
			c.Logger.InfoContext(ctx, "gobluetti: watch session ended",
				"err", err, "connected", st.connected, "pushes", st.pushes, "retry_in", delay,
				"connect_wait", st.connectWait, "heart_beat", st.heartBeat,
				"last_frame", st.lastFrame, "since_last_frame", st.sinceLastFrame,
				"frames", st.frames, "heartbeats", st.heartbeats)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("gobluetti: watch: %w", ctx.Err())
		case <-time.After(delay):
		}
		delay = min(delay*2, maxBackoffSteps*c.backoff)
	}
}

// watchStats is what one watch session saw, for the session log.
type watchStats struct {
	connected      bool // the server accepted the session (CONNECTED) and the client subscribed
	pushes         int  // MESSAGE frames
	frames         int  // every frame received, server heartbeats included
	heartbeats     int
	heartBeat      string        // the heart-beat header of CONNECTED as received
	lastFrame      string        // the command of the last frame received, or "heartbeat"
	connectWait    time.Duration // from the dial to CONNECTED, or to the end without one
	sinceLastFrame time.Duration // from the last frame to the end, or from the dial without one
}

// watchSession runs one websocket connection until it fails or ctx is done. It
// reports what the session saw and why it ended; an authentication ERROR
// matches errWatchAuth.
func (c *Client) watchSession(ctx context.Context, tok *Token, onUpdate func(Update)) (st watchStats, err error) {
	var connectedAt, lastFrameAt time.Time
	start := time.Now()
	defer func() {
		end := time.Now()
		if connectedAt.IsZero() {
			connectedAt = end
		}
		if lastFrameAt.IsZero() {
			lastFrameAt = start
		}
		st.connectWait = connectedAt.Sub(start)
		st.sinceLastFrame = end.Sub(lastFrameAt)
	}()

	conn, err := c.dialWatch(ctx, tok)
	if err != nil {
		return st, fmt.Errorf("dial: %w", err)
	}

	sessionCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()                                             // runs last: the heartbeat goroutine has stopped
	defer func() { _ = conn.Close() }()                         // nothing to report for a connection being dropped
	defer cancel()                                              // runs first
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() }) // unblocks Receive on cancel
	defer stop()

	connect := stompEncode("CONNECT",
		"accept-version", "1.0,1.1,2.0",
		"heart-beat", fmt.Sprintf("%d,%d", c.heartbeat.Milliseconds(), c.heartbeat.Milliseconds()),
		"host", conn.Config().Location.Hostname(),
		"Authorization", tok.AccessToken,
		"x-os", "open",
		"x-app-key", appKey,
		"x-app-ver", appVersion,
	)
	if err := websocket.Message.Send(conn, connect); err != nil {
		return st, fmt.Errorf("send CONNECT: %w", err)
	}
	// The gateway closes a websocket that the client left silent for 60s, and
	// CONNECTED can take minutes, so heartbeats start now. The floor is what
	// CONNECT offers, so it is never slower than a negotiated interval.
	wg.Go(func() {
		for {
			select {
			case <-sessionCtx.Done():
				return
			case <-time.After(c.heartbeat):
				if websocket.Message.Send(conn, "\n") != nil {
					return
				}
			}
		}
	})

	readTimeout := connectedSteps * c.heartbeat
	noPush := noPushSteps * c.heartbeat
	var lastPush time.Time // CONNECTED or the last MESSAGE
	for {
		deadline := time.Now().Add(readTimeout)
		if pushDue := lastPush.Add(noPush); st.connected && pushDue.Before(deadline) {
			deadline = pushDue
		}
		if err := conn.SetReadDeadline(deadline); err != nil {
			return st, err
		}
		var msg string
		if err := websocket.Message.Receive(conn, &msg); err != nil {
			switch {
			case !st.connected:
				return st, fmt.Errorf("no CONNECTED: %w", err)
			case !time.Now().Before(lastPush.Add(noPush)):
				return st, fmt.Errorf("no push for %v", noPush)
			}
			return st, fmt.Errorf("read: %w", err)
		}
		lastFrameAt = time.Now()
		frames := parseFrames(msg)
		if len(frames) == 0 { // only newlines: a server heartbeat
			st.frames++
			st.heartbeats++
			st.lastFrame = "heartbeat"
		}
		for _, f := range frames {
			st.frames++
			st.lastFrame = f.command
			switch f.command {
			case "CONNECTED":
				connectedAt, st.heartBeat = lastFrameAt, f.headers["heart-beat"]
				var ok bool
				if readTimeout, ok = c.subscribe(conn, f); !ok {
					return st, errors.New("subscribe failed")
				}
				st.connected, lastPush = true, time.Now()
			case "MESSAGE":
				st.pushes++
				lastPush = time.Now()
				if u, ok := parseUpdate(f.body); ok {
					onUpdate(u)
				}
			case "ERROR":
				msg := f.headers["message"]
				if isAuthError(msg) {
					return st, fmt.Errorf("server ERROR %s: %w", msg, errWatchAuth)
				}
				return st, fmt.Errorf("server ERROR %s", msg)
			}
		}
	}
}

// subscribe answers CONNECTED: it subscribes to the user's notifications. It
// returns the read timeout the server's heartbeat allows, and false if the
// session cannot go on.
func (c *Client) subscribe(conn *websocket.Conn, connected stompFrame) (time.Duration, bool) {
	user := connected.headers["user-name"]
	if user == "" || websocket.Message.Send(conn, stompEncode("SUBSCRIBE",
		"id", "0", "destination", "/ws-subscribe/user/"+user+"/notify", "ack", "auto")) != nil {
		return 0, false
	}
	serverSend, _ := parseHeartBeat(connected.headers["heart-beat"])
	if serverSend == 0 { // silence is announced, not a fault: only push liveness ends the session
		return noPushSteps * c.heartbeat, true
	}
	return 2 * max(serverSend, c.heartbeat), true
}

// dialWatch opens the websocket for tok's gateway. It dials and runs the
// handshake itself, as [websocket.Config.DialContext] does, to keep the status
// line of a refused upgrade, which the library drops.
func (c *Client) dialWatch(ctx context.Context, tok *Token) (*websocket.Conn, error) {
	base := c.apiBase(tok)
	wsURL, err := watchURL(base)
	if err != nil {
		return nil, err
	}
	cfg, err := websocket.NewConfig(wsURL, base)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	addr := cfg.Location.Host
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, map[string]string{"ws": "80", "wss": "443"}[cfg.Location.Scheme])
	}
	var conn net.Conn
	if cfg.Location.Scheme == "wss" {
		conn, err = (&tls.Dialer{}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, &websocket.DialError{Config: cfg, Err: err}
	}

	// The handshake takes no context: a done ctx unblocks it through the deadline.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	sc := &statusLineConn{Conn: conn}
	ws, err := websocket.NewClient(cfg, sc)
	if !stop() && err == nil { // ctx ended just as the handshake finished: the deadline is spoiled
		err = ctx.Err()
	}
	if err != nil {
		_ = conn.Close() // the error that matters is err
		if status := sc.status(); status != "" && errors.Is(err, websocket.ErrBadStatus) {
			return nil, fmt.Errorf("websocket upgrade rejected: HTTP %s: %w", status, err)
		}
		return nil, &websocket.DialError{Config: cfg, Err: err}
	}
	return ws, nil
}

// statusLineConn keeps the first line the server sends, at most 128 bytes of
// it: the HTTP status line of the handshake. Nothing after it is kept.
type statusLineConn struct {
	net.Conn
	line []byte
	done bool
}

func (c *statusLineConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if !c.done {
		c.line = append(c.line, p[:min(n, 128-len(c.line))]...)
		c.done = len(c.line) == 128 || bytes.IndexByte(c.line, '\n') >= 0
	}
	return n, err
}

// status returns the code and reason phrase of a complete status line, such
// as "503 Service Unavailable", or "" when there is none.
func (c *statusLineConn) status() string {
	line, _, ok := bytes.Cut(c.line, []byte("\n"))
	proto, status, found := strings.Cut(strings.TrimSuffix(string(line), "\r"), " ")
	if !ok || !found || !strings.HasPrefix(proto, "HTTP/") || len(status) < 3 || (len(status) > 3 && status[3] != ' ') {
		return ""
	}
	if _, err := strconv.Atoi(status[:3]); err != nil {
		return ""
	}
	return status
}

// parseUpdate reads a notification body. It reports false when the body has
// no serial number. Each part is decoded on its own, so a malformed part loses
// only itself.
//
// The cloud sends deviceSn, messageType and payload either under data.message
// (nested) or directly in data (flat); some accounts get the flat shape
// (bluetti-official/bluetti-home-assistant issue #171 and PR #219, and the
// community fork's models.py at 8966372). All three parts come from one shape:
// the nested one when it names a device, the flat one otherwise.
func parseUpdate(body string) (Update, bool) {
	var doc struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal([]byte(body), &doc) // a malformed body has no data
	var nested map[string]json.RawMessage
	_ = json.Unmarshal(doc.Data["message"], &nested) // not an object: nil
	var u Update
	parts := doc.Data
	if json.Unmarshal(nested["deviceSn"], &u.SN) == nil && u.SN != "" {
		parts = nested
	} else if json.Unmarshal(parts["deviceSn"], &u.SN) != nil || u.SN == "" {
		return Update{}, false
	}
	_ = json.Unmarshal(parts["messageType"], &u.Type) // no type: ""

	var payload map[string]json.RawMessage
	_ = json.Unmarshal(parts["payload"], &payload) // not an object: no readings
	var stamp string
	if json.Unmarshal(payload["timestamp"], &stamp) == nil {
		u.Time, _ = time.ParseInLocation(time.DateTime, stamp, pushTimeZone) // unparseable: zero
	}
	for name, raw := range payload {
		var value flexString
		if name == "allFieldIsNull" || name == "timestamp" || string(raw) == "null" ||
			raw[0] == '{' || raw[0] == '[' || json.Unmarshal(raw, &value) != nil {
			continue
		}
		if u.Fields == nil {
			u.Fields = map[string]string{}
		}
		u.Fields[name] = string(value)
		if code, known := pushCodes[name]; known && u.Type == MessageRealtimeStatus {
			if u.Values == nil {
				u.Values = map[string]string{}
			}
			u.Values[code] = string(value)
		}
	}
	return u, true
}

// isAuthError reports whether a STOMP ERROR message header carries a msgCode that
// upstream treats as a token problem.
func isAuthError(message string) bool {
	var doc struct {
		MsgCode int `json:"msgCode"`
	}
	_ = json.Unmarshal([]byte(message), &doc) // no msgCode: not an auth error
	switch doc.MsgCode {
	case 400, 403, 600, msgCodeTokenInvalid, msgCodeTokenMissing, msgCodeTokenUnverified, msgCodeTokenExpired:
		return true
	}
	return false
}

// watchURL maps the gateway URL to its websocket endpoint.
func watchURL(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("gobluetti: gateway URL %q is not http(s)", base)
	}
	u.Path = watchPath
	return u.String(), nil
}

// parseHeartBeat reads a STOMP heart-beat header "send,receive" in milliseconds.
func parseHeartBeat(h string) (send, receive time.Duration) {
	s, r, _ := strings.Cut(h, ",")
	ms := func(v string) time.Duration {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 0 {
			return 0
		}
		return time.Duration(n) * time.Millisecond
	}
	return ms(s), ms(r)
}

// stompFrame is one received STOMP frame.
type stompFrame struct {
	command string
	headers map[string]string
	body    string
}

var stompUnescape = strings.NewReplacer(`\r`, "\r", `\n`, "\n", `\c`, ":", `\\`, `\`)

// parseFrames splits a websocket message into STOMP frames, skipping heartbeats.
func parseFrames(msg string) []stompFrame {
	var frames []stompFrame
	for chunk := range strings.SplitSeq(msg, "\x00") {
		chunk = strings.TrimLeft(chunk, "\r\n")
		if chunk == "" {
			continue
		}
		head, body, _ := strings.Cut(strings.ReplaceAll(chunk, "\r\n", "\n"), "\n\n")
		command, headerLines, _ := strings.Cut(head, "\n")
		f := stompFrame{command: command, headers: map[string]string{}, body: body}
		for line := range strings.SplitSeq(headerLines, "\n") {
			k, v, found := strings.Cut(line, ":")
			if _, seen := f.headers[k]; found && !seen { // STOMP 1.2: the first occurrence wins
				f.headers[k] = stompUnescape.Replace(v)
			}
		}
		frames = append(frames, f)
	}
	return frames
}

// stompEncode builds a frame from a command and header name/value pairs. Values
// are sent as is: CONNECT must not be escaped, and the others need no escaping.
func stompEncode(command string, headers ...string) string {
	var b strings.Builder
	b.WriteString(command + "\n")
	for i := 0; i+1 < len(headers); i += 2 {
		b.WriteString(headers[i] + ":" + headers[i+1] + "\n")
	}
	b.WriteString("\n\x00")
	return b.String()
}
