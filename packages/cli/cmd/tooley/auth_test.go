package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type memoryStore struct{ record credentialRecord }

func (s *memoryStore) load() (credentialRecord, error) {
	if s.record.Token == "" {
		return credentialRecord{}, errNoCredential
	}
	return s.record, nil
}

func (s *memoryStore) save(r credentialRecord) error {
	s.record = r
	return nil
}

func (s *memoryStore) remove(r credentialRecord) error {
	if s.record != r {
		return errUnsafeCredential
	}
	s.record = credentialRecord{}
	return nil
}

func TestDeviceLifecycle(t *testing.T) {
	grantSecret := "tfc-" + strings.Repeat("a", 43)
	token := "tfc-" + strings.Repeat("b", 43)
	now := time.Now().UnixMilli()
	expiry := now + 86400000
	claims := 0
	store := &memoryStore{}
	c, out, diag, env := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/device/authorisations":
			if r.Header.Get("Authorization") != "" {
				t.Error("start was not anonymous")
			}
			fmt.Fprintf(w, `{"grant_id":"da-test","device_secret":%q,"user_code":"ABCDEFG2","verification_url":%q,"expires_at_ms":%d,"interval_s":5}`, grantSecret, verificationOrigin+"/manage/devices/verify", now+60000)
		case "/v1/device/authorisations/claim":
			if r.Header.Get("Authorization") != "Bearer "+grantSecret {
				t.Error("incorrect polling credential")
			}
			claims++
			if claims == 1 {
				fmt.Fprint(w, `{"status":"pending","interval_s":5}`)
				return
			}
			fmt.Fprintf(w, `{"status":"approved","credential_id":"dc-test","device_token":%q,"wallet_id":"w-test","scopes":["wallet:balance"],"label":"test","created_at_ms":%d,"expires_at_ms":%d}`, token, now, expiry)
		case "/v1/device":
			if r.Header.Get("Authorization") != "Bearer "+token {
				t.Error("incorrect device credential")
			}
			fmt.Fprintf(w, `{"credential_id":"dc-test","state":"active","expires_at_ms":%d}`, expiry)
		case "/v1/wallet/balance":
			if r.Header.Get("Authorization") != "Bearer "+token {
				t.Error("stored credential not used")
			}
			fmt.Fprint(w, `{"available_credits":42}`)
		case "/v1/device/revoke":
			if r.Header.Get("Authorization") != "Bearer "+token {
				t.Error("incorrect revoke credential")
			}
			fmt.Fprint(w, `{"revoked":true,"credential_id":"dc-test"}`)
		default:
			t.Error("unexpected route")
			w.WriteHeader(404)
		}
	})
	delete(env, "TOOLEY_API_TOKEN")
	c.storeFactory = func(string, string) (credentialStore, error) { return store, nil }
	c.waitPoll = func(context.Context, time.Duration) error { return nil }
	c.openBrowser = func(context.Context, string) error {
		t.Error("headless auth opened browser")
		return nil
	}
	for _, args := range [][]string{{"auth", "--no-browser"}, {"auth", "status"}, {"wallet", "balance"}, {"auth", "logout"}} {
		if code := c.run(context.Background(), args); code != 0 {
			t.Fatalf("command returned %d", code)
		}
	}
	if claims != 2 || store.record.Token != "" || !strings.Contains(diag.String(), "ABCDEFG2") {
		t.Fatal("incomplete device lifecycle")
	}
	for _, secret := range []string{grantSecret, token} {
		if strings.Contains(out.String()+diag.String(), secret) {
			t.Fatal("credential leaked")
		}
	}
	if !strings.Contains(out.String(), `"backend":"keyring"`) {
		t.Fatal("credential backend missing from authentication report")
	}
	if strings.Contains(out.String(), "ABCDEFG2") {
		t.Fatal("user code leaked to stdout")
	}
}

