//go:build linux || darwin

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

type fileStore struct {
	origin    string
	configDir string
}

func newFileStore(origin string) (credentialStore, error) {
	dir, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(dir) {
		return nil, errUnsafeCredential
	}
	return fileStore{origin, dir}, nil
}

// Walk each component without following symlinks, then bind every operation
// to the verified directory descriptor rather than reopening a pathname.
func (s fileStore) directory() (int, error) {
	if !filepath.IsAbs(s.configDir) || !validOrigin(s.origin) {
		return -1, errUnsafeCredential
	}
	fd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, errUnsafeCredential
	}
	for _, component := range strings.Split(strings.TrimPrefix(filepath.Join(s.configDir, "tooley"), "/"), "/") {
		next, err := unix.Openat(fd, component, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if errors.Is(err, unix.ENOENT) {
			if err = unix.Mkdirat(fd, component, 0700); err == nil || errors.Is(err, unix.EEXIST) {
				next, err = unix.Openat(fd, component, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			}
		}
		_ = unix.Close(fd)
		if err != nil {
			return -1, errUnsafeCredential
		}
		fd = next
	}
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Uid != uint32(os.Geteuid()) || st.Mode&07777 != 0700 {
		_ = unix.Close(fd)
		return -1, errUnsafeCredential
	}
	return fd, nil
}

func (s fileStore) name() string {
	hash := sha256.Sum256([]byte(s.origin))
	return hex.EncodeToString(hash[:]) + ".json"
}

func (s fileStore) read(fd int) (credentialRecord, error) {
	f, err := unix.Openat(fd, s.name(), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return credentialRecord{}, errNoCredential
	}
	if err != nil {
		return credentialRecord{}, errUnsafeCredential
	}
	file := os.NewFile(uintptr(f), "credential")
	defer file.Close()
	var st unix.Stat_t
	if unix.Fstat(f, &st) != nil || st.Uid != uint32(os.Geteuid()) ||
		st.Mode&unix.S_IFMT != unix.S_IFREG || st.Mode&07777 != 0600 || st.Nlink != 1 || st.Size > 4096 {
		return credentialRecord{}, errUnsafeCredential
	}
	data, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil {
		return credentialRecord{}, errUnsafeCredential
	}
	return decodeCredential(s.origin, data)
}

func (s fileStore) load() (credentialRecord, error) {
	fd, err := s.directory()
	if err != nil {
		return credentialRecord{}, err
	}
	defer unix.Close(fd)
	return s.read(fd)
}

func (s fileStore) save(r credentialRecord) error {
	if !r.valid(s.origin) {
		return errUnsafeCredential
	}
	fd, err := s.directory()
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if _, err := s.read(fd); err != nil && !errors.Is(err, errNoCredential) {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return errUnsafeCredential
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return errUnsafeCredential
	}
	name := ".tmp-" + hex.EncodeToString(random[:])
	f, err := unix.Openat(fd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return errUnsafeCredential
	}
	defer unix.Unlinkat(fd, name, 0)
	file := os.NewFile(uintptr(f), "temporary credential")
	if unix.Fchmod(f, 0600) != nil {
		_ = file.Close()
		return errUnsafeCredential
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil || unix.Renameat(fd, name, fd, s.name()) != nil {
		return errUnsafeCredential
	}
	if err := unix.Fsync(fd); err != nil && !errors.Is(err, unix.EINVAL) {
		return errUnsafeCredential
	}
	actual, err := s.read(fd)
	if err != nil || actual != r {
		return errUnsafeCredential
	}
	return nil
}

func (s fileStore) remove(expected credentialRecord) error {
	fd, err := s.directory()
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	r, err := s.read(fd)
	if err != nil || r != expected || unix.Unlinkat(fd, s.name(), 0) != nil {
		return errUnsafeCredential
	}
	return nil
}
