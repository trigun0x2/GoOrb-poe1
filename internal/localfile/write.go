// Package localfile writes GoOrb's user data without exposing partial files.
package localfile

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func Replace(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "goorb-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func WriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return Replace(path, data)
}
