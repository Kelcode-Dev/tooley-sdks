package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type memoryPreference struct {
	backend string
	fault   error
}

func (p *memoryPreference) loadBackend() (string, error) { return p.backend, nil }

func (p *memoryPreference) saveBackend(backend string) error {
	if p.fault != nil {
		return p.fault
	}
	p.backend = backend
	return nil
}

type failingStore struct {
	memoryStore
	fault error
}

func (s *failingStore) load() (credentialRecord, error) {
	return credentialRecord{}, s.fault
}

func TestBackendSelection(t *testing.T) {
	for _, tc := range []struct {
		name, selected, override, answer, want   string
		keyringFault, fileFault, preferenceFault error
		interactive, wantError, wantPrompt       bool
	}{
		{name: "default keyring", keyringFault: errNoCredential, want: "keyring"},
		{name: "consented fallback", keyringFault: errKeyringUnavailable, answer: "yes\n", interactive: true, want: "file", wantPrompt: true},
		{name: "declined", keyringFault: errKeyringUnavailable, answer: "n\n", interactive: true, wantError: true, wantPrompt: true},
		{name: "default no", keyringFault: errKeyringUnavailable, answer: "\n", interactive: true, wantError: true, wantPrompt: true},
		{name: "piped yes is not consent", keyringFault: errKeyringUnavailable, answer: "yes\n", wantError: true},
		{name: "EOF is not consent", keyringFault: errKeyringUnavailable, answer: "yes", interactive: true, wantError: true, wantPrompt: true},
		{name: "explicit file", override: "file", keyringFault: errKeyringUnavailable, want: "file"},
		{name: "explicit keyring no fallback", override: "keyring", keyringFault: errKeyringUnavailable, interactive: true, answer: "y\n", wantError: true},
		{name: "selected keyring no downgrade", selected: "keyring", keyringFault: errKeyringUnavailable, interactive: true, answer: "y\n", wantError: true, want: "keyring"},
		{name: "selected file no prompt", selected: "file", keyringFault: errKeyringUnavailable, want: "file"},
		{name: "unsafe keyring record", keyringFault: errUnsafeCredential, interactive: true, answer: "y\n", wantError: true},
		{name: "unsafe fallback", keyringFault: errKeyringUnavailable, fileFault: errUnsafeCredential, interactive: true, answer: "y\n", wantError: true},
		{name: "preference write fails", keyringFault: errKeyringUnavailable, answer: "y\n", interactive: true, preferenceFault: errUnsafeCredential, wantError: true, wantPrompt: true},
		{name: "unknown override", override: "unknown", wantError: true},
		{name: "explicit switch from empty store", selected: "keyring", override: "file", keyringFault: errNoCredential, want: "file"},
		{name: "cannot switch unavailable store", selected: "keyring", override: "file", keyringFault: errKeyringUnavailable, want: "keyring", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &memoryPreference{backend: tc.selected, fault: tc.preferenceFault}
			var diag bytes.Buffer
			c := cli{in: strings.NewReader(tc.answer), errOut: &diag}
			c.env = func(string) string { return tc.override }
			c.interactive = func() bool { return tc.interactive }
			c.preferenceFactory = func(string) (backendPreference, error) { return p, nil }
			c.storeFactory = func(_, backend string) (credentialStore, error) {
				if backend == "keyring" {
					return &failingStore{fault: tc.keyringFault}, nil
				}
				if tc.fileFault != nil {
					return nil, tc.fileFault
				}
				return &memoryStore{}, nil
			}
			_, backend, _, err := c.authorisationStore()
			if tc.wantError != (err != nil && !errors.Is(err, errNoCredential)) {
				t.Fatalf("unexpected selection result: %v", err)
			}
			if p.backend != tc.want || (!tc.wantError && backend != tc.want) {
				t.Fatalf("unexpected persistent selection: %q / %q", p.backend, backend)
			}
			if strings.Contains(diag.String(), "[y/N]") != tc.wantPrompt {
				t.Fatal("unexpected consent prompt")
			}
		})
	}
}

