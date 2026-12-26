package desktop

import (
	"errors"
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"
)

// This is a regular desktop window. It never participates in game focus,
// outside-click handling or the lifetime of a price check.
type settingsWindow struct {
	hwnd         uintptr
	canvas       canvas
	tracking     bool
	focus        int
	binding      *bindingEditor
	sellerEditor *sellerEditor
	leagueEditor *leagueEditor
	list         *settingsList
}

const (
	settingsWidth  = 568
	settingsHeight = 656
	settingsAction = settingsWidth - margin - 134
	settingsStyle  = 0x02c80000 // WS_CLIPCHILDREN | WS_CAPTION | WS_SYSMENU
)
const (
	settingLeague = iota + 1
	settingMode
	settingSellers
	settingPrice
	settingInsta
	settingRegex
	settingBound
	settingChat
	settingLimits
	settingGuard
	settingCache
	settingExtra
	settingPing
	settingClient
)
const firstSetting = settingLeague

// Hidden until GoOrb has a registered public client.
const showOAuthMenu = false

var (
	settingsCallback   uintptr
	adjustSettingsRect = user.NewProc("AdjustWindowRectExForDpi")
	darkTitle          = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
)

func centeredBox(anchor, work rect, w, h int32) rect {
	x := max(work.Left, min(work.Right-w, anchor.Left+(anchor.Right-anchor.Left-w)/2))
	y := max(work.Top, min(work.Bottom-h, anchor.Top+(anchor.Bottom-anchor.Top-h)/2))
	return rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
}

func (a *application) openSettings() {
	a.refreshLeagues()
	s := &a.settings
	if s.hwnd == 0 {
		if err := s.create(a); err != nil {
			slog.Error("open settings", "error", err)
			showMessage("GoOrb", a.language().Text("Could not open settings.", "Не удалось открыть настройки."), 0x30)
			return
		}
	}
	showWindow.Call(s.hwnd, 9) // SW_RESTORE
	setForeground.Call(s.hwnd)
	s.redraw()
}

func (s *settingsWindow) create(a *application) error {
	if settingsCallback == 0 {
		settingsCallback = windows.NewCallback(settingsProc)
	}
	var module windows.Handle
	if err := windows.GetModuleHandleEx(2, nil, &module); err != nil {
		return err
	}
	icon, _, _ := loadIcon.Call(uintptr(module), iconResource)
	arrow, _, _ := loadCursor.Call(0, 32512)
	wc := wndClass{callback: settingsCallback, instance: uintptr(module), icon: icon, cursor: arrow, name: wide("GoOrbSettings")}
	if ok, _, err := registerClass.Call(uintptr(unsafe.Pointer(&wc))); ok == 0 && !errors.Is(err, windows.ERROR_CLASS_ALREADY_EXISTS) {
		return err
	}
	m, dpi := monitorAt(cursor())
	box := s.layout(m.work, m.work, dpi)
	w, h := box.Right-box.Left, box.Bottom-box.Top
	title := wide(a.settingsTitle())
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(wc.name)), uintptr(unsafe.Pointer(title)), settingsStyle, uintptr(box.Left), uintptr(box.Top), uintptr(w), uintptr(h), 0, 0, wc.instance, 0)
	if hwnd == 0 {
		s.canvas.release()
		*s = settingsWindow{}
		return err
	}
	s.hwnd = hwnd
	if darkTitle.Find() == nil {
		enabled := uint32(1)
		darkTitle.Call(hwnd, 20, uintptr(unsafe.Pointer(&enabled)), 4)
	}
	return nil
}

// Use the monitor DPI for the non-client frame even if the contents
// must be scaled down to fit a small work area.
func (s *settingsWindow) layout(anchor, work rect, dpi int) rect {
	frame := rect{}
	if adjustSettingsRect.Find() == nil {
		adjustSettingsRect.Call(uintptr(unsafe.Pointer(&frame)), settingsStyle, 0, 0, uintptr(dpi))
	} else {
		user.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&frame)), settingsStyle, 0, 0)
	}
	fw, fh := frame.Right-frame.Left, frame.Bottom-frame.Top
	scale := max(1, min(dpi, int(work.Right-work.Left-fw)*96/settingsWidth, int(work.Bottom-work.Top-fh)*96/settingsHeight))
	u := &s.canvas
	if scale != u.dpi {
		old := *u
		*u = canvas{}
		u.init(scale)
		u.resizeBuffer(u.px(settingsWidth), u.px(settingsHeight))
		// Reuse child HWNDs so text, selection, undo and keyboard focus survive.
		if e := s.sellerEditor; e != nil {
			u.placeEdit(e.self, settingsWidth, selfY+31, 23)
			u.placeEdit(e.friends, settingsWidth, friendsY+31, listHeight-14)
			u.placeEdit(e.enemies, settingsWidth, enemiesY+31, listHeight-14)
		}
		if e := s.leagueEditor; e != nil {
			u.placeEdit(e.field, settingsWidth, leagueFieldY+7, leagueFieldHeight-14)
			u.placeEdit(e.session, settingsWidth, sessionFieldY+7, 23)
		}
		if e := s.binding; e != nil {
			u.placeEdit(e.field, settingsWidth, commandFieldY, 23)
		}
		old.release()
	}
	return centeredBox(anchor, work, int32(u.bufferWidth)+fw, int32(u.bufferHeight)+fh)
}

