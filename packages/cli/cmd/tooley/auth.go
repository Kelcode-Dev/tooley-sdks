package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	tooley "github.com/Kelcode-Dev/tooley-sdks/packages/go"
)

// Only the linker may select a different environment. No runtime origin
// configuration is accepted by the CLI.
var apiOrigin = tooley.DefaultAPIOrigin
var verificationOrigin = "https://tooley.work"

func validOrigin(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" &&
		u.User == nil && u.Opaque == "" && u.Path == "" && u.RawPath == "" &&
		u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" &&
		origin == "https://"+u.Host && !strings.ContainsAny(origin, "\\?#\r\n\t ")
}

func trustedVerification(raw string) bool {
	return validOrigin(verificationOrigin) && raw == verificationOrigin+"/manage/devices/verify"
}

func (c cli) environmentToken() (string, int) {
	token := c.env("TOOLEY_API_TOKEN")
	if token != "" && apiOrigin != tooley.DefaultAPIOrigin &&
		c.env("TOOLEY_API_TOKEN_ORIGIN") != apiOrigin {
		return "", c.badUsage("Development builds require TOOLEY_API_TOKEN_ORIGIN to match the compiled API origin before using an environment token.")
	}
	return token, 0
}

type deviceAPI interface {
	StartDeviceAuthorisation(context.Context, tooley.DeviceAuthorisationStartRequest) (tooley.DeviceAuthorisationStarted, error)
	ClaimDeviceAuthorisation(context.Context, string) (tooley.DeviceAuthorisationClaim, error)
	GetDeviceCredentialStatus(context.Context) (tooley.DeviceCredentialStatus, error)
	RevokeDeviceCredential(context.Context) (tooley.DeviceCredentialRevoke, error)
}

func (c cli) deviceClient(token string) (deviceAPI, int) {
	client, code := c.clientWithToken(token)
	if code != 0 {
		return nil, code
	}
	device, ok := client.(deviceAPI)
	if !ok {
		return nil, c.badUsage("Device authorisation is unavailable in this build.")
	}
	return device, 0
}

func (c cli) authStorageError() int {
	c.diagnostic("Credential storage is unavailable or unsafe. Check the selected store. For first-time non-interactive authorisation, explicitly set TOOLEY_CREDENTIAL_STORE=file on supported systems.")
	return 1
}

func (c cli) auth(ctx context.Context, args []string) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprint(c.out, usage)
		return 0
	}
	if _, code := c.config(""); code != 0 {
		return code
	}
	if len(args) > 0 && (args[0] == "status" || args[0] == "logout") {
		if len(args) != 1 {
			return c.badUsage("Unexpected authentication arguments.")
		}
		return c.authInspect(ctx, args[0] == "logout")
	}
	f := flags()
	headless := f.Bool("no-browser", false, "")
	label := f.String("label", "", "")
	replace := f.Bool("replace", false, "")
	if !parse(f, args) || len([]rune(*label)) > 200 {
		return c.badUsage("Invalid authentication arguments.")
	}
	if c.env("TOOLEY_API_TOKEN") != "" {
		return c.badUsage("Unset TOOLEY_API_TOKEN before authorising a device.")
	}
	store, backend, old, err := c.authorisationStore()
	if err == nil {
		if !old.valid(apiOrigin) {
			return c.authStorageError()
		}
		if !*replace {
			if old.ExpiresAtMS <= time.Now().UnixMilli() {
				return c.badUsage("The stored device credential has expired. Run tooley auth --replace.")
			}
			c.diagnostic("Existing device credential found. No new authorisation requested; checking its status.")
			return c.authInspect(ctx, false)
		}
		c.diagnostic("Replacing a local credential does not revoke it remotely. Revoke the previous device in Manage Credits.")
	} else if !errors.Is(err, errNoCredential) {
		return c.authStorageError()
	}
	client, code := c.deviceClient("")
	if code != 0 {
		return code
	}
	grant, err := client.StartDeviceAuthorisation(ctx, tooley.DeviceAuthorisationStartRequest{Label: label})
	if err != nil {
		return c.failed(ctx, err, "Could not start device authorisation")
	}
	if !trustedVerification(grant.VerificationURL) || !userCodePattern.MatchString(grant.UserCode) ||
		grant.IntervalS < 1 || grant.IntervalS > 600 || grant.ExpiresAtMS <= time.Now().UnixMilli() {
		c.diagnostic("Invalid or untrusted device authorisation response. No browser was opened.")
		return 1
	}
	fmt.Fprintf(c.errOut, "Open %s and enter code %s. Approve only the request you started.\n", grant.VerificationURL, grant.UserCode)
	if !*headless {
		open := c.openBrowser
		if open == nil {
			open = launchBrowser
		}
		if open(ctx, grant.VerificationURL) != nil {
			c.diagnostic("Could not open the browser. Open the trusted URL above manually.")
		}
	}
	deadline := time.UnixMilli(grant.ExpiresAtMS)
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	interval := time.Duration(grant.IntervalS) * time.Second
	wait := c.waitPoll
	if wait == nil {
		wait = waitForPoll
	}
	for {
		if interval >= time.Until(deadline) || wait(ctx, interval) != nil || ctx.Err() != nil {
			c.diagnostic("Authorisation expired or was interrupted. This does not revoke an issued device; check Manage Credits.")
			return 1
		}
		claim, err := client.ClaimDeviceAuthorisation(ctx, grant.DeviceSecret)
		if err != nil {
			var apiErr *tooley.Error
			if errors.As(err, &apiErr) && apiErr.Status == 429 && apiErr.Code == "R_RATE_LIMIT" {
				interval = max(interval+5*time.Second, apiErr.RetryAfter)
				continue
			}
			c.diagnostic("Claim outcome could not be confirmed. Do not retry the claim; inspect or revoke the device in Manage Credits before starting again.")
			return 1
		}
		if claim.Approved != nil {
			v := claim.Approved
			record := credentialRecord{Origin: apiOrigin, Token: v.DeviceToken, CredentialID: v.CredentialID, ExpiresAtMS: v.ExpiresAtMS}
			if !record.valid(apiOrigin) || record.ExpiresAtMS <= time.Now().UnixMilli() || store.save(record) != nil {
				c.diagnostic("A device may have been issued but could not be stored. Revoke it in Manage Credits before starting again.")
				return 1
			}
			return c.emit(storedAuthReport(backend, "active", record))
		}
		if claim.State == nil || claim.State.Status != "pending" {
			c.diagnostic("Authorisation ended without a credential. Inspect Manage Credits before starting again.")
			return 1
		}
		if claim.State.IntervalS == nil || *claim.State.IntervalS < 1 || *claim.State.IntervalS > 600 {
			c.diagnostic("Invalid polling interval. Check Manage Credits before starting again.")
			return 1
		}
		interval = max(interval, time.Duration(*claim.State.IntervalS)*time.Second)
	}
}

