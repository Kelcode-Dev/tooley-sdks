package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	tooley "github.com/Kelcode-Dev/tooley-sdks/packages/go"
)

func fixture(t *testing.T, handler http.HandlerFunc) (cli, *bytes.Buffer, *bytes.Buffer, map[string]string) {
	t.Helper()
	s := httptest.NewTLSServer(handler)
	t.Cleanup(s.Close)
	var out, errOut bytes.Buffer
	env := map[string]string{"TOOLEY_API_TOKEN": "tfk-private-test", "TOOLEY_IDEMPOTENCY_KEY": "persisted-key"}
	c := cli{strings.NewReader(""), &out, &errOut, func(k string) string { return env[k] }, func(cfg tooley.Config) (api, error) {
		cfg.BaseURL = s.URL
		cfg.Transport = s.Client().Transport
		return tooley.NewClient(cfg)
	}}
	return c, &out, &errOut, env
}

func TestPublicDiscoveryAndOfflineHelp(t *testing.T) {
	var calls atomic.Int32
	c, out, diag, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("public route sent credential")
		}
		switch r.URL.Path {
		case "/v1/tools":
			fmt.Fprint(w, `{"tools":[{"id":"future-tool","credits":2}]}`)
		case "/v1/tools/future-tool":
			fmt.Fprint(w, `{"id":"future-tool","input":{"params":{"type":"object"}}}`)
		default:
			t.Error("unexpected route")
			w.WriteHeader(404)
		}
	})
	for _, args := range [][]string{{"help"}, {"version"}, {"tools", "list"}, {"tools", "describe", "future-tool"}} {
		if code := c.run(context.Background(), args); code != 0 {
			t.Fatalf("exit %d: %s", code, diag)
		}
	}
	if calls.Load() != 2 || !strings.Contains(out.String(), "future-tool") {
		t.Fatal("discovery or offline help failed")
	}
}

func TestRunMultipartAndDownload(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input file.png")
	output := filepath.Join(dir, "output.png")
	if err := os.WriteFile(input, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	var submissions, downloads atomic.Int32
	c, out, diag, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tfk-private-test" {
			t.Error("missing token")
		}
		switch r.URL.Path {
		case "/v1/tools/future-image-tool/jobs":
			submissions.Add(1)
			if r.Method != "POST" || r.Header.Get("Idempotency-Key") != "persisted-key" {
				t.Error("submission contract")
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error("multipart parse")
				w.WriteHeader(400)
				return
			}
			defer r.MultipartForm.RemoveAll()
			f, h, err := r.FormFile("files")
			if err != nil {
				t.Error("missing file")
				w.WriteHeader(400)
				return
			}
			defer f.Close()
			b, _ := io.ReadAll(f)
			if h.Filename != "input file.png" || string(b) != "original" || r.FormValue("params") != `{"quality":80}` {
				t.Error("wrong input")
			}
			fmt.Fprint(w, `{"job_id":"job-1","state":"queued","price_credits":2}`)
		case "/v1/jobs/job-1":
			fmt.Fprint(w, `{"id":"job-1","state":"result"}`)
		case "/v1/jobs/job-1/outputs":
			fmt.Fprint(w, `{"job_id":"job-1","outputs":[{"index":0,"name":"../../escape"}]}`)
		case "/v1/jobs/job-1/outputs/0":
			downloads.Add(1)
			w.Header().Set("Content-Disposition", `attachment; filename="../../escape"`)
			fmt.Fprint(w, "compressed")
		default:
			t.Error("unexpected route")
			w.WriteHeader(404)
		}
	})
	args := []string{"tools", "run", "future-image-tool", "--file", input, "--params", `{"quality":80}`, "--output", output}
	if code := c.run(context.Background(), args); code != 0 {
		t.Fatalf("exit %d: %s", code, diag)
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != "compressed" {
		t.Fatal("bad output")
	}
	var result runResult
	if json.Unmarshal(out.Bytes(), &result) != nil || !result.Downloaded || result.Submission.JobID != "job-1" || result.Job.State != "result" {
		t.Fatal("bad JSON result")
	}
	out.Reset()
	if c.run(context.Background(), args) == 0 || submissions.Load() != 1 || downloads.Load() != 1 {
		t.Fatal("existing destination caused a second submission")
	}
	b, _ := os.ReadFile(output)
	if string(b) != "compressed" {
		t.Fatal("overwritten")
	}
}