func (s *settingsWindow) changeDPI(dpi int, suggested rect) {
	m, _ := monitorAt(point{(suggested.Left + suggested.Right) / 2, (suggested.Top + suggested.Bottom) / 2})
	b := s.layout(suggested, m.work, dpi)
	setWindowPos.Call(s.hwnd, 0, uintptr(b.Left), uintptr(b.Top), uintptr(b.Right-b.Left), uintptr(b.Bottom-b.Top), swpKeepFocus)
	s.redraw()
}

func (a *application) editorKey(msg message) bool {
	s := &a.settings
	if e := s.binding; e != nil && (msg.hwnd == s.hwnd || msg.hwnd == e.field) {
		if msg.l&keyWasDown != 0 && (e.recording || msg.w == vkEnter || msg.w == vkEscape || msg.w == vkTab) {
			return true
		}
		return a.bindingKey(msg.hwnd, uint32(msg.w))
	}
	if s.leagueEditor != nil {
		return msg.msg == wmKeyDown && a.leagueKey(msg.hwnd, msg.w)
	}
	return s.sellerEditor != nil && msg.msg == wmKeyDown && a.sellerKey(msg.hwnd, msg.w)
}

func (s *settingsWindow) editing() bool {
	return s.binding != nil || s.sellerEditor != nil || s.leagueEditor != nil
}

func (s *settingsWindow) redraw() {
	if s.hwnd != 0 {
		invalidate.Call(s.hwnd, 0, 0)
	}
}

func (a *application) settingsTitle() string {
	return "GoOrb  ·  " + a.language().Text("Settings", "Настройки")
}

func (a *application) refreshSettingsLanguage() {
	s := &a.settings
	if s.hwnd != 0 {
		sendMessage.Call(s.hwnd, wmSetText, 0, uintptr(unsafe.Pointer(wide(a.settingsTitle()))))
	}
	if d := s.list; d != nil {
		a.openList(d.id, d.command)
		if fresh := s.list; fresh != nil && len(fresh.choices) == len(d.choices) {
			fresh.index, fresh.offset = d.index, d.offset
		}
	}
	s.redraw()
}

func (a *application) settingsKey(key uintptr, repeat bool) bool {
	s := &a.settings
	if repeat && (key == vkEnter || key == vkSpace || key == vkEscape) {
		return true
	}
	if s.editing() {
		return true
	}
	if s.list != nil {
		a.listKey(key)
		return true
	}
	switch key {
	case vkTab, vkUp, vkDown:
		delta := 1
		if key == vkUp || key == vkTab && pressed(vkShift) {
			delta = -1
		}
		next := s.focus + delta
		if next > settingClient {
			next = firstSetting
		} else if next < firstSetting {
			next = settingClient
		}
		s.highlight(next)
	case vkEnter, vkSpace:
		if s.focus != 0 {
			a.activateSetting(s.focus)
		}
	default:
		return false
	}
	return true
}

