package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
	"github.com/ward-sentry/GoOrb/internal/version"
	"golang.org/x/sys/windows"
)

//go:embed internal/item/example.txt
var example string

const defaultListingsURL = market.TradeURL

const (
	iconResource = 1 // First icon group produced by rsrc.
	wmTray       = 0x8001
	wmOpened     = 0x8002
	wmShortcut   = 0x8003
	wmDismiss    = 0x8005
	wmInspect    = 0x8008
	vkEscape     = 0x1b
	timerCopy    = 1
	timerClient  = 5
	timerBlur    = 6
	timerCommand = 7
)

type config struct {
	Hotkey           string   `json:"hotkey"`
	Leagues          []string `json:"leagues"`
	ListingsURL      string   `json:"listingsURL"`
	OAuthClientID    string   `json:"oauthClientId,omitempty"`
	OAuthRedirectURI string   `json:"oauthRedirectUri,omitempty"`
}

func loadConfig(path string) (config, error) {
	// v1.0.0 omitted listingsURL. An explicit empty string disables online listings.
	c := config{Hotkey: "Ctrl+D", Leagues: []string{"Standard", "Hardcore"}, ListingsURL: defaultListingsURL}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return c, err
		}
		data, _ = json.MarshalIndent(c, "", "  ")
		err = os.WriteFile(path, data, 0600)
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	c.Hotkey = strings.ToUpper(c.Hotkey)
	if len(c.Hotkey) != 6 || !strings.HasPrefix(c.Hotkey, "CTRL+") || c.Hotkey[5] < 'A' || c.Hotkey[5] > 'Z' || c.Hotkey[5] == 'C' {
		return c, errors.New("hotkey must be Ctrl+A through Ctrl+Z, except Ctrl+C")
	}
	if len(c.Leagues) == 0 {
		return c, errors.New("leagues cannot be empty")
	}
	if c.ListingsURL != "" {
		if err := market.ValidateSource(c.ListingsURL); err != nil {
			return c, err
		}
	}
	for _, league := range c.Leagues {
		if err := trade.ValidateLeague(league); err != nil {
			return c, err
		}
	}
	return c, nil
}

type application struct {
	// Pinned price windows share the main window's market clients and inbox.
	parent                    *application
	pins                      map[uintptr]*application
	nextOfferSeq              uint64
	cfg                       config
	updates                   updateState
	login                     loginState
	updated                   bool
	clientLanguage            item.Language
	lastClient                clientCheck
	blurPending               bool
	hwnd, taskbar             uintptr
	tray                      notifyIcon
	balloonClick              func()
	game, sequence            uintptr
	copyDeadline              time.Time
	keyHook                   uintptr
	outsideHook               uintptr
	copyOrigin                point
	marker                    itemMarker
	shortcut                  keyShortcut
	stashShortcut             keyShortcut
	escapeShortcut            keyShortcut
	commands                  commandKeys
	commandShortcuts          [len(chatCommands)]keyShortcut
	custom                    []commandBinding
	customInvalid             bool
	customKeys                map[uint32]*keyShortcut
	customActions             map[chord]string
	queuedCommand             string
	commandDeadline           time.Time
	chatLikelyOpen            bool
	queuedKey                 uint32
	pending, demo             bool
	ui                        overlay
	leagues                   leaguePrefs
	leaguePath                string
	refreshing, leagueOffline bool
	retryLeagues              time.Time
	marketClient              *market.Client
	offerClient               *market.Client
	offerCache                map[string]market.Offers
	columns                   map[string]string
	cancelOffers              context.CancelFunc
	offerSeq                  uint64
	marketContext             context.Context
	cancelPrice               context.CancelFunc
	inbox                     chan marketResult
	prices                    pricesPanel
	exchange                  exchangePanel
	snapshot                  []trade.Listing
	importing                 bool
	quotes                    map[market.Query]market.Quote
	generation                uintptr
	opening                   bool
}

var app application // Accessed only from the locked message thread.

