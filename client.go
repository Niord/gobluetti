package gobluetti

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Upstream application identity and gateway, from profile/application.yaml and
// manifest.json of the BLUETTI Home Assistant integration.
const (
	defaultGatewayURL = "https://gw.bluettipower.com"
	appKey            = "19974C15BCCBC91B21A8BA71BF5"
	appVersion        = "1.0.5"
)

// The msgCodes of a rejected token, all with HTTP 200. 801 and 803 are from the
// community fork (bluetti-community/bluetti-home-assistant, coordinator.py
// AUTH_ERROR_CODES, commit 0274050), seen on gw and gwde; upstream f2733a4 knows
// only 800 and 805.
const (
	msgCodeTokenInvalid    = 800 // "访问令牌已过期！": the cloud revoked the token before its expiry
	msgCodeTokenMissing    = 801
	msgCodeTokenUnverified = 803 // a token that fails verification, e.g. altered
	msgCodeTokenExpired    = 805 // expired, or issued for an account another data center holds
)

const (
	maxAPIResponse  = 1 << 20
	refreshWindow   = 7 * 24 * time.Hour // upstream refreshes when less than this is left
	refreshInterval = time.Hour          // and not more often than this
	// A token this fresh is not renewed when the cloud rejects it: a rejection
	// moments after SSO issued it is an outage, and renewing in a loop would add
	// to it (bluetti-community/bluetti-home-assistant 1fd7aa7, oauth.py
	// FORCE_REFRESH_FLOOR).
	freshTokenAge = 5 * time.Minute
)

// apiHTTPClient is the default for gateway API calls. A healthy gateway answers
// in well under a second, a slow one has taken 8.5 to 20 s and still answered
// (pybluetti 81dc524; the community fork's CHANGELOG 2.2.0), and a hanging one
// may never answer.
var apiHTTPClient = &http.Client{Timeout: 30 * time.Second}

var (
	// ErrLoginRequired means the token cannot be renewed: the user has to log
	// in again, for example with [Auth.LoginLocal]. It is returned when the
	// cloud rejects the token and the token has no refresh token, or when SSO
	// refuses the refresh (an HTTP 4xx other than 408 and 429; the
	// [*OAuthError] is in the chain). A refresh that fails otherwise (a network
	// error, HTTP 408, 429 or 5xx) is temporary: the call fails with that cause
	// instead. The cloud rejecting a token that was just renewed is not a login
	// problem either: the call fails with the rejection, an [*APIError] with
	// MsgCode 800, 801, 803 or 805.
	ErrLoginRequired = errors.New("login required")

	// ErrDeviceNotFound means the cloud returned no device with the requested
	// serial number.
	ErrDeviceNotFound = errors.New("device not found")

	// errFreshToken is returned by renew for a token younger than freshTokenAge.
	errFreshToken = errors.New("gobluetti: the token was renewed less than 5 minutes ago")
)

// APIError is returned when the BLUETTI gateway rejects a request: either with
// a non-2xx HTTP status (StatusCode set) or with a non-zero msgCode in its
// response (MsgCode, MsgID and Message set).
//
// MsgCode 403 with a Message like "device does not belong to the current user"
// means the device is not bound for cloud control yet; see [Client.Bind].
type APIError struct {
	StatusCode int
	MsgCode    int
	MsgID      string
	Message    string // the gateway's explanation, often in Chinese
}

func (e *APIError) Error() string {
	if e.StatusCode != 0 {
		return fmt.Sprintf("gobluetti: api: HTTP %d", e.StatusCode)
	}
	msg := fmt.Sprintf("gobluetti: api: msgCode %d", e.MsgCode)
	if e.Message != "" {
		msg += ": " + e.Message
	}
	return msg + " (msgId " + e.MsgID + ")"
}

// Client calls the BLUETTI cloud API on behalf of one account.
//
// The client renews its token when needed and reports every new token to
// OnToken. Persist it there: SSO rotates refresh tokens, so an old token file
// stops working after the first renewal. Set the optional fields before the
// first call. A Client is safe for concurrent use.
type Client struct {
	// OnToken is called with every new token, one call at a time, before the
	// call that renewed it returns. It must not call methods of the Client.
	OnToken func(*Token)

	GatewayURL string       // optional; default: https://gw.bluettipower.com; a token Host wins
	HTTPClient *http.Client // optional; default: a client with a 30s timeout

	// Logger, when set, receives why each [Client.Watch] session ended, at Info
	// level, and token renewals after the websocket rejected the token, and
	// renewals that failed for a temporary reason, at Warn level. The session
	// line also says how long CONNECTED took, the server's heart-beat header,
	// how many frames and heartbeats arrived, and what came last and how long
	// before the end. Lines never carry tokens or the user id. Optional; nil
	// logs nothing.
	Logger *slog.Logger

	auth *Auth

	mu          sync.Mutex
	tok         *Token    // replaced, never modified
	lastRefresh time.Time // when a refresh was last tried
	renewed     time.Time // when tok was issued by a refresh; zero for the caller's token

	backoff   time.Duration // first Watch reconnect delay
	heartbeat time.Duration // shortest STOMP heartbeat interval Watch uses
}

// NewClient returns a client that uses tok and renews it with auth. A nil auth
// means the zero [Auth].
func NewClient(auth *Auth, tok *Token) *Client {
	t := *tok
	return &Client{auth: cmp.Or(auth, &Auth{}), tok: &t, backoff: time.Second, heartbeat: 10 * time.Second}
}

// Token returns a copy of the client's current token.
func (c *Client) Token() *Token {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := *c.tok
	return &t
}

// apiBase returns the gateway URL for tok.
func (c *Client) apiBase(tok *Token) string {
	return strings.TrimSuffix(cmp.Or(tok.Host, c.GatewayURL, defaultGatewayURL), "/")
}

