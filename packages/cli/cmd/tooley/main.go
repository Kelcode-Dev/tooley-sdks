package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	tooley "github.com/Kelcode-Dev/tooley-sdks/packages/go"
)

const usage = `Tooley CLI

Usage:
  tooley auth [--no-browser] [--label NAME] [--replace]
  tooley auth status
  tooley auth logout
  tooley tools list
  tooley tools describe SLUG
  tooley tools run SLUG [--file PATH ...] [--params JSON | --params-file PATH|-]
                       [--idempotency-key KEY] [--timeout DURATION] [--interval DURATION]
                       [--output PATH]
  tooley tools submit SLUG [--file PATH ...] [--params JSON | --params-file PATH|-]
                          [--idempotency-key KEY]
  tooley jobs status ID
  tooley jobs wait ID [--timeout DURATION] [--interval DURATION]
  tooley jobs cancel ID
  tooley jobs outputs ID
  tooley jobs download ID --index N --output PATH
  tooley wallet balance
  tooley wallet transactions [--limit N]
  tooley credits packs
  tooley version
  tooley help

Protected operations use a stored device credential or TOOLEY_API_TOKEN.
Submissions use an explicit
idempotency key (flag or TOOLEY_IDEMPOTENCY_KEY) or a generated UUIDv4.
JSON results go to stdout; diagnostics go to stderr. Files are never overwritten.
`

type api interface {
	ListTools(context.Context) (tooley.ToolList, error)
	GetTool(context.Context, string) (tooley.Tool, error)
	SubmitJob(context.Context, string, tooley.SubmissionOptions) (tooley.JobSubmission, error)
	GetJob(context.Context, string) (tooley.Job, error)
	WaitForJob(context.Context, string, tooley.PollOptions) (tooley.Job, error)
	CancelJob(context.Context, string) (tooley.Job, error)
	ListOutputs(context.Context, string) (tooley.OutputIndex, error)
	DownloadOutput(context.Context, string, int64) (*tooley.Download, error)
	GetBalance(context.Context) (tooley.WalletBalance, error)
	ListTransactions(context.Context, int) (tooley.WalletTransactions, error)
	ListCreditPacks(context.Context) (tooley.CreditPackList, error)
}

type cli struct {
	in                io.Reader
	out, errOut       io.Writer
	env               func(string) string
	newClient         func(tooley.Config) (api, error)
	storeFactory      func(string, string) (credentialStore, error)
	preferenceFactory func(string) (backendPreference, error)
	interactive       func() bool
	openBrowser       func(context.Context, string) error
	waitPoll          func(context.Context, time.Duration) error
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	c := cli{in: os.Stdin, out: os.Stdout, errOut: os.Stderr, env: os.Getenv, newClient: func(cfg tooley.Config) (api, error) {
		return tooley.NewClient(cfg)
	}}
	code := c.run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

func (c cli) diagnostic(message string) { fmt.Fprintln(c.errOut, message) }

func (c cli) badUsage(message string) int {
	c.diagnostic(message + " See 'tooley help'.")
	return 2
}

func (c cli) failed(ctx context.Context, err error, message string) int {
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		c.diagnostic("Interrupted. Remote jobs are not automatically cancelled.")
		return 130
	}
	var apiErr *tooley.Error
	if errors.As(err, &apiErr) {
		c.diagnostic(message + ": " + apiErr.Error())
		c.rateLimitDiagnostic(err)
	} else {
		// Never echo arbitrary transport errors, input, file paths or secrets.
		c.diagnostic(message)
	}
	return 1
}

// Report only the SDK-parsed delay, never arbitrary response headers or bodies.
// Round fractional seconds up (HTTP-date Retry-After) without overflowing.
func (c cli) rateLimitDiagnostic(err error) {
	var apiErr *tooley.Error
	if errors.As(err, &apiErr) && apiErr.Status == 429 && apiErr.RetryAfter > 0 {
		seconds := apiErr.RetryAfter / time.Second
		if apiErr.RetryAfter%time.Second != 0 {
			seconds++
		}
		c.diagnostic(fmt.Sprintf("Retry-After: %d seconds.", seconds))
	}
}

func (c cli) emit(value any) int {
	if err := json.NewEncoder(c.out).Encode(value); err != nil {
		c.diagnostic("Could not write JSON result.")
		return 1
	}
	return 0
}

// Set only when building reviewed release binaries; go install uses build info.
var releaseVersion string

