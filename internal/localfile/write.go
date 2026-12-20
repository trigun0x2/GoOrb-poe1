// Package localfile writes GoOrb's user data without exposing partial files.
package localfile

import (
	"os"
	"path/filepath"
)

func Replace(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "goorb-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
