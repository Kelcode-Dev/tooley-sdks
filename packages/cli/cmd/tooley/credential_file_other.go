//go:build !linux && !darwin

package main

// Fail closed on platforms where owner-only filesystem ACLs are not verified.
func newFileStore(string) (credentialStore, error) {
	return nil, errUnsafeCredential
}
