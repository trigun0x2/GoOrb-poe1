package desktop

import (
	"context"
	"time"

	"github.com/ward-sentry/GoOrb/internal/poeauth"
	"golang.org/x/sys/windows"
)

const wmLogin = 0x8007

// Keep profile sign-in hidden until GoOrb has a registered public client.
const showOAuthMenu = false

type loginState struct {
	profile string
	cancel  context.CancelFunc
	result  chan loginResult
}
type loginResult struct {
	name string
	err  error
}

func (a *application) addLoginMenu(menu uintptr) {
	tr := a.language().Text
	switch {
	case a.login.cancel != nil:
		addMenuItem(menu, 0, cancelLoginMenu, tr("Cancel PoE sign-in", "Отменить вход в PoE"))
	case a.login.profile != "":
		addMenuItem(menu, 1, 0, "PoE · "+a.login.profile)
		addMenuItem(menu, 0, forgetProfileMenu, tr("Forget profile", "Забыть профиль"))
	case a.cfg.OAuthClientID == "" || a.cfg.OAuthRedirectURI == "":
		addMenuItem(menu, 0, loginMenu, tr("PoE OAuth · setup…", "PoE OAuth · настройка…"))
	default:
		addMenuItem(menu, 0, loginMenu, tr("Sign in with Path of Exile…", "Войти через Path of Exile…"))
	}
}

func (a *application) startLogin() {
	if a.demo || a.marketContext == nil || a.login.cancel != nil || a.login.profile != "" {
		return
	}
	id, uri := a.cfg.OAuthClientID, a.cfg.OAuthRedirectURI
	if id == "" || uri == "" {
		msg := a.language().Text(
			"GoOrb needs its own registered public OAuth client. Set oauthClientId and oauthRedirectUri in %APPDATA%\\GoOrb\\config.json and restart.\n\nSign-in verifies the profile only. Trade search limits stay the same.",
			"Для входа нужен зарегистрированный публичный OAuth-клиент GoOrb. Укажи oauthClientId и oauthRedirectUri в %APPDATA%\\GoOrb\\config.json и перезапусти GoOrb.\n\nВход проверяет только профиль. Лимиты поиска остаются прежними.")
		showMessage("GoOrb · OAuth", msg, windows.MB_ICONINFORMATION)
		return
	}
	ctx, cancel := context.WithTimeout(a.marketContext, 3*time.Minute)
	ch, h := make(chan loginResult, 1), a.hwnd
	a.login = loginState{cancel: cancel, result: ch}
	go func() {
		name, err := poeauth.SignIn(ctx, id, uri, func(link string) error {
			return windows.ShellExecute(0, wide("open"), wide(link), nil, nil, 1)
		})
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		ch <- loginResult{name, err}
		postMessage.Call(h, wmLogin, 0, 0)
	}()
}

func (a *application) receiveLogin() {
	select {
	case r := <-a.login.result:
		a.login.cancel()
		a.login = loginState{}
		tr := a.language().Text
		title := "GoOrb · OAuth"
		var msg string
		switch r.err {
		case nil:
			a.login.profile = r.name
			a.notify(title, tr("Verified profile · ", "Профиль подтверждён · ")+r.name, 1, nil)
			return
		case context.Canceled:
			return
		case context.DeadlineExceeded:
			msg = tr("Sign-in timed out. Try again.", "Время входа истекло. Попробуй ещё раз.")
		case poeauth.ErrConfig:
			msg = tr("Check the OAuth client ID and local redirect URI.", "Проверь client_id и локальный redirect_uri в настройках.")
		case poeauth.ErrListen:
			msg = tr("The local callback port is unavailable.", "Локальный порт для входа недоступен.")
		case poeauth.ErrBrowser:
			msg = tr("Could not open the browser.", "Не удалось открыть браузер.")
		case poeauth.ErrDenied:
			msg = tr("Sign-in declined.", "Вход отклонён.")
		case poeauth.ErrProfile:
			msg = tr("Could not verify the PoE profile.", "Не удалось проверить профиль PoE.")
		default:
			msg = tr("Sign-in failed. Check the client registration and internet connection.", "Войти не удалось. Проверь регистрацию клиента и подключение к интернету.")
		}
		a.notify(title, msg, 2, nil)
	default:
	}
}