func settingsProc(h, msg, w, l uintptr) uintptr {
	s := &app.settings
	if h == s.hwnd {
		switch msg {
		case wmDestroy: // WM_DESTROY does not quit the tray application.
			s.canvas.release()
			*s = settingsWindow{}
			return 0
		case wmEraseBackground:
			return 1
		case wmPaint:
			app.paintSettings()
			return 0
		case wmSetFocus:
			s.redraw()
		case wmEditColor:
			textColor.Call(w, color(white))
			editBackground.Call(w, color(panel))
			brushColor.Call(w, color(panel))
			brush, _, _ := stockObject.Call(18)
			return brush
		case wmCommand:
			if e := s.leagueEditor; e != nil && w>>16 == enChange {
				e.err = ""
				s.redraw()
			}
			if e := s.sellerEditor; e != nil && w>>16 == enChange {
				e.err = ""
				s.redraw()
			}
			if e := s.binding; e != nil && l != 0 && l == e.field && (w>>16 == enSetFocus || w>>16 == enChange) {
				e.recording, e.confirmDelete, e.err = false, false, ""
				s.redraw()
			}
			return 0
		case wmMouseWheel:
			if d := s.list; d != nil && s.binding == nil {
				d.scroll(-int(int16(w >> 16)))
				s.redraw()
			}
			return 0
		case wmMouseMove, wmLeftUp:
			if msg == wmMouseMove && !s.tracking {
				t := tracking{size: uint32(unsafe.Sizeof(tracking{})), flags: 2, hwnd: h}
				ok, _, _ := mouseTrack.Call(uintptr(unsafe.Pointer(&t)))
				s.tracking = ok != 0
			}
			pt := point{int32(int16(l)), int32(int16(l >> 16))}
			app.settingsPointer(pt, msg == wmLeftUp)
			return 0
		case wmMouseLeave:
			s.tracking = false
			s.highlight(0)
			return 0
		case wmKeyDown:
			if app.settingsKey(w, l&keyWasDown != 0) {
				return 0
			}
		case wmDPIChanged:
			if l != 0 {
				var suggested rect
				moveMemory.Call(uintptr(unsafe.Pointer(&suggested)), l, unsafe.Sizeof(suggested))
				s.changeDPI(int(w&0xffff), suggested)
			}
			return 0
		}
	}
	result, _, _ := defWindowProc.Call(h, msg, w, l)
	return result
}

func (s *settingsWindow) highlight(id int) {
	if id != s.focus {
		s.focus = id
		s.redraw()
	}
}

func (u *canvas) settingsCheckbox(x, y int, checked bool) {
	u.rounded(x, y, 20, 20, lineColor)
	u.rounded(x+1, y+1, 18, 18, dark)
	if checked {
		u.text(x-1, y-1, 22, 22, symbolFont, mint, "✓", true)
	}
}

func settingY(id int) int {
	if id == settingClient {
		return settingsHeight - 46
	}
	y := 36 + (id-firstSetting)*38
	if id >= settingPrice {
		y += 34
	}
	if id >= settingLimits {
		y += 34
	}
	return y
}

func (s *settingsWindow) hit(pt point) int {
	for id := firstSetting; id <= settingClient; id++ {
		if containsPoint(s.canvas.area(20, settingY(id), settingsWidth-40, 38), pt) {
			return id
		}
	}
	return 0
}

func (a *application) activateSetting(id int) {
	s := &a.settings
	defer s.redraw()
	switch id {
	case settingSellers:
		a.openSellers()
	case settingPrice:
		a.openBinding(bindPrice)
	case settingInsta:
		a.openBinding(bindInsta)
	case settingRegex:
		a.openBinding(bindRegex)
	case settingBound:
		a.openBinding(bindBound)
	case settingLimits:
		a.setLimitMode(!a.leagues.ShowRateLimit)
	case settingGuard:
		prefs := a.leagues
		prefs.DisableRateLimitGuard = !prefs.DisableRateLimitGuard
		a.applyLeagues(prefs)
	case settingPing:
		a.openDiagnostics()
	case settingClient, settingLeague, settingMode, settingExtra, settingChat, settingCache:
		if id == settingClient && a.lastClient.state == clientElevated {
			a.showAdminHelp()
			return
		}
		if id == settingClient && !showOAuthMenu {
			return
		}
		if id == settingLeague {
			a.refreshLeagues()
		}
		a.openList(id, -1)
	}
}

