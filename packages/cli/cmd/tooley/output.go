package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

func checkDestination(path string) error {
	if path == "" || path == "-" {
		return errors.New("explicit output file required")
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("destination exists or is inaccessible")
	}
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil || !parent.IsDir() {
		return errors.New("destination directory is unavailable")
	}
	return nil
}

// Download to a private temporary file in the same directory. Link it into
// place only after a complete transfer; Link fails if the destination exists,
// unlike Rename on Unix. Never derive a path from server-supplied metadata.
func saveOutput(ctx context.Context, client api, job string, index int64, path string) error {
	if err := checkDestination(path); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tooley-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	d, err := client.DownloadOutput(ctx, job, index)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(tmp, d.Body)
	closeErr := d.Body.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if d.ContentLength >= 0 && d.ContentLength != n {
		return errors.New("incomplete output")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// No fallback to a potentially destructive rename or partial destination.
	return os.Link(tmp.Name(), path)
}
