package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/zalando/go-keyring"
)

var errNoCredential = errors.New("no device credential")
var errKeyringUnavailable = errors.New("OS credential store unavailable")
var errUnsafeCredential = errors.New("unsafe credential storage")
var tokenPattern = regexp.MustCompile("^tfc-[A-Za-z0-9_-]{43}$")
var credentialIDPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")

type credentialRecord struct {
	Origin       string `json:"origin"`
	Token        string `json:"token"`
	CredentialID string `json:"credential_id"`
	ExpiresAtMS  int64  `json:"expires_at_ms"`
}

func (credentialRecord) String() string {
	return "Device credential (secret redacted)"
}

func (r credentialRecord) GoString() string {
	return r.String()
}

func (r credentialRecord) valid(origin string) bool {
	return validOrigin(origin) && r.Origin == origin && tokenPattern.MatchString(r.Token) &&
		credentialIDPattern.MatchString(r.CredentialID) && r.ExpiresAtMS > 0
}

type credentialStore interface {
	load() (credentialRecord, error)
	save(credentialRecord) error
	remove(credentialRecord) error
}

// Preferences contain no credential material, are bound to an API origin,
// and are protected by the same filesystem checks as file credentials.
type backendPreference interface {
	loadBackend() (string, error)
	saveBackend(string) error
}

func (c cli) preference() (backendPreference, error) {
	if c.preferenceFactory != nil {
		return c.preferenceFactory(apiOrigin)
	}
	return newBackendPreference(apiOrigin)
}

func (c cli) store(backend string) (credentialStore, error) {
	if backend != "keyring" && backend != "file" {
		return nil, errUnsafeCredential
	}
	if c.storeFactory != nil {
		return c.storeFactory(apiOrigin, backend)
	}
	if backend == "keyring" {
		return keyringStore{apiOrigin}, nil
	}
	return newFileStore(apiOrigin)
}

// Normal commands never probe a different backend or ask for consent.
func (c cli) credentials() (credentialStore, string, error) {
	backend := c.env("TOOLEY_CREDENTIAL_STORE")
	if backend == "" {
		preference, err := c.preference()
		if err != nil {
			return nil, "", err
		}
		backend, err = preference.loadBackend()
		if err != nil {
			return nil, "", err
		}
		if backend == "" {
			backend = "keyring"
		}
	}
	store, err := c.store(backend)
	return store, backend, err
}

// Only authorisation can establish or change the persistent selection.
// A configured backend must not be replaced while a credential exists in it
// or its state cannot be established. Explicit overrides for other commands
// are per-invocation and never modify the preference.
func (c cli) authorisationStore() (credentialStore, string, credentialRecord, error) {
	preference, err := c.preference()
	if err != nil {
		return nil, "", credentialRecord{}, err
	}
	selected, err := preference.loadBackend()
	if err != nil {
		return nil, "", credentialRecord{}, err
	}
	backend := c.env("TOOLEY_CREDENTIAL_STORE")
	explicit := backend != ""
	if !explicit {
		backend = selected
	}
	if backend == "" {
		backend = "keyring"
	}
	if selected != "" && selected != backend {
		previous, err := c.store(selected)
		if err != nil {
			return nil, "", credentialRecord{}, err
		}
		if _, err := previous.load(); !errors.Is(err, errNoCredential) {
			return nil, "", credentialRecord{}, errUnsafeCredential
		}
	}
	store, err := c.store(backend)
	if err != nil {
		return nil, "", credentialRecord{}, err
	}
	record, err := store.load()
	if selected == "" && !explicit && backend == "keyring" && errors.Is(err, errKeyringUnavailable) {
		fallback, fallbackErr := c.store("file")
		if fallbackErr != nil {
			return nil, "", credentialRecord{}, fallbackErr
		}
		// Validate storage before asking; corrupted data is not an invitation
		// to overwrite it. An existing legacy file can be adopted by consent.
		record, err = fallback.load()
		if err != nil && !errors.Is(err, errNoCredential) {
			return nil, "", credentialRecord{}, err
		}
		if !c.confirmFileStorage() {
			return nil, "", credentialRecord{}, errUnsafeCredential
		}
		backend, store = "file", fallback
	}
	if err != nil && !errors.Is(err, errNoCredential) {
		return nil, "", credentialRecord{}, err
	}
	if err == nil && !record.valid(apiOrigin) {
		return nil, "", credentialRecord{}, errUnsafeCredential
	}
	if selected != backend {
		// Persist before requesting a remote grant so a successful claim is
		// never hidden by a failed preference write. Consent survives logout.
		if saveErr := preference.saveBackend(backend); saveErr != nil {
			return nil, "", credentialRecord{}, saveErr
		}
	}
	return store, backend, record, err
}

func (c cli) confirmFileStorage() bool {
	interactive := c.interactive
	if interactive == nil {
		interactive = func() bool {
			f, ok := c.in.(*os.File)
			if !ok {
				return false
			}
			info, err := f.Stat()
			return err == nil && info.Mode()&os.ModeCharDevice != 0
		}
	}
	if !interactive() {
		return false
	}
	fmt.Fprint(c.errOut, "OS credential storage is unavailable. An existing keyring credential may be inaccessible. Store the device credential in a private, unencrypted local file instead? [y/N] ")
	answer, err := bufio.NewReader(io.LimitReader(c.in, 16)).ReadString('\n')
	return err == nil && (strings.EqualFold(strings.TrimSpace(answer), "y") || strings.EqualFold(strings.TrimSpace(answer), "yes"))
}

const keyringService = "tooley-cli"

type keyringStore struct{ origin string }

func decodeCredential(origin string, data []byte) (credentialRecord, error) {
	var r credentialRecord
	if len(data) > 4096 || json.Unmarshal(data, &r) != nil || !r.valid(origin) {
		return credentialRecord{}, errUnsafeCredential
	}
	return r, nil
}

func (s keyringStore) load() (credentialRecord, error) {
	value, err := keyring.Get(keyringService, s.origin)
	if errors.Is(err, keyring.ErrNotFound) {
		return credentialRecord{}, errNoCredential
	}
	if err != nil {
		return credentialRecord{}, errKeyringUnavailable
	}
	return decodeCredential(s.origin, []byte(value))
}

func (s keyringStore) save(r credentialRecord) error {
	if !r.valid(s.origin) {
		return errUnsafeCredential
	}
	value, err := json.Marshal(r)
	if err != nil {
		return errUnsafeCredential
	}
	if keyring.Set(keyringService, s.origin, string(value)) != nil {
		return errUnsafeCredential
	}
	actual, err := s.load()
	if err != nil || actual != r {
		return errUnsafeCredential
	}
	return nil
}

func (s keyringStore) remove(expected credentialRecord) error {
	r, err := s.load()
	if err == nil && r == expected {
		if keyring.Delete(keyringService, s.origin) == nil {
			return nil
		}
	}
	return errUnsafeCredential
}