func TestCredentialSelectionAcrossInvocations(t *testing.T) {
	p := &memoryPreference{}
	keyring := &failingStore{fault: errKeyringUnavailable}
	file := &memoryStore{}
	calls := 0
	c, out, diag, env := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer "+file.record.Token {
			t.Error("wrong credential")
		}
		switch r.URL.Path {
		case "/v1/wallet/balance":
			_, _ = w.Write([]byte(`{"available_credits":42}`))
		case "/v1/device":
			fmt.Fprintf(w, `{"credential_id":"dc-test","state":"active","expires_at_ms":%d}`, file.record.ExpiresAtMS)
		case "/v1/device/revoke":
			_, _ = w.Write([]byte(`{"revoked":true,"credential_id":"dc-test"}`))
		default:
			t.Error("unexpected route")
			w.WriteHeader(http.StatusNotFound)
		}
	})
	delete(env, "TOOLEY_API_TOKEN")
	c.preferenceFactory = func(string) (backendPreference, error) { return p, nil }
	c.storeFactory = func(_, backend string) (credentialStore, error) {
		if backend == "keyring" {
			return keyring, nil
		}
		return file, nil
	}
	c.interactive = func() bool { return true }
	c.in = strings.NewReader("yes\n")
	store, backend, _, err := c.authorisationStore()
	if !errors.Is(err, errNoCredential) || backend != "file" {
		t.Fatal("first-use file selection failed")
	}
	record := credentialRecord{Origin: apiOrigin, Token: "tfc-" + strings.Repeat("a", 43), CredentialID: "dc-test", ExpiresAtMS: time.Now().Add(time.Hour).UnixMilli()}
	if err := store.save(record); err != nil {
		t.Fatal(err)
	}
	// A fresh CLI value with no terminal, no consent and no environment override.
	next := c
	next.in = strings.NewReader("")
	next.interactive = func() bool { return false }
	diag.Reset()
	if code := next.run(context.Background(), []string{"wallet", "balance"}); code != 0 || calls != 1 {
		t.Fatal("persisted backend was not used")
	}
	env["TOOLEY_CREDENTIAL_STORE"] = "keyring"
	if code := next.run(context.Background(), []string{"wallet", "balance"}); code == 0 || calls != 1 || p.backend != "file" {
		t.Fatal("explicit override unexpectedly fell back or modified preference")
	}
	delete(env, "TOOLEY_CREDENTIAL_STORE")
	if _, _, _, err := next.authorisationStore(); err != nil || p.backend != "file" {
		t.Fatal("selected file required repeat consent")
	}
	env["TOOLEY_CREDENTIAL_STORE"] = "keyring"
	if _, _, _, err := next.authorisationStore(); err == nil || p.backend != "file" {
		t.Fatal("authorisation switched away from existing credential")
	}
	delete(env, "TOOLEY_CREDENTIAL_STORE")
	if code := next.run(context.Background(), []string{"auth", "status"}); code != 0 || !strings.Contains(out.String(), `"backend":"file"`) {
		t.Fatal("status failed to identify the persisted backend")
	}
	if code := next.run(context.Background(), []string{"auth", "logout"}); code != 0 || file.record.Token != "" || p.backend != "file" {
		t.Fatal("logout did not preserve preference and remove credential")
	}
	if strings.Contains(out.String()+diag.String(), record.Token) {
		t.Fatal("credential leaked")
	}
}

func TestRefusedFallbackDoesNotStartAuthorisation(t *testing.T) {
	p := &memoryPreference{}
	c, _, _, env := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("request made without storage consent")
		w.WriteHeader(http.StatusInternalServerError)
	})
	delete(env, "TOOLEY_API_TOKEN")
	c.preferenceFactory = func(string) (backendPreference, error) { return p, nil }
	c.storeFactory = func(_, backend string) (credentialStore, error) {
		if backend == "keyring" {
			return &failingStore{fault: errKeyringUnavailable}, nil
		}
		return &memoryStore{}, nil
	}
	c.in = strings.NewReader("yes\n")
	if code := c.run(context.Background(), []string{"auth", "--no-browser"}); code == 0 || p.backend != "" {
		t.Fatal("noninteractive input established a backend")
	}
}
