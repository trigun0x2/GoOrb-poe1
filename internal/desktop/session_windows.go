package desktop

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/localfile"
	"github.com/ward-sentry/GoOrb/internal/market"
	"golang.org/x/sys/windows"
)

// Only the same Windows account can decrypt the result.
func protect(data []byte, decrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("no data")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if decrypt {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) }()
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

func (a *application) sessionPath() string {
	return filepath.Join(a.configDir, "session.dat")
}

func (a *application) loadSession() {
	a.hasSession = false
	if a.demo || a.configDir == "" || a.offerClient == nil {
		return
	}
	data, err := os.ReadFile(a.sessionPath())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil {
		data, err = protect(data, true)
	}
	id, ok := market.ParseSession(string(data))
	if err != nil || !ok {
		slog.Warn("saved trade session unreadable")
		return
	}
	a.offerClient.SetSession(id)
	a.hasSession = true
}

func (a *application) saveSession(id string) error {
	data, err := protect([]byte(id), false)
	if err == nil {
		err = localfile.Replace(a.sessionPath(), data)
	}
	if err != nil {
		return err
	}
	if a.offerClient != nil {
		a.offerClient.SetSession(id)
	}
	a.hasSession = true
	a.restartSearch()
	return nil
}

// Stop using the session even if its file cannot be deleted.
func (a *application) forgetSession() error {
	if a.offerClient != nil {
		a.offerClient.SetSession("")
	}
	a.hasSession = false
	a.restartSearch()
	if err := os.Remove(a.sessionPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