var userCodePattern = regexp.MustCompile("^[A-Z2-7]{8}$")

func waitForPoll(ctx context.Context, delay time.Duration) error {
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func launchBrowser(ctx context.Context, target string) error {
	if !trustedVerification(target) {
		return errors.New("untrusted verification origin")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "/usr/bin/open", target)
	case "windows":
		cmd = exec.CommandContext(ctx, "rundll32.exe", "url.dll,FileProtocolHandler", target)
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", target)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

type authReport struct {
	Source      string `json:"source"`
	Backend     string `json:"backend,omitempty"`
	State       string `json:"state"`
	ExpiresAtMS int64  `json:"expires_at_ms,omitempty"`
	ExpiresAt   string `json:"expires_at,omitempty"`
}

func storedAuthReport(backend, state string, record credentialRecord) authReport {
	return authReport{
		Source:      "stored",
		Backend:     backend,
		State:       state,
		ExpiresAtMS: record.ExpiresAtMS,
		ExpiresAt:   time.UnixMilli(record.ExpiresAtMS).UTC().Format(time.RFC3339Nano),
	}
}

func (c cli) authInspect(ctx context.Context, logout bool) int {
	if c.env("TOOLEY_API_TOKEN") != "" {
		if logout {
			return c.badUsage("Environment override is active; unset TOOLEY_API_TOKEN first. No token was revoked.")
		}
		return c.emit(authReport{Source: "environment", State: "unverified"})
	}
	store, backend, err := c.credentials()
	if err != nil {
		return c.authStorageError()
	}
	record, err := store.load()
	if errors.Is(err, errNoCredential) {
		return c.emit(authReport{Source: "none", Backend: backend, State: "unauthenticated"})
	}
	if err != nil || !record.valid(apiOrigin) {
		return c.authStorageError()
	}
	report := storedAuthReport(backend, "unverified", record)
	if !logout && record.ExpiresAtMS <= time.Now().UnixMilli() {
		report.State = "expired"
		return c.emit(report)
	}
	client, code := c.deviceClient(record.Token)
	if code != 0 {
		return code
	}
	if !logout {
		status, err := client.GetDeviceCredentialStatus(ctx)
		if err == nil && status.CredentialID == record.CredentialID && status.State == "active" && status.ExpiresAtMS == record.ExpiresAtMS {
			report.State = "active"
			return c.emit(report)
		}
		c.diagnostic("Credential validity could not be confirmed. The stored credential has been retained.")
		c.rateLimitDiagnostic(err)
		_ = c.emit(report)
		return 1
	}
	revoked, err := client.RevokeDeviceCredential(ctx)
	var apiErr *tooley.Error
	// A generic wallet 401 is deliberately NOT definitive: a disabled
	// deployment may later accept the same unexpired credential again.
	invalid := errors.As(err, &apiErr) && apiErr.Status == 401 && apiErr.Code == "J_CREDENTIAL_INVALID"
	if !invalid && (err != nil || !revoked.Revoked || revoked.CredentialID != record.CredentialID) {
		c.diagnostic("Remote revocation could not be confirmed. Your credential has been retained; retry or revoke it in Manage Credits.")
		c.rateLimitDiagnostic(err)
		return 1
	}
	if err := store.remove(record); err != nil {
		c.diagnostic("Remote credential is inactive, but local removal failed. Check credential storage.")
		return 1
	}
	return c.emit(authReport{Source: "none", Backend: backend, State: "unauthenticated"})
}