func version() string {
	if releaseVersion != "" {
		return releaseVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

const sdkModulePath = "github.com/Kelcode-Dev/tooley-sdks/packages/go"

// Read the actual linked module version, not a static copy of go.mod.
func sdkVersion(info *debug.BuildInfo) string {
	if info != nil {
		for _, dep := range info.Deps {
			if dep == nil || dep.Path != sdkModulePath {
				continue
			}
			if dep.Replace != nil {
				if dep.Replace.Version == "" {
					return "(devel)"
				}
				return dep.Replace.Version
			}
			if dep.Version != "" {
				return dep.Version
			}
		}
	}
	return "(unknown)"
}

func (c cli) config(token string) (tooley.Config, int) {
	if c.env("TOOLEY_API_URL") != "" {
		return tooley.Config{}, c.badUsage("Runtime API URL overrides are not supported. Use a development build.")
	}
	cfg := tooley.Config{APIToken: token, BaseURL: apiOrigin}
	if !validOrigin(apiOrigin) || !validOrigin(verificationOrigin) {
		return cfg, c.badUsage("Invalid compiled Tooley origins.")
	}
	if value := c.env("TOOLEY_REQUEST_TIMEOUT"); value != "" {
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			return cfg, c.badUsage("Invalid TOOLEY_REQUEST_TIMEOUT.")
		}
		cfg.Timeout = d
	}
	return cfg, 0
}

func (c cli) clientWithToken(token string) (api, int) {
	cfg, code := c.config(token)
	if code != 0 {
		return nil, code
	}
	client, err := c.newClient(cfg)
	if err != nil {
		c.diagnostic("Invalid Tooley client configuration.")
		return nil, 2
	}
	return client, 0
}

func (c cli) client(protected bool) (api, int) {
	token := ""
	if protected {
		var code int
		token, code = c.environmentToken()
		if code != 0 {
			return nil, code
		}
		if token == "" {
			store, _, err := c.credentials()
			if err != nil {
				return nil, c.authStorageError()
			}
			record, err := store.load()
			if errors.Is(err, errNoCredential) {
				return nil, c.badUsage("Run tooley auth or set TOOLEY_API_TOKEN.")
			}
			if err != nil || !record.valid(apiOrigin) {
				return nil, c.authStorageError()
			}
			if record.ExpiresAtMS <= time.Now().UnixMilli() {
				return nil, c.badUsage("Device credential has expired. Run tooley auth --replace.")
			}
			token = record.Token
		}
	}
	return c.clientWithToken(token)
}

func flags() *flag.FlagSet {
	f := flag.NewFlagSet("tooley", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	return f
}

func parse(f *flag.FlagSet, args []string) bool {
	return f.Parse(args) == nil && f.NArg() == 0
}

func (c cli) run(ctx context.Context, args []string) int {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h")) {
		fmt.Fprint(c.out, usage)
		return 0
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		info, _ := debug.ReadBuildInfo()
		return c.emit(map[string]string{"version": version(), "sdk_version": sdkVersion(info), "api_contract": tooley.APIContractVersion, "api_origin": apiOrigin, "verification_origin": verificationOrigin})
	}
	if args[0] == "auth" {
		return c.auth(ctx, args[1:])
	}
	if len(args) < 2 {
		return c.badUsage("Unknown command.")
	}
	if len(args) == 3 && (args[2] == "--help" || args[2] == "-h") {
		fmt.Fprint(c.out, usage)
		return 0
	}
	command, rest := args[0]+" "+args[1], args[2:]
	switch command {
	case "tools run", "tools submit":
		return c.submit(ctx, rest, command == "tools run")
	case "jobs wait":
		return c.wait(ctx, rest)
	case "jobs download":
		return c.download(ctx, rest)
	case "wallet transactions":
		f := flags()
		limit := f.Int("limit", 0, "")
		if !parse(f, rest) || *limit < 0 || *limit > 200 {
			return c.badUsage("Invalid wallet transactions arguments.")
		}
		client, code := c.client(true)
		if code != 0 {
			return code
		}
		v, err := client.ListTransactions(ctx, *limit)
		return c.respond(ctx, v, err)
	case "tools list", "wallet balance", "credits packs":
		if len(rest) != 0 {
			return c.badUsage("Unexpected arguments.")
		}
		client, code := c.client(command == "wallet balance")
		if code != 0 {
			return code
		}
		switch command {
		case "tools list":
			v, err := client.ListTools(ctx)
			return c.respond(ctx, v, err)
		case "wallet balance":
			v, err := client.GetBalance(ctx)
			return c.respond(ctx, v, err)
		default:
			v, err := client.ListCreditPacks(ctx)
			return c.respond(ctx, v, err)
		}
	case "tools describe", "jobs status", "jobs cancel", "jobs outputs":
		if len(rest) != 1 || !validID(rest[0]) {
			return c.badUsage("Expected one identifier.")
		}
		client, code := c.client(command != "tools describe")
		if code != 0 {
			return code
		}
		switch command {
		case "tools describe":
			v, err := client.GetTool(ctx, rest[0])
			return c.respond(ctx, v, err)
		case "jobs status":
			v, err := client.GetJob(ctx, rest[0])
			return c.respond(ctx, v, err)
		case "jobs cancel":
			v, err := client.CancelJob(ctx, rest[0])
			return c.respond(ctx, v, err)
		default:
			v, err := client.ListOutputs(ctx, rest[0])
			return c.respond(ctx, v, err)
		}
	default:
		return c.badUsage("Unknown command.")
	}
}

func validID(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.HasPrefix(id, "-") && !strings.ContainsAny(id, "/\\\r\n\x00")
}

func (c cli) respond(ctx context.Context, value any, err error) int {
	if err != nil {
		return c.failed(ctx, err, "Request failed")
	}
	return c.emit(value)
}

type filesFlag []string

func (f *filesFlag) String() string { return "" }
func (f *filesFlag) Set(s string) error {
	if s == "" {
		return errors.New("empty file path")
	}
	*f = append(*f, s)
	return nil
}

type polling struct{ timeout, interval *time.Duration }

func pollFlags(f *flag.FlagSet) polling {
	return polling{f.Duration("timeout", 5*time.Minute, ""), f.Duration("interval", time.Second, "")}
}
func (p polling) valid() bool { return *p.timeout > 0 && *p.interval >= time.Second }
func (p polling) options() tooley.PollOptions {
	return tooley.PollOptions{Timeout: *p.timeout, Interval: *p.interval}
}

const maxParamsBytes = 16 << 20

func readParams(r io.Reader) (tooley.ToolParams, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxParamsBytes+1))
	if err != nil || len(data) > maxParamsBytes {
		return nil, errors.New("parameter input unreadable or too large")
	}
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	var p tooley.ToolParams
	if err := d.Decode(&p); err != nil || p == nil {
		return nil, errors.New("parameters must be a JSON object")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, errors.New("parameters must contain exactly one JSON object")
	}
	return p, nil
}