func (a *application) paintSettings() {
	s := &a.settings
	u := &s.canvas
	var ps paintStruct
	dc, _, _ := beginPaint.Call(s.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer endPaint.Call(s.hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 || !u.buffer(dc) {
		return
	}
	a.drawSettings()
	bitBlt.Call(dc, 0, 0, uintptr(u.bufferWidth), uintptr(u.bufferHeight), u.dc, 0, 0, 0x00cc0020)
}

func (a *application) drawSettings() {
	s := &a.settings
	u := &s.canvas
	tr := a.language().Text
	u.fill(0, 0, settingsWidth, settingsHeight, dark)
	chat := s.list != nil && s.list.id == settingChat
	cache := s.list != nil && s.list.id == settingCache
	if s.editing() || chat || cache {
		back := tr("‹  Settings", "‹  Настройки")
		if chat && (s.binding != nil || s.list.command >= 0) {
			back = tr("‹  Chat commands", "‹  Команды чата")
		}
		u.text(margin, 5, settingsWidth-2*margin, 30, 3, mint, back, false)
		switch {
		case s.binding != nil:
			a.drawBinding()
		case s.leagueEditor != nil:
			a.drawLeagueEditor()
		case chat:
			a.drawChatCommands()
		case cache:
			a.drawCacheSettings()
		default:
			a.drawSellers()
		}
		return
	}
	if a.refreshing {
		u.text(300, 5, 246, 30, 2, dim, tr("Updating leagues…", "Обновление лиг…"), true)
	} else if a.leagueOffline {
		u.text(300, 5, 246, 30, 2, dim, tr("Offline · saved leagues", "Нет соединения · сохранённые лиги"), true)
	}
	u.text(22, settingY(settingLeague)-31, 300, 30, 6, mint, tr("TRADE", "ТОРГОВЛЯ"), false)
	u.text(22, settingY(settingPrice)-31, 300, 30, 6, mint, tr("SHORTCUTS", "ГОРЯЧИЕ КЛАВИШИ"), false)
	u.text(22, settingY(settingLimits)-31, 300, 30, 6, mint, tr("REQUESTS", "ЗАПРОСЫ"), false)
	row := func(id int, label, value, arrow string) {
		y := settingY(id)
		bg := uintptr(panel)
		if s.list != nil && s.list.id == id {
			arrow = chevronUp
		}
		if id == s.focus {
			bg = 0x293742
			u.fill(17, y, 3, 37, mint)
		}
		u.fill(20, y, settingsWidth-40, 37, bg)
		w := min(242, u.textWidth(3, value)+4)
		u.text(34, y, settingsWidth-102-w, 37, 0, white, label, false)
		u.text(settingsWidth-58-w, y, w, 37, 3, gold, value, false)
		if arrow != "" {
			tint := uintptr(dim)
			if id == s.focus || arrow == chevronUp {
				tint = mint
			}
			u.text(settingsWidth-54, y, 30, 37, navigationFont, tint, arrow, true)
		}
	}
	keys := a.shortcuts()
	row(settingLeague, tr("Trade league", "Лига торговли"), a.leagues.Name(), chevronDown)
	row(settingMode, tr("Default search mode", "Режим поиска по умолчанию"), a.modeLabel(a.leagues.Mode), chevronDown)
	row(settingSellers, tr("Me, friends & enemies", "Я, друзья и враги"), tr("Edit", "Изменить"), chevronRight)
	row(settingPrice, tr("Price check", "Проверка цены"), keys.Price.String(), chevronRight)
	row(settingInsta, tr("Insta price check", "Мгновенная проверка цены"), keys.Insta.String(), chevronRight)
	row(settingRegex, "Regex", keys.Regex.String(), chevronRight)
	bound := keys.Bound.String()
	if bound == "" {
		bound = tr("Not assigned", "Не назначено")
	}
	row(settingBound, tr("Paste bound regex", "Вставка выбранного regex"), bound, chevronRight)
	row(settingChat, tr("Chat commands", "Команды чата"), tr("Configure", "Настроить"), chevronRight)
	limit := tr("Off", "Выкл.")
	if a.leagues.ShowRateLimit {
		limit = tr("On", "Вкл.")
	}
	row(settingLimits, tr("Show rate limit", "Показывать лимиты запросов"), limit, "")
	guard := !a.leagues.DisableRateLimitGuard
	hint := tr("Pause near the limit", "Пауза у лимита")
	if !guard {
		hint = tr("Higher risk of HTTP 429", "Выше риск HTTP 429")
	}
	row(settingGuard, tr("Rate Limit Guard", "Защита от лимитов"), hint, "")
	u.settingsCheckbox(settingsWidth-49, settingY(settingGuard)+9, guard)
	row(settingCache, tr("Cache", "Кеш"), tr("Configure", "Настроить"), chevronRight)
	row(settingExtra, tr("Extra time to prevent spurious rate limiting", "Запас времени для лимитов запросов"), a.limitExtraLabel(a.leagues.LimitExtra()), chevronDown)
	ping := tr("Run test", "Запустить")
	if a.diagnostics != nil {
		ping = tr("Open", "Открыто")
	} else if a.offerClient == nil {
		ping = tr("Unavailable", "Недоступно")
	}
	row(settingPing, "Ping Trade", ping, "\ue8a7")
	tint := uintptr(dim)
	status := a.lastClient.label(a.language())
	if a.lastClient.state == clientElevated {
		tint = gold
		status += "  ›"
	}
	u.fill(20, settingY(settingClient)-8, settingsWidth-40, 1, lineColor)
	u.text(22, settingY(settingClient), settingsWidth-44, 38, 2, tint, tr("EN", "RU")+"    ·    "+status, false)
	if s.list != nil {
		s.list.draw(u)
	}
}
