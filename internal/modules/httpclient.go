package modules

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Hook receives every module HTTP exchange so the platform can persist a
// module log entry. It is set once at boot by the service layer.
type Hook func(entry LogEntry)

// LogEntry is one recorded module call.
type LogEntry struct {
	Module     string
	Action     string
	Request    string
	Response   string
	Success    bool
	DurationMS int64
}

var logHook Hook

// SetLogHook installs the process wide module log sink.
func SetLogHook(h Hook) { logHook = h }

// Log records a module exchange when a sink is installed.
func Log(entry LogEntry) {
	if logHook != nil {
		logHook(entry)
	}
}

// Client is the HTTP client every module uses. It applies sane timeouts,
// records each exchange for the module log and redacts credentials.
type Client struct {
	http      *http.Client
	Module    string
	Action    string
	UserAgent string
	// Redact lists substrings scrubbed from logged payloads.
	Redact []string
}

// clientPool shares transports so modules do not each open their own pool.
var sharedTransport = &http.Transport{
	Proxy: http.ProxyFromEnvironment,
	DialContext: (&net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext,
	MaxIdleConns:          100,
	MaxIdleConnsPerHost:   8,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ExpectContinueTimeout: 1 * time.Second,
}

// insecureTransport is used only by modules talking to control panels with
// self-signed certificates, which is the norm for freshly built servers.
var insecureTransport = &http.Transport{
	Proxy:               http.ProxyFromEnvironment,
	DialContext:         sharedTransport.DialContext,
	MaxIdleConns:        100,
	MaxIdleConnsPerHost: 8,
	IdleConnTimeout:     90 * time.Second,
	TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
}

// NewClient builds a module HTTP client with a request timeout.
func NewClient(module string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	return &Client{
		http:      &http.Client{Transport: sharedTransport, Timeout: timeout},
		Module:    module,
		UserAgent: "SmartCP/1.0 (+https://smartcp.dev)",
	}
}

// NewInsecureClient builds a client that accepts self-signed TLS certificates.
// Control panel APIs on newly provisioned hosts commonly present one.
func NewInsecureClient(module string, timeout time.Duration) *Client {
	c := NewClient(module, timeout)
	c.http = &http.Client{Transport: insecureTransport, Timeout: timeout}
	return c
}

// Request is a single outbound call description.
type Request struct {
	Method  string
	URL     string
	Query   url.Values
	Headers map[string]string
	// Exactly one body form may be set.
	JSON any
	Form url.Values
	XML  any
	Body []byte

	Action string // overrides Client.Action for this call
}

// Response is the raw result of a module call.
type Response struct {
	Status int
	Body   []byte
	Header http.Header
}

// JSON unmarshals the response body into v.
func (r *Response) JSON(v any) error {
	if err := json.Unmarshal(r.Body, v); err != nil {
		return fmt.Errorf("yanıt çözümlenemedi: %w (gövde: %s)", err, truncate(string(r.Body), 300))
	}
	return nil
}

// XML unmarshals the response body into v.
func (r *Response) XML(v any) error {
	if err := xml.Unmarshal(r.Body, v); err != nil {
		return fmt.Errorf("XML yanıtı çözümlenemedi: %w (gövde: %s)", err, truncate(string(r.Body), 300))
	}
	return nil
}

// Text returns the response body as a string.
func (r *Response) Text() string { return string(r.Body) }

// OK reports a 2xx status.
func (r *Response) OK() bool { return r.Status >= 200 && r.Status < 300 }

// Do performs the request, recording it in the module log.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	action := req.Action
	if action == "" {
		action = c.Action
	}
	started := time.Now()

	body, contentType, logBody, err := buildBody(req)
	if err != nil {
		return nil, err
	}

	target := req.URL
	if len(req.Query) > 0 {
		sep := "?"
		if strings.Contains(target, "?") {
			sep = "&"
		}
		target += sep + req.Query.Encode()
	}

	method := req.Method
	if method == "" {
		method = http.MethodGet
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%s: istek oluşturulamadı: %w", c.Module, err)
	}
	httpReq.Header.Set("User-Agent", c.UserAgent)
	httpReq.Header.Set("Accept", "application/json, text/plain, */*")
	if contentType != "" {
		httpReq.Header.Set("Content-Type", contentType)
	}
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}

	logReq := method + " " + redactURL(target, c.Redact)
	if logBody != "" {
		logReq += "\n" + c.redact(truncate(logBody, 4000))
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		Log(LogEntry{Module: c.Module, Action: action, Request: logReq,
			Response: err.Error(), Success: false, DurationMS: time.Since(started).Milliseconds()})
		return nil, fmt.Errorf("%s: bağlantı hatası: %w", c.Module, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("%s: yanıt okunamadı: %w", c.Module, err)
	}

	out := &Response{Status: resp.StatusCode, Body: raw, Header: resp.Header}
	Log(LogEntry{
		Module:     c.Module,
		Action:     action,
		Request:    logReq,
		Response:   fmt.Sprintf("HTTP %d\n%s", resp.StatusCode, c.redact(truncate(string(raw), 8000))),
		Success:    out.OK(),
		DurationMS: time.Since(started).Milliseconds(),
	})
	return out, nil
}

// DoJSON performs the request and decodes a 2xx JSON response into v.
func (c *Client) DoJSON(ctx context.Context, req Request, v any) (*Response, error) {
	resp, err := c.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	if !resp.OK() {
		return resp, &RemoteError{
			Module: c.Module, Action: req.Action, Status: resp.Status,
			Message: truncate(strings.TrimSpace(resp.Text()), 400),
		}
	}
	if v == nil {
		return resp, nil
	}
	return resp, resp.JSON(v)
}

func buildBody(req Request) (body []byte, contentType, logBody string, err error) {
	switch {
	case req.JSON != nil:
		body, err = json.Marshal(req.JSON)
		if err != nil {
			return nil, "", "", fmt.Errorf("istek gövdesi kodlanamadı: %w", err)
		}
		return body, "application/json", string(body), nil
	case req.Form != nil:
		encoded := req.Form.Encode()
		return []byte(encoded), "application/x-www-form-urlencoded", encoded, nil
	case req.XML != nil:
		body, err = xml.Marshal(req.XML)
		if err != nil {
			return nil, "", "", fmt.Errorf("XML gövdesi kodlanamadı: %w", err)
		}
		return body, "text/xml; charset=utf-8", string(body), nil
	case req.Body != nil:
		return req.Body, "", string(req.Body), nil
	default:
		return nil, "", "", nil
	}
}

func (c *Client) redact(s string) string {
	for _, secret := range c.Redact {
		if len(secret) >= 4 {
			s = strings.ReplaceAll(s, secret, "***REDACTED***")
		}
	}
	return s
}

func redactURL(raw string, secrets []string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	for key := range q {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "pass") || strings.Contains(lower, "key") ||
			strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			q.Set(key, "***")
		}
	}
	u.RawQuery = q.Encode()
	if u.User != nil {
		u.User = url.User(u.User.Username())
	}
	out := u.String()
	for _, s := range secrets {
		if len(s) >= 4 {
			out = strings.ReplaceAll(out, s, "***")
		}
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + fmt.Sprintf("… (+%d bayt)", len(s)-n)
}
