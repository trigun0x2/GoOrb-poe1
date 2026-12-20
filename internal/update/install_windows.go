package update

import (
	"crypto/sha256"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Windows permits renaming a running image on the same volume. Keep the
// original process alive until its replacement has actually initialized.
func (r Release) Install(data []byte) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return r.install(exe, data)
}

func (r Release) install(exe string, data []byte) error {
	if !r.valid(data) {
		return errors.New("invalid update data")
	}
	backup := exe + ".goorb-previous"
	if st, err := os.Lstat(backup); err == nil {
		info, err := buildinfo.ReadFile(backup)
		if !st.Mode().IsRegular() || err != nil || info.Path != "github.com/ward-sentry/GoOrb" {
			return errors.New("backup path already occupied")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(exe), ".goorb-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	if err = os.Rename(exe, backup); err != nil {
		return err
	}
	if err = os.Rename(tmp, exe); err == nil {
		err = r.launch(exe)
	}
	if err != nil {
		if restore := os.Rename(backup, exe); restore != nil {
			return fmt.Errorf("%w; could not restore %s: %v", err, backup, restore)
		}
	}
	return err
}

func (r Release) launch(exe string) error {
	// Verify the installed file and prevent writes or renames through launch.
	path, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	locked := os.NewFile(uintptr(handle), exe)
	defer func() { _ = locked.Close() }()
	hash := sha256.New()
	if _, err = io.Copy(hash, locked); err != nil {
		return err
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != r.digest {
		return errors.New("staged file SHA-256 mismatch")
	}
	cmd := exec.Command(exe, "-updated")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	ready := make(chan bool, 1)
	go func() {
		buf := make([]byte, len(r.Version)+1)
		_, err := io.ReadFull(out, buf)
		ready <- err == nil && string(buf) == r.Version+"\n"
	}()
	select {
	case ok := <-ready:
		if ok {
			_ = cmd.Process.Release()
			return nil
		}
	case <-time.After(15 * time.Second):
	}
	// Only the new child may be stopped. Never leave two input hooks active.
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return errors.New("updated GoOrb did not signal readiness")
}
