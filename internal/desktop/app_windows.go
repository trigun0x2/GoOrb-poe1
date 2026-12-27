// Package desktop runs the Windows overlay, input hooks and tray menu.
package desktop

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/version"
	"golang.org/x/sys/windows"
)

//go:embed assets/Go-LICENSE.txt
var goLicense string

type application struct {
	// Pinned windows share the root's market clients and inbox.
	parent        *application
	pins          map[uintptr]*application
	hwnd, taskbar uintptr
	tray          notifyIcon
	balloonClick  func()
	ui            overlay
	settings      settingsWindow
	marker        itemMarker
	generation    uintptr

	cfg            config.Config
	configDir      string
	clientLanguage item.Language
	leagues        config.Leagues
	commands       commandKeys
	hotkeys        *overlayHotkeys
	custom         []commandBinding
	customInvalid  bool
	sellers        sellerAccounts
	columns        map[string]string
	updates        updateState
	login          loginState
	diagnostics    chan error
	updated        bool
	demo           bool

	game             uintptr
	keyHook          uintptr
	outsideHook      uintptr
	lastClient       clientCheck
	blurPending      bool
	shortcut         keyShortcut
	instaShortcut    keyShortcut
	stashShortcut    keyShortcut
	boundShortcut    keyShortcut
	escapeShortcut   keyShortcut
	commandShortcuts [len(chatCommands)]keyShortcut
	customKeys       map[uint32]*keyShortcut
	customActions    map[chord]string
	queuedCommand    string
	chat             chatState
	chatWindow       uintptr
	queuedShortcut   chord

	pending      bool
	instantCopy  bool
	copyWithAlt  bool
	sequence     uintptr
	copyOrigin   point
	copyDeadline time.Time

	marketContext             context.Context
	marketClient              *market.Client
	offerClient               *market.Client
	hasSession                bool // saved trade site session for private leagues
	inbox                     chan marketResult
	refreshing, leagueOffline bool
	retryLeagues              time.Time
	offerCache                map[string]market.Offers
	quotes                    map[market.Query]market.Quote
	nextOfferSeq              uint64

	prices       pricesPanel
	exchange     exchangePanel
	cancelPrice  context.CancelFunc
	cancelOffers context.CancelFunc
	offerSeq     uint64
	opening      bool
}

var app application // Accessed only from the locked message thread.

const iconResource = 1 // RT_GROUP_ICON in assets/winres.json.

// Options contains the flags for a single launch.
type Options struct {
	Demo, Updated, TradeTest bool
}

// ShowLicenses displays the embedded notices without starting the app.
func ShowLicenses(license string) {
	showMessage("GoOrb · MIT License", license, 0)
	showMessage("Montserrat · SIL Open Font License 1.1", fontLicense, 0)
	showMessage("Go · golang.org/x/sys · golang.org/x/oauth2", goLicense, 0)
}

// Run owns the Win32 message loop. All window callbacks use its locked thread.
func Run(opts Options) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	app.updated = opts.Updated
	err := app.start(opts)
	if err != nil && !opts.Updated {
		showMessage("GoOrb", err.Error(), 0x10)
	}
	return err
}

func (a *application) start(opts Options) error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "GoOrb-PoE1") // GoOrb for Path of Exile 2 uses its own folder.
	a.cfg, err = config.Load(filepath.Join(dir, "config.json"))
	if err != nil {
		return err
	}
	if opts.TradeTest && !opts.Demo {
		a.cfg.ListingsURL = market.TradeURL
	}

	logFile, err := os.OpenFile(filepath.Join(dir, "goorb.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		previous := slog.Default()
		defer func() {
			slog.SetDefault(previous)
			if err := logFile.Close(); err != nil {
				slog.Warn("close log", "error", err)
			}
		}()
		slog.SetDefault(slog.New(slog.NewJSONHandler(logFile, nil)))
	}
	a.configDir = dir
	a.commands = loadCommandKeys(a.commandPath())
	a.loadHotkeys()
	a.loadBindings()
	a.loadSellers()
	a.clientLanguage = loadLanguage(filepath.Join(dir, "client.json"))
	a.leagues = config.LoadLeagues(a.leaguePath(), a.cfg.Leagues)
	a.loadColumns()
	if err := a.run(opts.Demo); err != nil {
		slog.Error("startup", "error", err)
		return err
	}
	return nil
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
	a.priceTooltip()
	return nil
}

func (a *application) destroyOverlay() {
	if a.settings.hwnd != 0 {
		destroyWindow.Call(a.settings.hwnd)
	}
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
		a.present(item.Example)
	} else {
		stop := a.startMarket()
		defer stop()
		if a.cfg.ListingsURL == market.TradeURL {
			go a.offerClient.MaintainStats(a.marketContext, a.configDir)
		}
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
			if _, err := fmt.Fprintln(os.Stdout, version.Number); err != nil {
				return fmt.Errorf("signal update readiness: %w", err)
			}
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
		if msg.msg == wmKeyDown && selectAll(msg.hwnd, msg.w, activeModifiers()) {
			continue
		}
		if (msg.msg == wmKeyDown || msg.msg == wmSysKeyDown) && a.editorKey(msg) {
			continue
		}
		if msg.msg == wmMouseWheel && a.ui.edit != 0 && msg.hwnd == a.ui.edit && a.ui.exchange == "" {
			a.mouseWheel(msg.w, msg.l)
			continue
		}
		if msg.msg == wmKeyDown {
			if a.ui.stash != nil && a.stashEditorKey(msg.hwnd, msg.w) {
				continue
			}
			if pin := a.stashPin(); pin != nil && pin.stashEditorKey(msg.hwnd, msg.w) {
				continue
			}
		}
		if a.ui.edit != 0 && msg.hwnd == a.ui.edit && msg.msg == wmKeyDown && (msg.w == vkEnter || msg.w == vkEscape || msg.w == vkTab) {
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

func (a *application) openTrade() {
	if a.opening {
		return
	}
	link := a.prices.link
	if link == "" {
		var err error
		link, err = a.ui.search.URL(a.leagues.Name())
		if err != nil {
			a.ui.status = err.Error()
			a.redraw()
			return
		}
	}
	link = browserTradeLink(link, a.language())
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