func main() {
	runtime.LockOSThread()
	demo := flag.Bool("demo", false, "Open a sample without reading the clipboard")
	flag.BoolVar(&app.updated, "updated", false, "Signal readiness after installing an update")
	tradeTest := flag.Bool("trade-test", false, "Use the default PoE 2 listing source for this session")
	flag.Parse()
	dir, err := os.UserConfigDir()
	if err == nil {
		path := filepath.Join(dir, "GoOrb", "config.json")
		app.cfg, err = loadConfig(path)
		if err == nil {
			if *tradeTest && !*demo {
				app.cfg.ListingsURL = defaultListingsURL
			}
			app.leaguePath = filepath.Join(dir, "GoOrb", "leagues.json")
			app.commands = loadCommandKeys(app.commandPath())
			app.loadBindings()
			app.clientLanguage = loadLanguage(filepath.Join(dir, "GoOrb", "client.json"))
			app.leagues = loadLeagues(app.leaguePath, app.cfg.Leagues)
			logFile, e := os.OpenFile(filepath.Join(dir, "GoOrb", "goorb.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if e == nil {
				defer logFile.Close()
				slog.SetDefault(slog.New(slog.NewJSONHandler(logFile, nil)))
			}
			app.loadColumns()
			err = app.run(*demo)
		}
	}
	if err != nil {
		slog.Error("startup", "error", err)
		if !app.updated {
			windows.MessageBox(0, wide(err.Error()), wide("GoOrb"), 0x10)
		}
	}
}

func (a *application) createOverlay() error {
	if setDPI.Find() == nil {
		setDPI.Call(^uintptr(3))
	} // Per-monitor aware v2
	var module windows.Handle
	if err := windows.GetModuleHandleEx(2, nil, &module); err != nil {
		return err
	}
	icon, _, err := loadIcon.Call(uintptr(module), iconResource)
	if icon == 0 {
		return fmt.Errorf("load GoOrb icon: %w", err)
	}
	cursor, _, _ := loadCursor.Call(0, 32512)
	wc := wndClass{callback: windows.NewCallback(wndProc), instance: uintptr(module), icon: icon, cursor: cursor, name: wide("GoOrbOverlay")}
	if ok, _, err := registerClass.Call(uintptr(unsafe.Pointer(&wc))); ok == 0 {
		return fmt.Errorf("register window: %w", err)
	}
	// Like pins, the panel must not take focus on a filter click. The numeric
	// editor still requests activation explicitly in startEdit.
	h, _, err := createWindow.Call(0x08000088, uintptr(unsafe.Pointer(wc.name)), uintptr(unsafe.Pointer(wide("GoOrb"))), 0x82000000, 0, 0, 1, 1, 0, 0, wc.instance, 0)
	if h == 0 {
		return fmt.Errorf("create window: %w", err)
	}
	// Load the matching small icon directly instead of scaling the window icon.
	cx, _, _ := systemMetrics.Call(49) // SM_CXSMICON
	cy, _, _ := systemMetrics.Call(50) // SM_CYSMICON
	small, _, err := loadImage.Call(uintptr(module), iconResource, 1, cx, cy, 0)
	if small == 0 {
		destroyWindow.Call(h)
		return fmt.Errorf("load tray icon: %w", err)
	}
	a.hwnd = h
	a.warmUp()
	a.taskbar, _, _ = registerMessage.Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	a.tray = notifyIcon{size: uint32(unsafe.Sizeof(a.tray)), hwnd: h, id: 1, flags: 7, callback: wmTray, icon: small}
	a.tooltip(a.language().Text("Price Check • ", "Проверка цены • ") + a.cfg.Hotkey)
	return nil
}

func (a *application) destroyOverlay() {
	a.stopWatchingClicks()
	a.marker.close()
	for _, p := range a.pins {
		p.closePin()
	}
	a.ui.release()
	destroyWindow.Call(a.hwnd)
	// LoadIconW returns a shared class icon. Only the LoadImageW icon is ours.
	destroyIcon.Call(a.tray.icon)
}

func (a *application) run(demo bool) error {
	a.demo = demo
	if err := a.createOverlay(); err != nil {
		return err
	}
	defer a.destroyOverlay()
	if ok, _, e := trayIcon.Call(0, uintptr(unsafe.Pointer(&a.tray))); ok == 0 {
		return fmt.Errorf("create tray icon: %w", e)
	}
	defer trayIcon.Call(2, uintptr(unsafe.Pointer(&a.tray)))
	if demo {
		a.present(example)
	} else {
		stop := a.startMarket()
		defer stop()
		hook, _, e := hookEvent.Call(3, 3, 0, windows.NewCallback(onForeground), 0, 0, 0)
		if hook != 0 {
			defer unhookEvent.Call(hook)
		} else {
			slog.Warn("foreground events unavailable", "error", e)
		}
		// The standalone client can set the game title after gaining focus.
		// Retry without requiring an Alt+Tab or installing a permanent keyboard hook.
		if id, _, err := setTimer.Call(a.hwnd, timerClient, 1000, 0); id != 0 {
			defer killTimer.Call(a.hwnd, timerClient)
		} else if hook == 0 {
			return fmt.Errorf("foreground polling: %w", err)
		}
		a.focusChanged()
		defer a.cancelCopy()
		defer a.unbind()
	}
	slog.Info("ready", "demo", demo, "version", version.Number, "http_engine", version.HTTPEngine, "user_agent", version.HTTPUserAgent)
	if !demo {
		setTimer.Call(a.hwnd, timerUpdate, 6*60*60*1000, 0)
		if a.updated {
			fmt.Fprintln(os.Stdout, version.Number)
		} else {
			a.checkUpdate(false)
		}
	}
	var msg message
	for {
		result, _, e := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) == -1 {
			return e
		}
		if result == 0 {
			return nil
		}
		if a.ui.binding != nil && (msg.msg == 0x100 || msg.msg == 0x104) && a.bindingKey(msg.hwnd, uint32(msg.w)) {
			continue
		}
		if msg.msg == 0x20a && a.ui.edit != 0 && msg.hwnd == a.ui.edit && a.ui.exchange == "" {
			a.scroll(int(int16(msg.w >> 16)))
			continue
		}
		if msg.msg == 0x100 {
			if a.ui.stash != nil && a.stashEditorKey(msg.hwnd, msg.w) {
				continue
			}
			if pin := a.stashPin(); pin != nil && pin.stashEditorKey(msg.hwnd, msg.w) {
				continue
			}
		}
		if a.ui.edit != 0 && msg.hwnd == a.ui.edit && msg.msg == 0x100 && (msg.w == 13 || msg.w == vkEscape || msg.w == 9) {
			a.finishEdit(msg.w != vkEscape)
			setFocus.Call(a.hwnd)
			if a.prices.hover {
				a.startPrice()
			}
			a.redraw()
			continue
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (a *application) tooltip(label string) {
	copy(a.tray.tip[:], windows.StringToUTF16("GoOrb "+version.Number+"  •  "+label))
}

// Windows sends the same NIN_BALLOONUSERCLICK for every notification on an icon.
func (a *application) notify(title, body string, icon uint32, onClick func()) {
	n := a.tray
	n.flags, n.infoFlags = 0x10, icon // NIF_INFO
	copy(n.title[:], windows.StringToUTF16(title))
	copy(n.info[:], windows.StringToUTF16(body))
	if ok, _, _ := trayIcon.Call(1, uintptr(unsafe.Pointer(&n))); ok != 0 {
		a.balloonClick = onClick
	}
}

func (a *application) about() {
	tr := a.language().Text
	source := tr("Seller listings open on the official website.", "Объявления открываются на официальном сайте.")
	if a.offerClient != nil {
		source = tr("Searching on hover, pin or refresh sends the league and selected filters to ", "При поиске по наведению, закреплению или обновлению лига и фильтры отправляются на ") + a.cfg.ListingsURL
	}
	intro := tr("A price check reads one item from the clipboard. ", "При проверке цены GoOrb читает один предмет из буфера. ")
	details := tr("PoE2Scout provides leagues and estimates. Hover sends the league, category and unique or currency name.", "PoE2Scout предоставляет список лиг и оценку цены. При наведении передаются лига, категория и название уникального предмета или валюты.")
	credits := tr("EN and RU data adapted from Exiled Exchange 2.", "Данные для английского и русского клиентов адаптированы из Exiled Exchange 2.")
	windows.MessageBox(0, wide(intro+source+"\n"+details+"\nThis product isn't affiliated with or endorsed by Grinding Gear Games in any way.\n\n"+credits+"\nMontserrat · SIL Open Font License 1.1\n\n"+item.License), wide("GoOrb "+version.Number), 0)
}

func wndProc(h, msg, w, l uintptr) uintptr {
	a := &app
	if pin := a.pins[h]; pin != nil {
		a = pin
		switch msg {
		// WS_THICKFRAME provides native sizing, but GoOrb paints every pixel.
		// DefWindowProc would paint a light frame over the client after sizing.
		case 0x83, 0x85: // WM_NCCALCSIZE, WM_NCPAINT
			return 0
		case 0x86: // WM_NCACTIVATE: process activation without frame painting.
			result, _, _ := defWindowProc.Call(h, msg, w, ^uintptr(0))
			return result
		case 0x24: // WM_GETMINMAXINFO: ptMinTrackSize follows three POINTs.
			size := pin.ui.pinMinimum()
			moveMemory.Call(l+3*unsafe.Sizeof(size), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size))
			return 0
		case 0x214: // WM_SIZING, only sent for interactive resizes.
			pin.ui.userSized = true
		case 0x05: // WM_SIZE
			if w != 1 && pin.ui.visible {
				pin.resizePin()
			}
			return 0
		}
	}
	switch msg {
	case 0x10: // WM_CLOSE
		if a.parent != nil {
			a.closePin()
		} else {
			postQuit.Call(0)
		}
	case 0x84: // WM_NCHITTEST: Windows handles dragging by the title bar.
		if a.ui.visible && a.hwnd == h {
			pt := point{int32(int16(l)), int32(int16(l >> 16))}
			if a.parent != nil {
				if edge := a.ui.resizeHit(pt); edge != 0 {
					return edge
				}
			}
			if a.ui.titleHit(pt) {
				return 2 // HTCAPTION
			}
		}
		return 1 // HTCLIENT
	case 0x03: // WM_MOVE
		if a.hwnd == h && a.ui.visible {
			var b rect
			if ok, _, _ := getWindowRect.Call(h, uintptr(unsafe.Pointer(&b))); ok != 0 {
				a.ui.box = a.ui.mainBox(b)
			}
		}
	case wmTray:
		if l == 0x205 {
			a.menu()
		} else if l == 0x405 && a.balloonClick != nil { // NIN_BALLOONUSERCLICK
			click := a.balloonClick
			a.balloonClick = nil
			click()
		}
	case wmUpdate:
		a.receiveUpdate()
	case wmLogin:
		a.receiveLogin()
	case wmMarket:
		select {
		case r := <-a.inbox:
			a.marketResult(r)
		default:
		}
	case wmShortcut:
		a.dispatchShortcut(w, uint32(l))
	case wmInspect:
		if w == a.generation && a.game != 0 && foreground() == a.game {
			a.setAltHidden(l != 0)
		}
	case wmDismiss:
		if w == a.generation && a.ui.visible {
			reason := "outside click"
			if l == vkEscape {
				reason = "Esc"
			}
			slog.Info("panel dismissed", "reason", reason)
			a.hide()
		}
	case 0x100: // WM_KEYDOWN when focus stayed in GoOrb after an edit.
		if w == vkEscape && l&(1<<30) == 0 && a.parent == nil && a.ui.visible && activeModifiers() == 0 {
			a.hide()
			return 0
		}
		result, _, _ := defWindowProc.Call(h, msg, w, l)
		return result
	case 0x31d:
		a.received()
	case 0x113:
		if w == timerCommand && !a.commandDeadline.IsZero() {
			a.runQueuedCommand()
		}
		if w == timerBlur && a.blurPending {
			a.updateFocus(foreground(), true)
		}
		if w == timerClient && !a.demo && a.parent == nil {
			for _, pin := range a.pins {
				pin.tickOfferLimit()
			}
			if a.ui.visible && a.ui.drag.row == nil && (a.ui.limitBar > 0 || a.ui.limitSide != (rect{})) {
				a.resizeLimitSide()
				a.redraw()
			}
			if target := foreground(); target != a.game && (a.game != 0 || nativeGameWindow(target)) {
				a.focusChanged()
			} else if a.game != 0 && a.ui.altHidden && !pressed(vkAlt) {
				// Recover if Windows dropped the key-up during a focus transition.
				a.setAltHidden(false)
			}
		}
		if w == timerUpdate {
			a.checkUpdate(false)
		}
		if w == timerHover {
			a.startPrice()
		}
		if w == timerOffers && a.cancelOffers != nil {
			a.redraw()
		}
		if w == timerCopy && a.pending {
			a.received()
		}
	case 0xf:
		a.paint(h)
	case 0x14:
		return 1
	case 0x21:
		return 3 // MA_NOACTIVATE. Only a deliberate number edit takes focus.
	case 0x200:
		if a.ui.altHidden {
			return 0
		}
		x, y := int(int16(l))-a.ui.mainInset(), int(int16(l>>16))
		a.priceHover(x, y)
		a.hoverFilter(x, y)
		if a.ui.drag.row != nil {
			if w&1 == 0 {
				a.endDrag()
			} else {
				a.moveDrag(x)
			}
		} else if a.ui.visible && !a.ui.tracking {
			t := tracking{size: uint32(unsafe.Sizeof(tracking{})), flags: 2, hwnd: h}
			ok, _, _ := mouseTrack.Call(uintptr(unsafe.Pointer(&t)))
			a.ui.tracking = ok != 0
		}
	case 0x2a3: // WM_MOUSELEAVE ends hover, not the price check.
		a.ui.tracking = false
		if a.ui.altHidden {
			return 0
		}
		a.priceHover(-1, -1)
		a.hoverFilter(-1, -1)
	case 0x201:
		x := int(int16(l)) - a.ui.mainInset()
		pt := point{int32(int16(l)), int32(int16(l >> 16))}
		if r := a.ui.compareSide; containsPoint(r, pt) {
			if pt.x >= r.Right-int32(a.ui.px(36)) && pt.y < r.Top+int32(a.ui.px(titleHeight)) {
				a.setComparison(nil)
				a.redraw()
			}
		} else if a.ui.sideBox() == (rect{}) || x >= 0 && x < a.ui.px(width) {
			a.click(x, int(int16(l>>16)))
		}
	case 0x204: // WM_RBUTTONDOWN
		if u := &a.ui; a.parent == nil && u.visible && u.exchange == "" && u.drag.row == nil {
			a.clickFilter((int(int16(l))-u.mainInset())*96/u.dpi, int(int16(l>>16))*96/u.dpi, true)
		}
	case 0x202: // WM_LBUTTONUP
		if a.ui.drag.row != nil {
			a.moveDrag(int(int16(l)) - a.ui.mainInset())
			a.endDrag()
		}
	case 0x1f, 0x215: // WM_CANCELMODE, WM_CAPTURECHANGED
		a.endDrag()
	case 0x20a:
		a.scroll(int(int16(w >> 16)))
	case 0x111:
		if e := a.ui.binding; e != nil && l != 0 && l == e.field && (w>>16 == 0x100 || w>>16 == 0x300) {
			e.recording, e.confirmDelete, e.err = false, false, ""
			a.redraw()
		}
		if l != 0 && l == a.ui.edit {
			switch w >> 16 {
			case 0x200: // EN_KILLFOCUS
				a.finishEdit(true)
				a.redraw()
			case 0x300: // EN_CHANGE
				if a.ui.exchange == "" {
					if a.prices.hover {
						setTimer.Call(a.hwnd, timerHover, hoverDelay, 0)
					}
					a.redraw()
				}
			}
		}
	case 0x133: // WM_CTLCOLOREDIT
		if a.ui.stash != nil || a.ui.binding != nil {
			textColor.Call(w, color(white))
			editBackground.Call(w, color(panel))
			brushColor.Call(w, color(panel))
			brush, _, _ := stockObject.Call(18)
			return brush
		}
		result, _, _ := defWindowProc.Call(h, msg, w, l)
		return result
	case wmOpened:
		a.opening = false
		if w == a.generation {
			a.ui.status = idleStatus
			if l != 0 {
				a.ui.status = a.language().Text("Could not open browser", "Не удалось открыть браузер")
			}
			a.redraw()
		}
	default:
		if msg == a.taskbar && msg != 0 {
			trayIcon.Call(0, uintptr(unsafe.Pointer(&a.tray)))
			return 0
		}
		r, _, _ := defWindowProc.Call(h, msg, w, l)
		return r
	}
	return 0
}

func (a *application) openTrade() {
	if a.opening {
		return
	}
	link := a.prices.link
	if link == "" {
		var err error
		link, err = a.ui.search.URL(a.leagueName())
		if err != nil {
			a.ui.status = err.Error()
			a.redraw()
			return
		}
	}
	a.ui.status = a.language().Text("Opening official trade…", "Открываем сайт торговли…")
	a.opening = true
	a.redraw()
	go func(h, generation uintptr) {
		start := time.Now()
		err := windows.ShellExecute(0, wide("open"), wide(link), nil, nil, 1)
		var failed uintptr
		if err != nil {
			failed = 1
			slog.Warn("open trade", "error", err)
		}
		slog.Debug("browser launch", "duration", time.Since(start))
		postMessage.Call(h, wmOpened, generation, failed)
	}(a.hwnd, a.generation)
}