func TestRejectUntrustedVerificationAndAmbiguousClaim(t *testing.T) {
	for _, trusted := range []bool{false, true} {
		t.Run(fmt.Sprint(trusted), func(t *testing.T) {
			calls := 0
			c, _, _, env := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path == "/v1/device/authorisations" {
					url := "https://untrusted.invalid/manage/devices/verify"
					if trusted {
						url = verificationOrigin + "/manage/devices/verify"
					}
					fmt.Fprintf(w, `{"grant_id":"da-test","device_secret":%q,"user_code":"ABCDEFG2","verification_url":%q,"expires_at_ms":%d,"interval_s":5}`, "tfc-"+strings.Repeat("a", 43), url, time.Now().Add(time.Minute).UnixMilli())
					return
				}
				w.WriteHeader(503)
			})
			delete(env, "TOOLEY_API_TOKEN")
			c.waitPoll = func(context.Context, time.Duration) error { return nil }
			c.openBrowser = func(context.Context, string) error {
				t.Error("unexpected browser launch")
				return nil
			}
			if c.run(context.Background(), []string{"auth", "--no-browser"}) == 0 || calls != 1+btoi(trusted) {
				t.Fatal("untrusted origin or ambiguous claim was accepted/retried")
			}
		})
	}
}

func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}

func TestOriginBoundCredential(t *testing.T) {
	r := credentialRecord{Origin: apiOrigin, Token: "tfc-" + strings.Repeat("a", 43), CredentialID: "dc-test", ExpiresAtMS: 1}
	if !r.valid(apiOrigin) || r.valid("https://tooley-api.gizzmoshifu.uk") || trustedVerification(verificationOrigin+"/manage/devices/verify?code=123") {
		t.Fatal("origin validation failed")
	}
}

func TestEnvironmentPrecedenceAndFailedLogout(t *testing.T) {
	token := "tfc-" + strings.Repeat("c", 43)
	store := &memoryStore{credentialRecord{Origin: apiOrigin, Token: token, CredentialID: "dc-test", ExpiresAtMS: time.Now().Add(time.Hour).UnixMilli()}}
	var revokeCalls int
	c, _, _, env := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/wallet/balance":
			if r.Header.Get("Authorization") != "Bearer tfk-private-test" {
				t.Error("environment override not used")
			}
			fmt.Fprint(w, `{"available_credits":42}`)
		case "/v1/device/revoke":
			revokeCalls++
			if r.Header.Get("Authorization") != "Bearer "+token {
				t.Error("incorrect revoke credential")
			}
			w.WriteHeader(401)
			fmt.Fprint(w, `{"code":"W_WALLET_INACTIVE","message":"inactive"}`)
		default:
			t.Error("unexpected route")
			w.WriteHeader(404)
		}
	})
	c.storeFactory = func(string, string) (credentialStore, error) { return store, nil }
	ctx := context.Background()
	if c.run(ctx, []string{"wallet", "balance"}) != 0 || c.run(ctx, []string{"auth", "logout"}) == 0 || revokeCalls != 0 {
		t.Fatal("environment override failed")
	}
	delete(env, "TOOLEY_API_TOKEN")
	if c.run(ctx, []string{"auth", "logout"}) == 0 || revokeCalls != 1 || store.record.Token != token {
		t.Fatal("ambiguous revocation discarded a credential")
	}
	env["TOOLEY_API_URL"] = "https://untrusted.invalid"
	if c.run(ctx, []string{"wallet", "balance"}) == 0 {
		t.Fatal("runtime origin override accepted")
	}
}

func TestRateLimitedClaimRespectsBackoff(t *testing.T) {
	var calls int
	var delays []time.Duration
	c, _, _, env := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/device/authorisations" {
			fmt.Fprintf(w, `{"grant_id":"da-test","device_secret":%q,"user_code":"ABCDEFG2","verification_url":%q,"expires_at_ms":%d,"interval_s":5}`, "tfc-"+strings.Repeat("a", 43), verificationOrigin+"/manage/devices/verify", time.Now().Add(time.Minute).UnixMilli())
			return
		}
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "12")
			w.WriteHeader(429)
			fmt.Fprint(w, `{"code":"R_RATE_LIMIT","message":"slow down"}`)
			return
		}
		fmt.Fprint(w, `{"status":"denied"}`)
	})
	delete(env, "TOOLEY_API_TOKEN")
	c.waitPoll = func(_ context.Context, d time.Duration) error {
		delays = append(delays, d)
		return nil
	}
	if c.run(context.Background(), []string{"auth", "--no-browser"}) == 0 || calls != 2 ||
		len(delays) != 2 || delays[0] != 5*time.Second || delays[1] != 12*time.Second {
		t.Fatal("rate limit or terminal state handling failed")
	}
}
