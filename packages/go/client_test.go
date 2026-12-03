package tooley

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}
func mock(t *testing.T, token string, f roundTripFunc) *Client {
	t.Helper()
	c, e := NewClient(Config{APIToken: token, Transport: f})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func expectError(t *testing.T, e error) *Error {
	t.Helper()
	var api *Error
	if !errors.As(e, &api) {
		t.Fatalf("expected SDK error, got %v", e)
	}
	return api
}
func TestPublicAndProtectedRoutes(t *testing.T) {
	type call struct {
		method, path string
		auth         bool
		body         string
		call         func(*Client) error
	}
	ctx := context.Background()
	cases := []call{
		{"GET", "/v1/tools", false, `{"tools":[]}`, func(c *Client) error { _, e := c.ListTools(ctx); return e }},
		{"GET", "/v1/tools/a%2Fb", false, `{}`, func(c *Client) error { _, e := c.GetTool(ctx, "a/b"); return e }},
		{"GET", "/v1/jobs/j", true, `{}`, func(c *Client) error { _, e := c.GetJob(ctx, "j"); return e }},
		{"POST", "/v1/jobs/j/cancel", true, `{}`, func(c *Client) error { _, e := c.CancelJob(ctx, "j"); return e }},
		{"GET", "/v1/jobs/j/outputs", true, `{}`, func(c *Client) error { _, e := c.ListOutputs(ctx, "j"); return e }},
		{"GET", "/v1/jobs/j/outputs/0", true, "binary", func(c *Client) error {
			d, e := c.DownloadOutput(ctx, "j", 0)
			if e != nil {
				return e
			}
			defer d.Body.Close()
			b, e := io.ReadAll(d.Body)
			if string(b) != "binary" {
				t.Error("incorrect download")
			}
			return e
		}},
		{"GET", "/v1/wallet/balance", true, `{}`, func(c *Client) error { _, e := c.GetBalance(ctx); return e }},
		{"GET", "/v1/wallet/transactions?limit=20", true, `{}`, func(c *Client) error { _, e := c.ListTransactions(ctx, 20); return e }},
		{"GET", "/v1/credit-packs", false, `{}`, func(c *Client) error { _, e := c.ListCreditPacks(ctx); return e }},
		{"POST", "/v1/credit-packs/p/checkout", false, `{}`, func(c *Client) error {
			_, e := c.StartCheckout(ctx, "p", CheckoutRequest{Email: "x@example.invalid", EmailConfirmation: "x@example.invalid", Ack: "ack"})
			return e
		}},
		{"GET", "/v1/purchases/p", false, `{}`, func(c *Client) error { _, e := c.GetPurchase(ctx, "p"); return e }},
		{"POST", "/v1/retrieval/redeem", false, `{}`, func(c *Client) error {
			_, e := c.RedeemRetrieval(ctx, RedeemRequest{RetrievalID: "r", Secret: "secret"})
			return e
		}},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			calls := 0
			c := mock(t, "TOKEN", func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != tc.method || r.URL.RequestURI() != tc.path {
					t.Errorf("unexpected route: %s %s", r.Method, r.URL.RequestURI())
				}
				expected := ""
				if tc.auth {
					expected = "Bearer TOKEN"
				}
				if r.Header.Get("Authorization") != expected {
					t.Error("unexpected authentication")
				}
				if r.Method == "POST" && r.GetBody != nil {
					t.Error("POST replay enabled")
				}
				return response(200, tc.body), nil
			})
			if e := tc.call(c); e != nil || calls != 1 {
				t.Fatalf("route failed: %v (%d requests)", e, calls)
			}
		})
	}
}
func TestInvalidInputAndAuth(t *testing.T) {
	for _, origin := range []string{"http://api.example", "https://user:pass@api.example", "https://api.example/a", "https://api.example?", "https://api.example#", "https://api.example:0", "https://api.example:99999", "https://api.example\\x"} {
		if _, e := NewClient(Config{BaseURL: origin}); e == nil {
			t.Errorf("accepted invalid origin %q", origin)
		}
	}
	if _, e := NewClient(Config{APIToken: "a\r\nb"}); e == nil {
		t.Error("accepted invalid token")
	}
	c := mock(t, "", func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })
	ctx := context.Background()
	_, e := c.GetBalance(ctx)
	expectError(t, e)
	_, e = c.GetTool(ctx, "..")
	expectError(t, e)
	_, e = c.SubmitJob(ctx, "x", SubmissionOptions{})
	expectError(t, e)
	_, e = c.ListTransactions(ctx, 201)
	expectError(t, e)
	_, e = c.DownloadOutput(ctx, "x", -1)
	expectError(t, e)
}
func TestSubmissionEnvelopes(t *testing.T) {
	for _, files := range []bool{false, true} {
		t.Run(fmt.Sprint(files), func(t *testing.T) {
			c := mock(t, "TOKEN", func(r *http.Request) (*http.Response, error) {
				if r.Method != "POST" || r.URL.Path != "/v1/tools/hash/jobs" || r.Header.Get("Idempotency-Key") != "key" || r.GetBody != nil {
					t.Error("submission headers/path")
				}
				defer r.Body.Close()
				if !files {
					b, _ := io.ReadAll(r.Body)
					if string(b) != `{"algorithm":"sha256"}` {
						t.Errorf("unexpected JSON: %s", b)
					}
				} else {
					mr, e := r.MultipartReader()
					if e != nil {
						t.Fatal(e)
					}
					var names, contents []string
					for {
						p, e := mr.NextPart()
						if e == io.EOF {
							break
						}
						if e != nil {
							t.Fatal(e)
						}
						b, e := io.ReadAll(p)
						if e != nil {
							t.Fatal(e)
						}
						names = append(names, p.FormName())
						contents = append(contents, string(b))
					}
					if strings.Join(names, ",") != "params,files,files" || contents[0] != `{"algorithm":"sha256"}` || contents[1] != "\x00\xff" || contents[2] != "second" {
						t.Error("multipart contents mismatch")
					}
				}
				return response(202, `{"job_id":"j","state":"queued"}`), nil
			})
			opts := SubmissionOptions{Params: ToolParams{"algorithm": "sha256"}, IdempotencyKey: "key"}
			if files {
				opts.Files = []Upload{{Filename: "a.bin", Data: bytes.NewReader([]byte{0, 255})}, {Filename: "b.txt", Data: strings.NewReader("second"), ContentType: "text/plain"}}
			}
			s, e := c.SubmitJob(context.Background(), "hash", opts)
			if e != nil || s.JobID != "j" {
				t.Fatal("submission failed", e)
			}
		})
	}
}
func TestAmbiguousSubmissionAndReplay(t *testing.T) {
	for _, status := range []int{0, 200, 402, 409} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			c := mock(t, "SECRET", func(r *http.Request) (*http.Response, error) {
				calls++
				if status == 0 {
					return nil, errors.New("SECRET private transport diagnostic")
				}
				if status == 200 {
					return response(200, `{"job_id":"j","state":"running","deduplicated":true}`), nil
				}
				return response(status, `{"code":"SECRET","message":"private"}`), nil
			})
			s, e := c.SubmitJob(context.Background(), "hash", SubmissionOptions{IdempotencyKey: "replay-key"})
			if calls != 1 {
				t.Fatal("request retried")
			}
			if status == 200 {
				if e != nil || !s.Deduplicated {
					t.Fatal("replay failed", e)
				}
				return
			}
			api := expectError(t, e)
			if api.IdempotencyKey != "replay-key" || api.Status != status || strings.Contains(fmt.Sprintf("%v %#v", api, api), "SECRET") || api.Code == "SECRET" {
				t.Error("unsafe error/recovery")
			}
		})
	}
}
func TestRunPollingAndCancellation(t *testing.T) {
	for _, state := range []string{"result", "failed", "cancelled", "unexpected"} {
		t.Run(state, func(t *testing.T) {
			calls := 0
			c := mock(t, "TOKEN", func(r *http.Request) (*http.Response, error) {
				calls++
				switch calls {
				case 1:
					return response(202, `{"job_id":"j","state":"queued"}`), nil
				case 2:
					res := response(429, `{"code":"R_RATE"}`)
					res.Header.Set("Retry-After", "0")
					return res, nil
				case 3:
					return response(200, `{"id":"j","state":"running"}`), nil
				default:
					return response(200, `{"id":"j","state":"`+state+`"}`), nil
				}
			})
			job, e := c.Run(context.Background(), "hash", SubmissionOptions{}, PollOptions{Timeout: time.Second, Interval: time.Millisecond})
			if state == "unexpected" {
				if expectError(t, e).JobID != "j" {
					t.Error("missing recovery ID")
				}
			} else if e != nil || job.State != state {
				t.Fatal("poll failed", e)
			}
			if calls != 4 {
				t.Fatal("unexpected request count", calls)
			}
		})
	}
	calls := 0
	c := mock(t, "TOKEN", func(r *http.Request) (*http.Response, error) {
		calls++
		res := response(429, `{}`)
		res.Header.Set("Retry-After", "60")
		return res, nil
	})
	_, e := c.WaitForJob(context.Background(), "j", PollOptions{Timeout: time.Second, Interval: time.Millisecond})
	if !errors.Is(e, context.DeadlineExceeded) || calls != 1 || expectError(t, e).JobID != "j" {
		t.Fatal("deadline not respected")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, e = c.WaitForJob(ctx, "j", PollOptions{})
	if !errors.Is(e, context.Canceled) || calls != 1 {
		t.Fatal("cancellation contacted server")
	}
}
func TestMalformedAndExpiredResponses(t *testing.T) {
	for _, body := range []string{"null", "[]", "{} {}", "<html>"} {
		c := mock(t, "", func(*http.Request) (*http.Response, error) { return response(200, body), nil })
		_, e := c.ListTools(context.Background())
		expectError(t, e)
	}
	c := mock(t, "TOKEN", func(*http.Request) (*http.Response, error) { return response(410, `{"code":"R_EXPIRED"}`), nil })
	_, e := c.DownloadOutput(context.Background(), "j", 0)
	if expectError(t, e).Code != "R_EXPIRED" {
		t.Fatal("expired response lost")
	}
}
func TestNativeTLSRedirectAndProxy(t *testing.T) {
	var hit atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit.Add(1); http.Error(w, "unexpected", 500) }))
	defer target.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/tools" {
			http.Redirect(w, r, target.URL, 307)
			return
		}
		if r.URL.Path == "/v1/tools/hash/jobs" {
			if r.Header.Get("Authorization") != "Bearer TOKEN" {
				t.Error("native auth")
			}
			if r.Header.Get("Idempotency-Key") == "" {
				t.Error("missing key")
			}
			var p map[string]any
			if json.NewDecoder(r.Body).Decode(&p) != nil || p["a"] != "b" {
				t.Error("native JSON")
			}
			fmt.Fprint(w, `{"job_id":"j","state":"queued"}`)
			return
		}
		t.Error("unexpected request")
		http.Error(w, "unexpected", 500)
	}))
	defer server.Close()
	ctx := context.Background()
	c, e := NewClient(Config{BaseURL: server.URL})
	if e != nil {
		t.Fatal(e)
	}
	_, e = c.ListTools(ctx)
	expectError(t, e)
	// Trust only the fixture's certificate, preserving default security policy.
	tr := c.http.Transport.(*http.Transport)
	tr.TLSClientConfig.RootCAs = server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	c.token = "TOKEN"
	t.Setenv("HTTPS_PROXY", target.URL)
	t.Setenv("HTTP_PROXY", target.URL)
	t.Setenv("NO_PROXY", "")
	_, e = c.ListTools(ctx)
	if expectError(t, e).Status != 307 || hit.Load() != 0 {
		t.Fatal("redirect followed")
	}
	_, e = c.SubmitJob(ctx, "hash", SubmissionOptions{Params: ToolParams{"a": "b"}})
	if e != nil {
		t.Fatal(e)
	}
	if tr.Proxy != nil || !tr.DisableKeepAlives || tr.ForceAttemptHTTP2 || tr.TLSNextProto == nil {
		t.Fatal("default transport policy changed")
	}
}
