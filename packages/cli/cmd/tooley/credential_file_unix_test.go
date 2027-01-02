//go:build linux || darwin

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileCredentialStore(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := fileStore{apiOrigin, dir}
	r := credentialRecord{Origin: apiOrigin, Token: "tfc-" + strings.Repeat("a", 43), CredentialID: "dc-test", ExpiresAtMS: 1}
	if _, err := s.load(); !errors.Is(err, errNoCredential) {
		t.Fatal("expected absent credential")
	}
	if err := s.save(r); err != nil {
		t.Fatal(err)
	}
	if got, err := s.load(); err != nil || got != r {
		t.Fatal("credential roundtrip failed")
	}
	path := filepath.Join(dir, "tooley", s.name())
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.load(); err == nil {
		t.Fatal("accepted permissive credential")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.remove(r); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "missing"), path); err != nil {
		t.Fatal(err)
	}
	if err := s.save(r); err == nil {
		t.Fatal("accepted symlink credential")
	}
}

func TestBackendPreferenceFile(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := fileStore{apiOrigin, dir}
	other := fileStore{"https://different.example", dir}
	if got, err := s.loadBackend(); got != "" || err != nil {
		t.Fatal("unexpected initial preference")
	}
	if err := s.saveBackend("file"); err != nil {
		t.Fatal(err)
	}
	reopened := fileStore{apiOrigin, dir}
	if got, err := reopened.loadBackend(); got != "file" || err != nil {
		t.Fatal("preference did not persist")
	}
	if got, err := other.loadBackend(); got != "" || err != nil {
		t.Fatal("preference crossed origins")
	}
	path := filepath.Join(dir, "tooley", s.backendName())
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("preference is not private")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadBackend(); err == nil || s.saveBackend("keyring") == nil {
		t.Fatal("accepted insecure preference")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("unknown"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadBackend(); err == nil || s.saveBackend("keyring") == nil {
		t.Fatal("accepted invalid preference")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "missing"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadBackend(); err == nil || s.saveBackend("keyring") == nil {
		t.Fatal("accepted symlink preference")
	}
}
