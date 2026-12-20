package main

import (
	"fmt"
	"log/slog"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/update"
	"github.com/ward-sentry/GoOrb/internal/version"
	"golang.org/x/sys/windows"
)

const (
	wmUpdate    = 0x8006
	timerUpdate = 4
	idYes       = 6 // Win32 IDYES
)

type updateState struct {
	available update.Release
	busy      string
	result    chan updateResult
}

type updateResult struct {
	release update.Release
	data    []byte
	manual  bool
	err     error
}

func (a *application) checkUpdate(manual bool) {
	if a.demo || a.marketContext == nil || a.updates.busy != "" {
		return
	}
	a.updates.busy = a.language().Text("Checking for updates…", "Проверяем обновления…")
	a.requestUpdate(updateResult{manual: manual})
}

func (a *application) requestUpdate(r updateResult) {
	ctx, h := a.marketContext, a.hwnd
	ch := make(chan updateResult, 1)
	a.updates.result = ch
	go func() {
		if r.release.Version == "" {
			r.release, r.err = update.Check(ctx)
		} else {
			r.data, r.err = r.release.Download(ctx)
		}
		if ctx.Err() == nil {
			ch <- r
			postMessage.Call(h, wmUpdate, 0, 0)
		}
	}()
}

func (a *application) offerUpdate() {
	u := &a.updates
	if a.demo || u.busy != "" || u.available.Version == "" {
		return
	}
	tr := a.language().Text
	u.busy = tr("Update available", "Доступно обновление")
	message := fmt.Sprintf(tr(
		"GoOrb %s → %s\n\nDownload GoOrb.exe from GitHub and restart GoOrb now? Your settings will be kept.",
		"GoOrb %s → %s\n\nСкачать GoOrb.exe с GitHub и перезапустить GoOrb? Настройки сохранятся.",
	), version.Number, u.available.Version)
	answer, _ := windows.MessageBox(0, wide(message), wide(u.busy), windows.MB_YESNO|windows.MB_ICONQUESTION|windows.MB_DEFBUTTON2)
	if answer != idYes {
		u.busy = ""
		return
	}
	u.busy = tr("Downloading GoOrb ", "Скачиваем GoOrb ") + u.available.Version + "…"
	a.requestUpdate(updateResult{release: u.available, manual: true})
}

func (a *application) receiveUpdate() {
	u := &a.updates
	var r updateResult
	select {
	case r = <-u.result:
	default:
		return
	}
	u.result, u.busy = nil, ""
	tr := a.language().Text
	if r.err == nil && r.data != nil {
		// Release the price and chat shortcuts before the new process starts.
		a.cancelCopy()
		a.hide()
		a.unbind()
		r.err = r.release.Install(r.data)
		if r.err == nil {
			postQuit.Call(0)
			return
		}
		a.focusChanged()
	}
	if r.err != nil {
		slog.Warn("update failed", "error", r.err)
		if !r.manual {
			return
		}
		u.available = update.Release{}
		msg := tr("Could not check for updates. Open GitHub Releases?", "Не удалось проверить обновления. Открыть страницу релизов GitHub?")
		if r.release.Version != "" {
			msg = tr("Could not install the update. GoOrb is still running. Open GitHub Releases?", "Установить обновление не удалось. GoOrb продолжает работать. Открыть страницу релизов GitHub?")
		}
		answer, _ := windows.MessageBox(0, wide(msg), wide("GoOrb"), windows.MB_YESNO|windows.MB_ICONWARNING)
		if answer == idYes {
			_ = windows.ShellExecute(0, wide("open"), wide(update.LatestURL), nil, nil, 1)
		}
		return
	}
	changed := u.available.Version != r.release.Version
	u.available = r.release
	if r.release.Version == "" {
		if r.manual {
			windows.MessageBox(0, wide(tr("No newer release available.", "Новых версий нет.")), wide("GoOrb "+version.Number), windows.MB_ICONINFORMATION)
		}
	} else if r.manual {
		a.offerUpdate()
	} else if changed {
		// A tray balloon never steals focus from the game. The menu also
		// exposes the offer if Windows suppresses notifications.
		n := a.tray
		n.flags, n.infoFlags = 0x10, 1 // NIF_INFO, NIIF_INFO
		copy(n.title[:], windows.StringToUTF16(tr("Update available · GoOrb ", "Доступно обновление · GoOrb ")+r.release.Version))
		copy(n.info[:], windows.StringToUTF16(tr("Click to review the update before downloading.", "Нажмите, чтобы перейти к подтверждению загрузки.")))
		trayIcon.Call(1, uintptr(unsafe.Pointer(&n)))
	}
}
