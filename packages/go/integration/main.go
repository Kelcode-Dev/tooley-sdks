// Command integration exercises the live commercial API using dedicated wallets.
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"time"

	tooley "github.com/Kelcode-Dev/tooley-sdks/packages/go"
)

const slug = "colour-converter"

var colour = tooley.ToolParams{"value": "#336699", "from_format": "hex"}
var ctx context.Context

// Never print error details, identifiers, responses or credentials in CI.
func check(ok bool, label string) {
	if !ok {
		panic(label)
	}
}
func must[T any](v T, e error) T {
	if e != nil {
		panic("SDK call failed; investigate before retrying")
	}
	return v
}
func failWith(e error, status int, code string) *tooley.Error {
	var api *tooley.Error
	check(errors.As(e, &api) && api.Status == status && (code == "" || api.Code == code), "unexpected API refusal")
	return api
}
func key() string {
	var b [16]byte
	_, e := rand.Read(b[:])
	check(e == nil, "could not generate key")
	return hex.EncodeToString(b[:])
}
func client(token string) *tooley.Client {
	return must(tooley.NewClient(tooley.Config{APIToken: token, BaseURL: os.Getenv("TOOLEY_API_URL")}))
}
func balance(c *tooley.Client) tooley.WalletBalance {
	b := must(c.GetBalance(ctx))
	check(b.WalletID != "" && b.ReservedCredits == 0, "wallet has outstanding reservations or missing identity")
	return b
}
func same(before, after tooley.WalletBalance) {
	check(before.WalletID == after.WalletID && before.AvailableCredits == after.AvailableCredits && before.ReservedCredits == after.ReservedCredits, "wallet balance changed unexpectedly")
}
func movement(before, after tooley.WalletBalance, spent int64) {
	check(before.WalletID == after.WalletID && before.AvailableCredits-after.AvailableCredits == spent && after.ReservedCredits == 0, "unexpected wallet settlement")
}
func ledger(c *tooley.Client, id string, price int64, outcome string) {
	tx := must(c.ListTransactions(ctx, 200))
	count, reserve, final := 0, 0, 0
	for _, r := range tx.Transactions {
		if r.JobID == nil || *r.JobID != id {
			continue
		}
		count++
		switch r.Kind {
		case "reserve":
			check(r.DeltaAvailable == -price && r.DeltaReserved == price, "incorrect reserve")
			reserve++
		case outcome:
			available := int64(0)
			if outcome == "release" {
				available = price
			}
			check(r.DeltaAvailable == available && r.DeltaReserved == -price, "incorrect final ledger movement")
			final++
		}
	}
	check(count == 2 && reserve == 1 && final == 1, "unexpected ledger rows")
}
func submit(c *tooley.Client, tool string, opts tooley.SubmissionOptions) tooley.JobSubmission {
	s := must(c.SubmitJob(ctx, tool, opts))
	check(!s.Deduplicated && s.PriceCredits > 0, "unexpected submission")
	return s
}
func finish(c *tooley.Client, s tooley.JobSubmission, state string) tooley.Job {
	j := must(c.WaitForJob(ctx, s.JobID, tooley.PollOptions{}))
	check(j.State == state, "unexpected terminal state")
	outcome := "release"
	if state == "result" {
		outcome = "settle"
	}
	ledger(c, j.ID, s.PriceCredits, outcome)
	return j
}
func smoke(c *tooley.Client) {
	check(len(must(c.ListTools(ctx)).Tools) > 0, "empty catalogue")
	check(must(c.GetTool(ctx, slug)).ID == slug, "tool discovery mismatch")
	must(c.ListCreditPacks(ctx))
	balance(c)
	must(c.ListTransactions(ctx, 1))
	fmt.Println("PASS: catalogue, wallet and ledger discovery")
}
func positive(c *tooley.Client) {
	before := balance(c)
	tool := must(c.GetTool(ctx, slug))
	zipTool := must(c.GetTool(ctx, "zip-create"))
	check(tool.Input.Files.Min == 0 && zipTool.Input.Files.Min == 1 && before.AvailableCredits >= tool.Credits+zipTool.Credits, "catalogue or budget mismatch")
	opts := tooley.SubmissionOptions{Params: colour, IdempotencyKey: key()}
	s := submit(c, slug, opts)
	check(s.PriceCredits == tool.Credits, "tariff mismatch")
	replay := must(c.SubmitJob(ctx, slug, opts))
	check(replay.Deduplicated && replay.JobID == s.JobID, "replay mismatch")
	job := finish(c, s, "result")
	check(job.Result != nil && job.Result.Metadata["hex"] == "#336699", "unexpected result")
	job = must(c.Run(ctx, zipTool.ID, tooley.SubmissionOptions{IdempotencyKey: key(), Files: []tooley.Upload{{Filename: "hello.txt", Data: strings.NewReader("Hello from Tooley Go!\n"), ContentType: "text/plain"}}}, tooley.PollOptions{}))
	check(job.State == "result", "ZIP job failed")
	ledger(c, job.ID, zipTool.Credits, "settle")
	outputs := must(c.ListOutputs(ctx, job.ID))
	check(len(outputs.Outputs) == 1, "unexpected output count")
	d := must(c.DownloadOutput(ctx, job.ID, outputs.Outputs[0].Index))
	defer d.Body.Close()
	b := must(io.ReadAll(io.LimitReader(d.Body, 1<<20+1)))
	check(len(b) <= 1<<20, "unexpected ZIP size")
	if d.ContentLength >= 0 {
		check(int64(len(b)) == d.ContentLength, "download length mismatch")
	}
	if outputs.Outputs[0].Bytes != nil {
		check(int64(len(b)) == *outputs.Outputs[0].Bytes, "output length mismatch")
	}
	z := must(zip.NewReader(bytes.NewReader(b), int64(len(b))))
	check(len(z.File) == 1 && z.File[0].Name == "hello.txt", "unexpected ZIP contents")
	f := must(z.File[0].Open())
	defer f.Close()
	check(string(must(io.ReadAll(io.LimitReader(f, 1024)))) == "Hello from Tooley Go!\n", "ZIP content mismatch")
	movement(before, balance(c), tool.Credits+zipTool.Credits)
	fmt.Println("PASS: JSON, deduplication, multipart, download and exact settlement")
}
func negative(c *tooley.Client) {
	before := balance(c)
	tool := must(c.GetTool(ctx, slug))
	check(before.AvailableCredits >= 2*tool.Credits, "insufficient test budget")
	_, e := client("tfk-invalid-test-token").GetBalance(ctx)
	failWith(e, 401, "J_CREDENTIAL_INVALID")
	_, e = client("").GetBalance(ctx)
	var api *tooley.Error
	check(errors.As(e, &api) && api.Status == 0, "missing auth not rejected locally")
	_, e = c.GetTool(ctx, "nonexistent-sdk-test-tool")
	failWith(e, 404, "J_TOOL_NOT_COMMERCIAL")
	cases := []struct {
		params tooley.ToolParams
		code   string
	}{{tooley.ToolParams{}, "V_MISSING_PARAM"}, {tooley.ToolParams{"value": "#336699", "from_format": "hex", "unexpected": true}, "V_UNKNOWN_PARAM"}, {tooley.ToolParams{"value": 12345}, "V_INVALID_PARAM"}}
	for _, tc := range cases {
		_, e = c.SubmitJob(ctx, slug, tooley.SubmissionOptions{Params: tc.params, IdempotencyKey: key()})
		failWith(e, 422, tc.code)
	}
	same(before, balance(c))
	opts := tooley.SubmissionOptions{Params: colour, IdempotencyKey: key()}
	s := submit(c, slug, opts)
	_, e = c.SubmitJob(ctx, slug, tooley.SubmissionOptions{Params: tooley.ToolParams{"value": "#FF0000", "from_format": "hex"}, IdempotencyKey: opts.IdempotencyKey})
	failWith(e, 409, "J_IDEMPOTENCY_CONFLICT")
	finish(c, s, "result")
	mid := balance(c)
	movement(before, mid, tool.Credits)
	opts = tooley.SubmissionOptions{Params: tooley.ToolParams{"value": "not-a-colour", "from_format": "hex"}, IdempotencyKey: key()}
	s = submit(c, slug, opts)
	failed := finish(c, s, "failed")
	check(failed.Error != nil && failed.Error.Code == "E_BAD_COLOUR" && !failed.Error.Retryable, "failure semantics mismatch")
	replay := must(c.SubmitJob(ctx, slug, opts))
	check(replay.Deduplicated && replay.JobID == s.JobID && replay.State == "failed", "failed replay mismatch")
	same(mid, balance(c))
	fmt.Println("PASS: authentication, validation, conflict and failed-job release")
}
func edge(owner, secondary, empty *tooley.Client) {
	before := balance(owner)
	other := balance(secondary)
	zero := balance(empty)
	check(before.WalletID != other.WalletID && other.WalletID != zero.WalletID && before.WalletID != zero.WalletID && zero.AvailableCredits == 0, "wallet isolation configuration mismatch")
	tool := must(owner.GetTool(ctx, slug))
	check(before.AvailableCredits >= tool.Credits && other.AvailableCredits > 0 && tool.Retention.ResultMinutes > 0, "budget or retention mismatch")
	zeroLedger := must(empty.ListTransactions(ctx, 200))
	otherLedger := must(secondary.ListTransactions(ctx, 200))
	_, e := empty.SubmitJob(ctx, slug, tooley.SubmissionOptions{Params: colour, IdempotencyKey: key()})
	failWith(e, 402, "")
	same(zero, balance(empty))
	check(reflect.DeepEqual(zeroLedger, must(empty.ListTransactions(ctx, 200))), "empty wallet ledger changed")
	s := submit(owner, slug, tooley.SubmissionOptions{Params: colour, IdempotencyKey: key()})
	j := finish(owner, s, "result")
	o := must(owner.ListOutputs(ctx, j.ID))
	check(len(o.Outputs) > 0, "no owner output")
	idx := o.Outputs[0].Index
	d := must(owner.DownloadOutput(ctx, j.ID, idx))
	b := must(io.ReadAll(io.LimitReader(d.Body, 1<<20+1)))
	d.Body.Close()
	check(len(b) > 0 && len(b) <= 1<<20, "owner output mismatch")
	unknown := key()
	for _, foreign := range []*tooley.Client{secondary, empty} {
		operations := []func(string) error{func(id string) error { _, e := foreign.GetJob(ctx, id); return e }, func(id string) error { _, e := foreign.ListOutputs(ctx, id); return e }, func(id string) error {
			d, e := foreign.DownloadOutput(ctx, id, idx)
			if d != nil {
				d.Body.Close()
			}
			return e
		}, func(id string) error { _, e := foreign.CancelJob(ctx, id); return e }}
		for _, op := range operations {
			a := failWith(op(unknown), 404, "")
			b := failWith(op(j.ID), 404, "")
			check(a.Code == b.Code, "foreign job differs from unknown job")
		}
	}
	same(other, balance(secondary))
	same(zero, balance(empty))
	check(reflect.DeepEqual(otherLedger, must(secondary.ListTransactions(ctx, 200))) && reflect.DeepEqual(zeroLedger, must(empty.ListTransactions(ctx, 200))), "foreign ledger changed")
	movement(before, balance(owner), tool.Credits)
	fmt.Println("PASS: insufficient credits, owner access and wallet isolation")
}
func cancellation(c *tooley.Client) {
	before := balance(c)
	tool := must(c.GetTool(ctx, slug))
	check(before.AvailableCredits >= tool.Credits, "insufficient test budget")
	opts := tooley.SubmissionOptions{Params: colour, IdempotencyKey: key()}
	s := submit(c, slug, opts)
	j, e := c.CancelJob(ctx, s.JobID)
	if e != nil {
		failWith(e, 409, "J_NOT_CANCELABLE")
		j = must(c.WaitForJob(ctx, s.JobID, tooley.PollOptions{}))
		check(j.State == "result" || j.State == "failed", "unexpected claimed-job state")
		spent := int64(0)
		outcome := "release"
		if j.State == "result" {
			spent = s.PriceCredits
			outcome = "settle"
		}
		ledger(c, j.ID, s.PriceCredits, outcome)
		movement(before, balance(c), spent)
		fmt.Println("PASS: claimed-job cancellation refused, terminal ledger verified (queued cancellation not observed)")
		return
	}
	check(j.State == "cancelled", "cancellation response mismatch")
	finish(c, s, "cancelled")
	replay := must(c.SubmitJob(ctx, slug, opts))
	check(replay.Deduplicated && replay.JobID == s.JobID && replay.State == "cancelled", "cancelled replay mismatch")
	same(before, balance(c))
	fmt.Println("PASS: queued cancellation, replay and full release")
}
func run() {
	mode := "all"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	check(len(os.Args) <= 2, "invalid arguments")
	check(mode == "all" || mode == "smoke" || mode == "positive" || mode == "negative" || mode == "edge" || mode == "cancel", "invalid integration mode")
	origin := os.Getenv("TOOLEY_API_URL")
	check(origin != "", "explicit API origin required")
	if strings.EqualFold(strings.TrimSuffix(origin, "/"), tooley.DefaultAPIOrigin) {
		check(os.Getenv("TOOLEY_ALLOW_PRODUCTION") == "1", "production opt-in required")
	}
	a, b, z := os.Getenv("TOOLEY_API_TOKEN"), os.Getenv("TOOLEY_SECONDARY_API_TOKEN"), os.Getenv("TOOLEY_EMPTY_API_TOKEN")
	check(a != "" && b != "" && z != "" && a != b && a != z && b != z, "three dedicated tokens required")
	owner, other, empty := client(a), client(b), client(z)
	defer owner.CloseIdleConnections()
	defer other.CloseIdleConnections()
	defer empty.CloseIdleConnections()
	x, y, w := balance(owner), balance(other), balance(empty)
	check(x.WalletID != y.WalletID && x.WalletID != w.WalletID && y.WalletID != w.WalletID && x.AvailableCredits > 0 && y.AvailableCredits > 0 && w.AvailableCredits == 0, "dedicated wallet preflight failed")
	if mode == "all" || mode == "smoke" {
		smoke(owner)
	}
	if mode == "all" || mode == "positive" {
		positive(owner)
	}
	if mode == "all" || mode == "negative" {
		negative(owner)
	}
	if mode == "all" || mode == "edge" {
		edge(owner, other, empty)
	}
	if mode == "all" || mode == "cancel" {
		cancellation(owner)
	}
	fmt.Println("PASS: selected integration modes")
}
func main() {
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(os.Stderr, "Integration failed; inspect wallet outcomes before any retry.")
			os.Exit(1)
		}
	}()
	run()
}