func (c cli) params(inline, path string) (tooley.ToolParams, error) {
	if inline != "" && path != "" {
		return nil, errors.New("choose one parameter source")
	}
	if path == "-" {
		return readParams(c.in)
	}
	if path != "" {
		f, err := openRegular(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return readParams(f)
	}
	if inline != "" {
		return readParams(strings.NewReader(inline))
	}
	return tooley.ToolParams{}, nil
}

func openRegular(path string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("input is not a readable regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("input is not a readable regular file")
	}
	return f, nil
}

func validKey(key string) bool {
	if len(key) == 0 || len(key) > 200 {
		return false
	}
	for _, b := range []byte(key) {
		if b < 33 || b > 126 {
			return false
		}
	}
	return true
}

// randomKey generates an RFC 9562 UUIDv4 using the operating system CSPRNG.
func randomKey() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// Only generated keys are returned as intentional recovery data on stdout;
// caller-supplied keys and credentials are not echoed.
type submitResult struct {
	tooley.JobSubmission
	IdempotencyKey string `json:"idempotency_key,omitempty"`
}

type runResult struct {
	IdempotencyKey string               `json:"idempotency_key,omitempty"`
	Submission     tooley.JobSubmission `json:"submission"`
	Job            *tooley.Job          `json:"job,omitempty"`
	Downloaded     bool                 `json:"downloaded"`
}

func (c cli) submit(ctx context.Context, args []string, wait bool) int {
	if len(args) == 0 || !validID(args[0]) {
		return c.badUsage("Expected a tool slug.")
	}
	slug := args[0]
	f := flags()
	var paths filesFlag
	f.Var(&paths, "file", "")
	inline := f.String("params", "", "")
	path := f.String("params-file", "", "")
	key := f.String("idempotency-key", c.env("TOOLEY_IDEMPOTENCY_KEY"), "")
	var p polling
	var output *string
	if wait {
		p = pollFlags(f)
		output = f.String("output", "", "")
	}
	if !parse(f, args[1:]) || (wait && !p.valid()) {
		return c.badUsage("Invalid submission arguments.")
	}
	explicitFlag := false
	f.Visit(func(opt *flag.Flag) {
		if opt.Name == "idempotency-key" {
			explicitFlag = true
		}
	})
	if (explicitFlag || *key != "") && !validKey(*key) {
		return c.badUsage("Invalid idempotency key.")
	}
	if wait && *output != "" {
		if err := checkDestination(*output); err != nil {
			return c.failed(ctx, err, "Output destination is not available")
		}
	}
	params, err := c.params(*inline, *path)
	if err != nil {
		return c.badUsage("Parameters must be one JSON object from a single readable source (maximum 16 MiB).")
	}
	client, code := c.client(true)
	if code != 0 {
		return code
	}
	var uploads []tooley.Upload
	var handles []*os.File
	defer func() {
		for _, h := range handles {
			h.Close()
		}
	}()
	for _, path := range paths {
		h, err := openRegular(path)
		if err != nil {
			return c.failed(ctx, err, "Could not open upload file")
		}
		handles = append(handles, h)
		uploads = append(uploads, tooley.Upload{Filename: filepath.Base(path), Data: h})
	}
	// Generate once per logical invocation, never per attempt. A caller
	// needing crash-safe recovery must persist an explicit key beforehand.
	var generatedKey string
	if *key == "" {
		generatedKey, err = randomKey()
		if err != nil {
			return c.failed(ctx, err, "Could not generate idempotency key")
		}
		*key = generatedKey
	}
	// Exactly one call. Reuse the same key and unchanged inputs after an
	// ambiguous outcome; never automatically submit again.
	sub, err := client.SubmitJob(ctx, slug, tooley.SubmissionOptions{Params: params, Files: uploads, IdempotencyKey: *key})
	for _, h := range handles {
		h.Close()
	}
	handles = nil
	if err != nil {
		code := c.failed(ctx, err, "Submission failed; do not submit with a new key until the outcome is known")
		if generatedKey != "" && c.emit(map[string]string{"idempotency_key": generatedKey}) != 0 {
			return 1
		}
		return code
	}
	if !wait {
		return c.emit(submitResult{JobSubmission: sub, IdempotencyKey: generatedKey})
	}
	result := runResult{Submission: sub, IdempotencyKey: generatedKey}
	job, err := client.WaitForJob(ctx, sub.JobID, p.options())
	if err != nil {
		code := c.failed(ctx, err, "Could not finish waiting; recover using the returned job ID")
		if c.emit(result) != 0 {
			return 1
		}
		return code
	}
	result.Job = &job
	code = terminalCode(job)
	if code == 0 && *output != "" {
		list, err := client.ListOutputs(ctx, sub.JobID)
		if err != nil || list.JobID != sub.JobID || len(list.Outputs) != 1 || list.Outputs[0].Index < 0 {
			code = c.failed(ctx, err, "Expected exactly one output; inspect the job outputs and download explicitly")
		} else if err := saveOutput(ctx, client, sub.JobID, list.Outputs[0].Index, *output); err != nil {
			code = c.failed(ctx, err, "Could not save output; recover using jobs download")
		} else {
			result.Downloaded = true
		}
	}
	if c.emit(result) != 0 {
		return 1
	}
	return code
}

func terminalCode(job tooley.Job) int {
	if job.State == "result" {
		return 0
	}
	return 3
}

func (c cli) wait(ctx context.Context, args []string) int {
	if len(args) == 0 || !validID(args[0]) {
		return c.badUsage("Expected a job ID.")
	}
	f := flags()
	p := pollFlags(f)
	if !parse(f, args[1:]) || !p.valid() {
		return c.badUsage("Invalid polling arguments.")
	}
	client, code := c.client(true)
	if code != 0 {
		return code
	}
	job, err := client.WaitForJob(ctx, args[0], p.options())
	if err != nil {
		return c.failed(ctx, err, "Could not finish waiting")
	}
	if c.emit(job) != 0 {
		return 1
	}
	return terminalCode(job)
}

func (c cli) download(ctx context.Context, args []string) int {
	if len(args) == 0 || !validID(args[0]) {
		return c.badUsage("Expected a job ID.")
	}
	f := flags()
	index := f.Int64("index", -1, "")
	output := f.String("output", "", "")
	if !parse(f, args[1:]) || *index < 0 || *output == "" {
		return c.badUsage("An output index and destination are required.")
	}
	if err := checkDestination(*output); err != nil {
		return c.failed(ctx, err, "Output destination is not available")
	}
	client, code := c.client(true)
	if code != 0 {
		return code
	}
	if err := saveOutput(ctx, client, args[0], *index, *output); err != nil {
		return c.failed(ctx, err, "Could not save output")
	}
	return c.emit(map[string]any{"job_id": args[0], "index": *index, "downloaded": true})
}
