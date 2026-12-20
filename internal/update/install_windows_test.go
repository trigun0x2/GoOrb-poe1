package update

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The replacement is a copy of the test executable with the same startup
// handshake as GoOrb, without a tray icon, network access or input hooks.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "-updated" {
		fmt.Println("2.0.0")
		return
	}
	os.Exit(m.Run())
}

func TestInstall(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	r := Release{Version: "2.0.0", size: int64(len(data)), digest: fmt.Sprintf("%x", sha256.Sum256(data))}
	original := []byte("original")
	for _, test := range []string{"success", "wrong version", "bad hash", "occupied backup"} {
		t.Run(test, func(t *testing.T) {
			dir := t.TempDir()
			exe := filepath.Join(dir, "GoOrb.exe")
			backup := exe + ".goorb-previous"
			if err := os.WriteFile(exe, original, 0600); err != nil {
				t.Fatal(err)
			}
			candidate := r
			switch test {
			case "wrong version":
				candidate.Version = "2.0.1"
			case "bad hash":
				candidate.digest = "bad"
			case "occupied backup":
				if err := os.WriteFile(backup, []byte("existing"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := candidate.install(exe, data)
			if (err == nil) != (test == "success") {
				t.Fatalf("install: %v", err)
			}
			check := func(path string, want []byte) {
				got, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("unexpected %s after installation: %v", path, err)
				}
			}
			if test == "success" {
				check(exe, data)
				check(backup, original)
			} else {
				check(exe, original)
				if test == "occupied backup" {
					check(backup, []byte("existing"))
				}
			}
			if files, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(files) != 0 {
				t.Error(files)
			}
		})
	}
}
