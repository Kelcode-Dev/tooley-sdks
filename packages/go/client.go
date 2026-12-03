// Package tooley implements the Tooley commercial REST API.
package tooley

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const DefaultAPIOrigin = "https://api.tooley.work"
const maxJSON = 16 << 20
const maxError = 64 << 10

// Config supplies explicit credentials and a trusted HTTPS origin. Transport,
// if provided, is trusted to enforce TLS and never replay requests.
type Config struct {
	APIToken  string
	BaseURL   string
	Timeout   time.Duration
	Transport http.RoundTripper
}

// Client is safe for concurrent use. Never mutate a supplied custom transport.
type Client struct {
	origin, token string
	http          *http.Client
}

func (c *Client) String() string   { return "Tooley client (credentials redacted)" }
func (c *Client) GoString() string { return c.String() }
func (c Config) String() string    { return "Tooley config (credentials redacted)" }
func (c Config) GoString() string  { return c.String() }

// Error provides safe diagnostics and explicit recovery information. Never log
// the recovery fields. Err is set only to standard context cancellation errors.
type Error struct {
	Kind           string
	Status         int
	Code           string
	RetryAfter     time.Duration
	JobID          string `json:"-"`
	IdempotencyKey string `json:"-"`
	cause          error
}

func (e *Error) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("Tooley API returned HTTP %d", e.Status)
	}
	return "Tooley " + e.Kind + " error"
}
func (e *Error) GoString() string { return e.Error() }
func (e *Error) Unwrap() error    { return e.cause }
func failure(kind string) *Error  { return &Error{Kind: kind} }
func transportError(ctx context.Context, err error) *Error {
	if ctx.Err() != nil {
		return &Error{Kind: "cancelled or timed out", cause: ctx.Err()}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: "timeout", cause: context.DeadlineExceeded}
	}
	if errors.Is(err, context.Canceled) {
		return &Error{Kind: "cancelled", cause: context.Canceled}
	}
	return failure("transport")
}
func validASCII(s string) bool {
	for _, c := range []byte(s) {
		if c < 33 || c > 126 {
			return false
		}
	}
	return s != ""
}
func NewClient(cfg Config) (*Client, error) {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultAPIOrigin
	}
	if !validASCII(cfg.BaseURL) || strings.ContainsAny(cfg.BaseURL, "\\?#") {
		return nil, failure("invalid origin")
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || (u.Path != "" && u.Path != "/") || u.RawPath != "" {
		return nil, failure("invalid origin")
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return nil, failure("invalid origin")
		}
	}
	if strings.HasSuffix(u.Host, ":") {
		return nil, failure("invalid origin")
	}
	if cfg.APIToken != "" && !validASCII(cfg.APIToken) {
		return nil, failure("invalid token")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.Timeout < 0 {
		return nil, failure("invalid timeout")
	}
	t := cfg.Transport
	if t == nil {
		// Fresh HTTP/1.1 connections deliberately avoid net/http's automatic
		// retries on reused connections and HTTP/2 stream replays. No env proxy.
		t = &http.Transport{DialContext: (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
			DisableKeepAlives: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
			TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}, TLSHandshakeTimeout: 10 * time.Second,
			MaxResponseHeaderBytes: 1 << 20, DisableCompression: true}
	}
	return &Client{origin: "https://" + u.Host, token: cfg.APIToken, http: &http.Client{Transport: t, Timeout: cfg.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) CloseIdleConnections() { c.http.CloseIdleConnections() }
func segment(s string) (string, error) {
	if s == "" || s == "." || s == ".." {
		return "", failure("invalid path identifier")
	}
	return url.PathEscape(s), nil
}
func pathWith(prefix, id, suffix string) (string, error) {
	s, e := segment(id)
	return prefix + s + suffix, e
}
func (c *Client) authenticated() error {
	if c.token == "" {
		return failure("missing API token")
	}
	return nil
}
func retryAfter(v string) time.Duration {
	if n, e := strconv.ParseInt(v, 10, 64); e == nil && n >= 0 && n <= int64((1<<63-1)/time.Second) {
		return time.Duration(n) * time.Second
	}
	if d, e := http.ParseTime(v); e == nil {
		return max(time.Duration(0), time.Until(d))
	}
	return 0
}

var codePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,79}$`)

func readObject(ctx context.Context, r io.Reader, limit int64, dst any) error {
	b, e := io.ReadAll(io.LimitReader(r, limit+1))
	if e != nil {
		return transportError(ctx, e)
	}
	if int64(len(b)) > limit {
		return failure("response size limit")
	}
	b = bytes.TrimSpace(b)
	if len(b) == 0 || b[0] != '{' {
		return failure("invalid JSON response")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(dst) != nil {
		return failure("invalid JSON response")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return failure("invalid JSON response")
	}
	return nil
}
func (c *Client) send(ctx context.Context, method, path string, auth bool, body io.Reader, length int64, contentType, key string, download bool, secrets ...string) (*http.Response, error) {
	if ctx == nil {
		return nil, failure("invalid context")
	}
	if auth {
		if e := c.authenticated(); e != nil {
			return nil, e
		}
	}
	req, e := http.NewRequestWithContext(ctx, method, c.origin+path, body)
	if e != nil {
		return nil, failure("invalid request")
	}
	// Do not supply rewind support for chargeable or other POST requests.
	if method == http.MethodPost {
		req.GetBody = nil
	}
	if body != nil {
		req.ContentLength = length
	}
	req.Header.Set("Accept", "application/json")
	if download {
		req.Header.Set("Accept", "*/*")
	}
	req.Header.Set("Cache-Control", "no-store")
	if auth {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, e := c.http.Do(req)
	if e != nil {
		return nil, transportError(ctx, e)
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	code := res.Header.Get("X-Error-Code")
	if code == "" {
		var response ErrorResponse
		if readObject(ctx, res.Body, maxError, &response) == nil {
			code = response.Code
		}
	}
	if !codePattern.MatchString(code) {
		code = "HTTP_ERROR"
	}
	for _, s := range append(secrets, c.token, key) {
		if s != "" && strings.Contains(code, s) {
			code = "HTTP_ERROR"
		}
	}
	return nil, &Error{Kind: "api", Status: res.StatusCode, Code: code, RetryAfter: retryAfter(res.Header.Get("Retry-After"))}
}
func decode[T any](ctx context.Context, res *http.Response) (T, error) {
	defer res.Body.Close()
	var v T
	e := readObject(ctx, res.Body, maxJSON, &v)
	if e != nil && ctx.Err() != nil {
		return v, transportError(ctx, ctx.Err())
	}
	return v, e
}
func request[T any](ctx context.Context, c *Client, method, path string, auth bool, payload any, secrets ...string) (T, error) {
	var zero T
	var body io.Reader
	var length int64
	ct := ""
	if payload != nil {
		b, e := json.Marshal(payload)
		if e != nil {
			return zero, failure("invalid request JSON")
		}
		body = bytes.NewReader(b)
		length = int64(len(b))
		ct = "application/json"
	}
	r, e := c.send(ctx, method, path, auth, body, length, ct, "", false, secrets...)
	if e != nil {
		return zero, e
	}
	return decode[T](ctx, r)
}
func get[T any](ctx context.Context, c *Client, prefix, id, suffix string, auth bool) (T, error) {
	var zero T
	p, e := pathWith(prefix, id, suffix)
	if e != nil {
		return zero, e
	}
	return request[T](ctx, c, "GET", p, auth, nil)
}
func (c *Client) ListTools(ctx context.Context) (ToolList, error) {
	return request[ToolList](ctx, c, "GET", "/v1/tools", false, nil)
}
func (c *Client) GetTool(ctx context.Context, slug string) (Tool, error) {
	return get[Tool](ctx, c, "/v1/tools/", slug, "", false)
}
func (c *Client) GetJob(ctx context.Context, id string) (Job, error) {
	return get[Job](ctx, c, "/v1/jobs/", id, "", true)
}
func (c *Client) CancelJob(ctx context.Context, id string) (Job, error) {
	p, e := pathWith("/v1/jobs/", id, "/cancel")
	if e != nil {
		return Job{}, e
	}
	return request[Job](ctx, c, "POST", p, true, nil)
}
func (c *Client) ListOutputs(ctx context.Context, id string) (OutputIndex, error) {
	return get[OutputIndex](ctx, c, "/v1/jobs/", id, "/outputs", true)
}
func (c *Client) GetBalance(ctx context.Context) (WalletBalance, error) {
	return request[WalletBalance](ctx, c, "GET", "/v1/wallet/balance", true, nil)
}

// ListTransactions uses the server default for limit=0; otherwise 1 through 200.
func (c *Client) ListTransactions(ctx context.Context, limit int) (WalletTransactions, error) {
	p := "/v1/wallet/transactions"
	if limit < 0 || limit > 200 {
		return WalletTransactions{}, failure("invalid transaction limit")
	}
	if limit > 0 {
		p += "?limit=" + strconv.Itoa(limit)
	}
	return request[WalletTransactions](ctx, c, "GET", p, true, nil)
}
func (c *Client) ListCreditPacks(ctx context.Context) (CreditPackList, error) {
	return request[CreditPackList](ctx, c, "GET", "/v1/credit-packs", false, nil)
}
func (c *Client) StartCheckout(ctx context.Context, id string, payload CheckoutRequest) (CheckoutCreated, error) {
	p, e := pathWith("/v1/credit-packs/", id, "/checkout")
	if e != nil {
		return CheckoutCreated{}, e
	}
	return request[CheckoutCreated](ctx, c, "POST", p, false, payload, payload.Email, payload.EmailConfirmation, payload.Ack)
}
func (c *Client) GetPurchase(ctx context.Context, id string) (Purchase, error) {
	return get[Purchase](ctx, c, "/v1/purchases/", id, "", false)
}
func (c *Client) RedeemRetrieval(ctx context.Context, payload RedeemRequest) (RedeemResponse, error) {
	return request[RedeemResponse](ctx, c, "POST", "/v1/retrieval/redeem", false, payload, payload.Secret, payload.RetrievalID)
}

// Download is a live response stream. The caller must close it and choose a
// safe output path independently of the untrusted Content-Disposition header.
type Download struct {
	Body                            io.ReadCloser
	ContentType, ContentDisposition string
	ContentLength                   int64
}
type safeBody struct {
	body io.ReadCloser
	ctx  context.Context
}

func (s *safeBody) Read(p []byte) (int, error) {
	n, e := s.body.Read(p)
	if e != nil && e != io.EOF {
		return n, transportError(s.ctx, e)
	}
	return n, e
}
func (s *safeBody) Close() error {
	if e := s.body.Close(); e != nil {
		return transportError(s.ctx, e)
	}
	return nil
}
func (c *Client) DownloadOutput(ctx context.Context, id string, index int64) (*Download, error) {
	if index < 0 {
		return nil, failure("invalid output index")
	}
	p, e := pathWith("/v1/jobs/", id, "/outputs/"+strconv.FormatInt(index, 10))
	if e != nil {
		return nil, e
	}
	r, e := c.send(ctx, "GET", p, true, nil, 0, "", "", true)
	if e != nil {
		return nil, e
	}
	return &Download{Body: &safeBody{r.Body, ctx}, ContentType: r.Header.Get("Content-Type"), ContentDisposition: r.Header.Get("Content-Disposition"), ContentLength: r.ContentLength}, nil
}

// Upload is caller-owned; Data is read but not closed or rewound by the SDK.
type Upload struct {
	Filename    string
	Data        io.Reader
	ContentType string
}
type SubmissionOptions struct {
	Params         ToolParams
	Files          []Upload
	IdempotencyKey string
}

func newKey() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", failure("random key generation")
	}
	return hex.EncodeToString(b[:]), nil
}
func (c *Client) SubmitJob(ctx context.Context, slug string, opts SubmissionOptions) (out JobSubmission, err error) {
	if ctx == nil {
		return out, failure("invalid context")
	}
	if e := c.authenticated(); e != nil {
		return out, e
	}
	p, e := pathWith("/v1/tools/", slug, "/jobs")
	if e != nil {
		return out, e
	}
	key := opts.IdempotencyKey
	if key == "" {
		key, e = newKey()
		if e != nil {
			return out, e
		}
	}
	if !validASCII(key) || len(key) > 200 {
		return out, failure("invalid idempotency key")
	}
	defer func() {
		var api *Error
		if errors.As(err, &api) {
			api.IdempotencyKey = key
		}
	}()
	params := opts.Params
	if params == nil {
		params = ToolParams{}
	}
	b, e := json.Marshal(params)
	if e != nil {
		return out, failure("invalid request JSON")
	}
	var body io.Reader = bytes.NewReader(b)
	length := int64(len(b))
	ct := "application/json"
	if len(opts.Files) > 0 {
		f, n, contentType, e := encodeMultipart(ctx, b, opts.Files)
		if e != nil {
			return out, e
		}
		defer func() { f.Close(); removeFile(f.Name()) }()
		body = f
		length = n
		ct = contentType
	}
	r, e := c.send(ctx, "POST", p, true, body, length, ct, key, false)
	if e != nil {
		return out, e
	}
	out, e = decode[JobSubmission](ctx, r)
	if e != nil {
		return out, e
	}
	if out.JobID == "" || !validState(out.State) {
		return out, failure("invalid submission response")
	}
	return out, nil
}
func validState(s string) bool {
	switch s {
	case "validated", "queued", "running", "result", "failed", "cancelled":
		return true
	}
	return false
}

// PollOptions uses defaults of five minutes and one second for zero values.
type PollOptions struct{ Timeout, Interval time.Duration }

func pollOptions(o PollOptions) (PollOptions, error) {
	if o.Timeout == 0 {
		o.Timeout = 5 * time.Minute
	}
	if o.Interval == 0 {
		o.Interval = time.Second
	}
	if o.Timeout < 0 || o.Interval < 0 {
		return o, failure("invalid polling options")
	}
	return o, nil
}
func (c *Client) WaitForJob(ctx context.Context, id string, opts PollOptions) (job Job, err error) {
	if ctx == nil {
		return job, failure("invalid context")
	}
	opts, e := pollOptions(opts)
	if e != nil {
		return job, e
	}
	if _, e = segment(id); e != nil {
		return job, e
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	defer func() {
		var api *Error
		if errors.As(err, &api) {
			api.JobID = id
		}
	}()
	for {
		if ctx.Err() != nil {
			return job, transportError(ctx, ctx.Err())
		}
		delay := opts.Interval
		job, e = c.GetJob(ctx, id)
		if ctx.Err() != nil {
			return job, transportError(ctx, ctx.Err())
		}
		if e != nil {
			var api *Error
			if !errors.As(e, &api) || api.Status != 429 {
				return job, e
			}
			delay = max(delay, api.RetryAfter)
		} else {
			if job.ID != id || !validState(job.State) {
				return job, failure("unexpected job identifier or state")
			}
			switch job.State {
			case "result", "failed", "cancelled":
				return job, nil
			}
		}
		deadline, _ := ctx.Deadline()
		if delay >= time.Until(deadline) {
			return job, &Error{Kind: "polling timeout", cause: context.DeadlineExceeded}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return job, transportError(ctx, ctx.Err())
		case <-timer.C:
		}
	}
}
func (c *Client) Run(ctx context.Context, slug string, submission SubmissionOptions, poll PollOptions) (Job, error) {
	if _, e := pollOptions(poll); e != nil {
		return Job{}, e
	}
	s, e := c.SubmitJob(ctx, slug, submission)
	if e != nil {
		return Job{}, e
	}
	return c.WaitForJob(ctx, s.JobID, poll)
}