// freshToken returns the token to use, refreshing it first when it expires
// within refreshWindow and no refresh was tried within refreshInterval.
func (c *Client) freshToken(ctx context.Context) *Token {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tok.Expiry.IsZero() || time.Until(c.tok.Expiry) >= refreshWindow || time.Since(c.lastRefresh) < refreshInterval {
		return c.tok
	}
	c.lastRefresh = time.Now()
	// A failure is fine: the current token still works or the gateway rejects it.
	if tok, err := c.auth.Refresh(ctx, c.tok); err == nil {
		c.setToken(tok)
	}
	return c.tok
}

// renew replaces used after the cloud rejected it. When another call already
// replaced it, renew returns that token instead of refreshing again. A token
// renewed less than freshTokenAge ago gives errFreshToken. Only a missing
// refresh token or one SSO refuses gives [ErrLoginRequired]. A network
// error, HTTP 408, 429 or 5xx, or an unreadable answer is temporary, as in the
// community fork (bluetti-community/bluetti-home-assistant, commit b772c8b and
// cloud_retry.py); upstream f2733a4 asks for a new sign-in on any failure.
func (c *Client) renew(ctx context.Context, used *Token) (*Token, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tok != used {
		return c.tok, nil
	}
	if time.Since(c.renewed) < freshTokenAge {
		return nil, errFreshToken
	}
	if used.RefreshToken == "" {
		return nil, fmt.Errorf("gobluetti: %w: the token has no refresh token", ErrLoginRequired)
	}
	c.lastRefresh = time.Now()
	tok, err := c.auth.Refresh(ctx, used)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		if oauthErr, ok := errors.AsType[*OAuthError](err); ok && oauthErr.StatusCode >= 400 && oauthErr.StatusCode < 500 &&
			oauthErr.StatusCode != http.StatusRequestTimeout && oauthErr.StatusCode != http.StatusTooManyRequests {
			return nil, fmt.Errorf("gobluetti: %w: %w", ErrLoginRequired, err)
		}
		return nil, fmt.Errorf("gobluetti: renew token: %w", err)
	}
	c.setToken(tok)
	return tok, nil
}

// setToken stores a token issued by a refresh. It must be called with c.mu held.
func (c *Client) setToken(tok *Token) {
	c.tok = tok
	c.renewed = time.Now()
	if c.OnToken != nil {
		t := *tok
		c.OnToken(&t)
	}
}

// call sends one API request and decodes the response data into out. When the
// gateway rejects the token it renews the token and retries once; the gateway
// rejected the first attempt before acting on it, so even a command is safe to
// replay.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, body, out any) error {
	tok := c.freshToken(ctx)
	err := c.send(ctx, tok, method, path, query, body, out)
	if !tokenRejected(err) {
		return err
	}
	renewed, renewErr := c.renew(ctx, tok)
	if renewErr == nil {
		err = c.send(ctx, renewed, method, path, query, body, out)
	} else if !errors.Is(renewErr, errFreshToken) {
		return renewErr
	}
	if tokenRejected(err) {
		return fmt.Errorf("gobluetti: the renewed token was rejected: %w", err)
	}
	return err
}

// tokenRejected reports whether err is the gateway rejecting the token.
func tokenRejected(err error) bool {
	apiErr, isAPI := errors.AsType[*APIError](err)
	if !isAPI {
		return false
	}
	switch apiErr.MsgCode {
	case msgCodeTokenInvalid, msgCodeTokenMissing, msgCodeTokenUnverified, msgCodeTokenExpired:
		return true
	}
	return false
}

// send makes one request with tok.
func (c *Client) send(ctx context.Context, tok *Token, method, path string, query url.Values, body, out any) error {
	target := c.apiBase(tok) + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var reqBody io.Reader
	if body != nil {
		data, _ := json.Marshal(body) // request documents are maps of strings and always marshal
		reqBody = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reqBody)
	if err != nil {
		return fmt.Errorf("gobluetti: %s %s: %w", method, path, err)
	}
	req.Header.Set("Authorization", tok.AccessToken) // the raw token, no "Bearer"
	req.Header.Set("x-os", "open")
	req.Header.Set("x-app-key", appKey)
	req.Header.Set("x-app-ver", appVersion)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := cmp.Or(c.HTTPClient, apiHTTPClient).Do(req)
	if err != nil {
		return fmt.Errorf("gobluetti: %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }() // the body is fully read below; Close has nothing to report
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{StatusCode: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponse+1))
	if err != nil {
		return fmt.Errorf("gobluetti: %s %s: read response: %w", method, path, err)
	}
	if len(data) > maxAPIResponse {
		return fmt.Errorf("gobluetti: %s %s: response exceeds %d bytes", method, path, maxAPIResponse)
	}

	err = decodeEnvelope(data, out)
	if _, isAPI := errors.AsType[*APIError](err); err != nil && !isAPI {
		return fmt.Errorf("gobluetti: %s %s: %w", method, path, err)
	}
	return err
}

// decodeEnvelope unwraps {msgId, msgCode, data} into out. It returns a
// non-zero msgCode as an [*APIError].
func decodeEnvelope(data []byte, out any) error {
	var envelope struct {
		MsgID   string          `json:"msgId"`
		MsgCode int             `json:"msgCode"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &envelope) != nil {
		return errors.New("response is not a JSON envelope")
	}
	if envelope.MsgCode != 0 {
		return &APIError{MsgCode: envelope.MsgCode, MsgID: envelope.MsgID, Message: envelope.Message}
	}
	if out == nil || len(envelope.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(envelope.Data, out); err != nil {
		return fmt.Errorf("decode data: %w", err)
	}
	return nil
}
