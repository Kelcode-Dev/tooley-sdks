package main

import (
	"encoding/json"
	"errors"
	"regexp"

	"github.com/zalando/go-keyring"
)

var errNoCredential = errors.New("no device credential")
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

func (c cli) credentials() (credentialStore, error) {
	if c.storeFactory != nil {
		return c.storeFactory(apiOrigin, c.env("TOOLEY_CREDENTIAL_STORE"))
	}
	switch c.env("TOOLEY_CREDENTIAL_STORE") {
	case "", "keyring":
		return keyringStore{apiOrigin}, nil
	case "file":
		return newFileStore(apiOrigin)
	default:
		return nil, errUnsafeCredential
	}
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
		return credentialRecord{}, errUnsafeCredential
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
