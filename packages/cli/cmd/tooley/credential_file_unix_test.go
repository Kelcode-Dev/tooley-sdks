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
