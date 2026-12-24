package desktop

import (
	"log/slog"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"golang.org/x/sys/windows"
)

type clientState uint8

const (
	clientWaiting clientState = iota
	clientUnconfirmed
	clientDenied
	clientElevated
	clientRecognized
	clientHookFailed
	clientReady
	clientReceived
	clientBlocked
)

type clientCheck struct {
	exe   string
	state clientState
}

func (c clientCheck) label(lang item.Language) string {
	tr := lang.Text
	var status string
	switch c.state {
	case clientUnconfirmed:
		status = tr("Cannot confirm PoE window", "Не удалось подтвердить окно PoE")
	case clientDenied:
		status = tr("Cannot access game process", "Нет доступа к процессу игры")
	case clientElevated:
		status = tr("PoE is running as administrator", "PoE запущена от имени администратора")
	case clientHookFailed:
		status = tr("Hotkeys unavailable", "Не удалось подключить клавиши")
	case clientReady:
		status = tr("Hotkeys registered", "Клавиши подключены")
	case clientReceived:
		status = tr("Shortcut received", "Нажатие получено")
	case clientBlocked:
		status = tr("Input blocked by Windows", "Windows заблокировала ввод")
	default:
		return tr("Waiting for PoE focus", "Ожидание активного окна PoE")
	}
	if c.exe != "" {
		return c.exe + " · " + status
	}
	return status
}

func (a *application) adminWarning() (title, body string) {
	tr := a.language().Text
	return tr("GoOrb · Hotkeys unavailable", "GoOrb · Горячие клавиши недоступны"),
		tr("PoE is running as administrator. Restart the game without administrator privileges or exit GoOrb from the tray and run GoOrb.exe as administrator.",
			"PoE запущена от имени администратора. Перезапустите игру без прав администратора или закройте GoOrb через трей и запустите GoOrb.exe от имени администратора.")
}

func (a *application) showAdminHelp() {
	if a.lastClient.state != clientElevated {
		return
	}
	title, body := a.adminWarning()
	showMessage(title, body, windows.MB_ICONWARNING)
}

// Ignore focus changes to other apps so polling and Alt+Tab don't repeat alerts.
func (a *application) recordClient(c clientCheck) bool {
	if c.state == clientWaiting || c == a.lastClient {
		return false
	}
	a.lastClient = c
	a.settings.redraw()
	// No paths, window titles, clipboard contents or individual keys.
	slog.Info("PoE input", "status", c.label(item.English))
	return true
}

func nativeGameWindow(h uintptr) bool {
	var class [64]uint16
	n, _ := windows.GetClassName(windows.HWND(h), &class[0], int32(len(class)))
	return windows.UTF16ToString(class[:n]) == "POEWindowClass"
}

// The sequel uses the same prefix, so only a delimiter can follow the name.
func gameTitle(title string) bool {
	title = strings.ToLower(strings.Join(strings.Fields(title), " "))
	if sequelTitle(title) {
		return false
	}
	for _, name := range []string{"path of exile", "poe 1", "poe1", "poe", "패스 오브 엑자일", "流放之路", "流亡黯道"} {
		if rest, ok := strings.CutPrefix(title, name); ok && (rest == "" || strings.IndexByte(" -([:", rest[0]) >= 0) {
			return true
		}
	}
	return false
}

func sequelTitle(title string) bool {
	title = strings.ToLower(strings.Join(strings.Fields(title), " "))
	for _, name := range []string{"path of exile 2", "path of exile ii", "poe 2", "poe2", "패스 오브 엑자일 2", "流放之路2", "流放之路 2", "流亡黯道2", "流亡黯道 2"} {
		if strings.HasPrefix(title, name) {
			return true
		}
	}
	return false
}

// Path of Exile 2 shares both the executable name and the native window class.
// Without a known title, require a version-specific install folder.
func identifyClient(path string, native, titleOK bool) clientCheck {
	exe := filepath.Base(path)
	name, ok := strings.CutSuffix(strings.ToLower(exe), ".exe")
	if !ok {
		return clientCheck{}
	}
	suffix, ok := strings.CutPrefix(name, "pathofexile")
	if !ok {
		return clientCheck{}
	}
	if strings.HasPrefix(suffix, "2") {
		return clientCheck{}
	}
	suffix = strings.TrimPrefix(suffix, "_x64")
	suffix = strings.TrimSuffix(suffix, "_x64")
	suffix = strings.TrimPrefix(suffix, "_")
	switch suffix {
	case "", "steam", "egs", "epic", "kakao", "kg", "garena", "tencent":
	default:
		return clientCheck{}
	}
	first := false
	for _, part := range strings.Split(strings.ToLower(filepath.Dir(path)), "\\") {
		switch strings.ReplaceAll(part, " ", "") {
		case "pathofexile2", "poe2":
			return clientCheck{}
		case "pathofexile", "pathofexile1", "poe", "poe1":
			first = true
		}
	}
	if titleOK || native && first {
		return clientCheck{exe, clientRecognized}
	}
	if !native {
		return clientCheck{}
	}
	return clientCheck{exe, clientUnconfirmed}
}

func inspectClient(h uintptr, checkRights bool) clientCheck {
	if h == 0 {
		return clientCheck{}
	}
	var title [256]uint16
	getText.Call(h, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	caption := windows.UTF16ToString(title[:])
	native := nativeGameWindow(h)
	// Older clients were recognized by the exact English title alone.
	// Accept additional captions only on the game's own window class.
	if !native && !strings.EqualFold(strings.TrimSpace(caption), "Path of Exile") || sequelTitle(caption) {
		return clientCheck{}
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid(h))
	if err != nil {
		return clientCheck{state: clientDenied}
	}
	defer func() { _ = windows.CloseHandle(process) }()
	var buf [1024]uint16
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(process, 0, &buf[0], &n) != nil {
		return clientCheck{state: clientDenied}
	}
	c := identifyClient(windows.UTF16ToString(buf[:n]), native, gameTitle(caption))
	if checkRights && c.state == clientRecognized && !windows.GetCurrentProcessToken().IsElevated() {
		var token windows.Token
		if windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token) == nil {
			defer func() { _ = token.Close() }()
			if token.IsElevated() {
				c.state = clientElevated
			}
		}
	}
	return c
}

func isGame(h uintptr) bool {
	return inspectClient(h, false).state == clientRecognized
}