func TestSubmissionFailuresAndRecovery(t *testing.T) {
	for _, tc := range []struct {
		name         string
		submissionOK bool
		state        string
		want         int
	}{
		{"ambiguous", false, "", 1}, {"polling failure", true, "", 1}, {"failed", true, "failed", 3}, {"cancelled", true, "cancelled", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var submissions atomic.Int32
			c, out, diag, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" {
					submissions.Add(1)
					b, _ := io.ReadAll(r.Body)
					if string(b) != `{"number":9007199254740993}` {
						t.Error("number not preserved")
					}
					if !tc.submissionOK {
						w.WriteHeader(502)
						fmt.Fprint(w, `{"message":"tfk-private-test persisted-key"}`)
						return
					}
					fmt.Fprint(w, `{"job_id":"recoverable","state":"queued"}`)
					return
				}
				if tc.state == "" {
					w.WriteHeader(503)
					return
				}
				fmt.Fprintf(w, `{"id":"recoverable","state":%q}`, tc.state)
			})
			c.in = strings.NewReader(`{"number":9007199254740993}`)
			code := c.run(context.Background(), []string{"tools", "run", "new-tool", "--params-file", "-"})
			if code != tc.want || submissions.Load() != 1 {
				t.Fatalf("exit %d, submissions %d, diagnostic %s", code, submissions.Load(), diag)
			}
			if tc.submissionOK && !strings.Contains(out.String(), "recoverable") {
				t.Fatal("missing recovery ID")
			}
			if strings.Contains(diag.String(), "tfk-private-test") || strings.Contains(diag.String(), "persisted-key") {
				t.Fatal("leaked secret or key")
			}
		})
	}
}

func TestRejectInvalidInputBeforeNetwork(t *testing.T) {
	c, _, diag, env := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected network request")
		w.WriteHeader(500)
	})
	for _, args := range [][]string{
		{"tools", "run", "x", "--params", "null"},
		{"tools", "run", "x", "--params", `{"x":1}{}`},
		{"tools", "run", "x", "--params", "[]"},
		{"tools", "run", "x", "--params", "{}", "--params-file", "-"},
		{"tools", "run", "x", "--timeout", "-1s"},
		{"tools", "run", "x", "--secret-flag", "tfk-private-test"},
		{"jobs", "download", "id", "--index", "-1", "--output", "x"},
	} {
		if code := c.run(context.Background(), args); code != 2 {
			t.Fatalf("invalid args returned %d", code)
		}
	}
	delete(env, "TOOLEY_IDEMPOTENCY_KEY")
	if c.run(context.Background(), []string{"tools", "submit", "x"}) != 2 {
		t.Fatal("missing key accepted")
	}
	delete(env, "TOOLEY_API_TOKEN")
	if c.run(context.Background(), []string{"wallet", "balance"}) != 2 {
		t.Fatal("missing token accepted")
	}
	if strings.Contains(diag.String(), "tfk-private-test") {
		t.Fatal("argument leaked")
	}
}

func TestPartialDownloadLeavesNoDestination(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result")
	c, _, _, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		fmt.Fprint(w, "partial")
	})
	if code := c.run(context.Background(), []string{"jobs", "download", "job", "--index", "0", "--output", path}); code != 1 {
		t.Fatalf("exit %d", code)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatal("partial output or temp file remained")
	}
}

func TestConcurrentDestinationIsNeverOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result")
	c, _, _, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if err := os.WriteFile(path, []byte("other writer"), 0600); err != nil {
			t.Error(err)
		}
		fmt.Fprint(w, "download")
	})
	if code := c.run(context.Background(), []string{"jobs", "download", "job", "--index", "0", "--output", path}); code != 1 {
		t.Fatal("overwrite race accepted")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "other writer" {
		t.Fatal("existing data overwritten")
	}
}

func TestJobAndWalletCommands(t *testing.T) {
	var calls atomic.Int32
	c, _, diag, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/v1/tools/x/jobs":
			fmt.Fprint(w, `{"job_id":"j","state":"queued"}`)
		case "/v1/jobs/j", "/v1/jobs/j/cancel":
			if r.URL.Path == "/v1/jobs/j/cancel" && r.Method != "POST" {
				t.Error("cancel not POST")
			}
			fmt.Fprint(w, `{"id":"j","state":"cancelled"}`)
		case "/v1/jobs/j/outputs":
			fmt.Fprint(w, `{"job_id":"j","outputs":[]}`)
		case "/v1/wallet/balance":
			fmt.Fprint(w, `{"available_credits":10}`)
		case "/v1/wallet/transactions":
			if r.URL.Query().Get("limit") != "3" {
				t.Error("limit not forwarded")
			}
			fmt.Fprint(w, `{"transactions":[]}`)
		case "/v1/credit-packs":
			if r.Header.Get("Authorization") != "" {
				t.Error("public token sent")
			}
			fmt.Fprint(w, `{"packages":[]}`)
		default:
			t.Error("unexpected route")
			w.WriteHeader(404)
		}
	})
	for _, args := range [][]string{{"tools", "submit", "x"}, {"jobs", "status", "j"}, {"jobs", "cancel", "j"}, {"jobs", "outputs", "j"}, {"wallet", "balance"}, {"wallet", "transactions", "--limit", "3"}, {"credits", "packs"}} {
		if code := c.run(context.Background(), args); code != 0 {
			t.Fatalf("exit %d: %s", code, diag)
		}
	}
	if code := c.run(context.Background(), []string{"jobs", "wait", "j"}); code != 3 {
		t.Fatalf("wait exit %d", code)
	}
	if calls.Load() != 8 {
		t.Fatalf("got %d calls", calls.Load())
	}
}
