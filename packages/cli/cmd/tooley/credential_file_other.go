//go:build !linux && !darwin

package main

// Fail closed on platforms where owner-only filesystem ACLs are not verified.
func newFileStore(string) (credentialStore, error) {
	return nil, errUnsafeCredential
}

// On platforms without verified owner-only file storage the sole supported
// backend is the OS keyring, so no mutable preference is necessary.
type keyringPreference struct{}

func newBackendPreference(string) (backendPreference, error) {
	return keyringPreference{}, nil
}

func (keyringPreference) loadBackend() (string, error) { return "keyring", nil }

func (keyringPreference) saveBackend(backend string) error {
	if backend != "keyring" {
		return errUnsafeCredential
	}
	return nil
}
