package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/config"
	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

var listingModes = [...]trade.ListingMode{trade.Online, trade.Instant, trade.Available}

const (
	loginMenu         = endCommands
	cancelLoginMenu   = loginMenu + 1
	forgetProfileMenu = cancelLoginMenu + 1
	firstExtra        = forgetProfileMenu + 1
	firstMode         = firstExtra + uintptr((market.MaxLimitExtra-market.MinLimitExtra)/config.LimitStep+1)
	firstLeague       = firstMode + uintptr(len(listingModes))
	privateLeagueMenu = customCommandMenu - 1
)

func extraForMenu(id uintptr) time.Duration {
	return market.MinLimitExtra + time.Duration(id-firstExtra)*config.LimitStep
}

func (a *application) limitExtraLabel(d time.Duration) string {
	tr := a.language().Text
	number := strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
	return strings.ReplaceAll(number, ".", tr(".", ",")) + tr(" s", " с")
}

func (a *application) modeLabel(mode trade.ListingMode) string {
	tr := a.language().Text
	label := tr("Online", "Онлайн")
	switch mode {
	case trade.Instant:
		label = tr("Instant buyout", "Инста")
	case trade.Available:
		label = tr("Online + instant buyout", "Онлайн + инста")
	}
	return label
}

type settingChoice struct {
	id                 uintptr
	label              string
	selected, disabled bool
}

type settingsList struct {
	id, command        int
	choices            []settingChoice
	names              []string // snapshot so a league refresh cannot change the selection
	top, offset, index int
}

const (
	choiceLeft   = 132
	choiceWidth  = settingsWidth - choiceLeft - 20
	choiceHeight = 30
)

func (a *application) refreshLeagueList() {
	if u := &a.ui; u.menu == leagueMenu && !slices.Equal(u.menuLeagues, a.leagues.Options(a.cfg.Leagues)) {
		u.closePriceMenu()
		a.redraw()
	}
	s := &a.settings
	if d := s.list; d != nil && d.id == settingLeague {
		// A click may already be queued for the old row. Never move a different league under it.
		if !slices.Equal(d.names, a.leagues.Options(a.cfg.Leagues)) {
			s.list = nil
		} else {
			a.openList(settingLeague, -1)
		}
	}
	s.redraw()
}

func (a *application) openList(id, command int) {
	tr := a.language().Text
	d := &settingsList{id: id, command: command}
	add := func(key uintptr, label string, selected, disabled bool) {
		if selected {
			d.index = len(d.choices)
		}
		d.choices = append(d.choices, settingChoice{key, label, selected, disabled})
	}
	switch id {
	case settingLeague:
		d.names = a.leagues.Options(a.cfg.Leagues)
		label := tr("+ Add private league…", "+ Добавить частную лигу…")
		if len(a.leagues.Custom) != 0 {
			label = tr("Edit private leagues…", "Изменить частные лиги…")
		}
		add(privateLeagueMenu, label, false, false)
		for i, name := range d.names {
			add(firstLeague+uintptr(i), name, name == a.leagues.Name(), false)
		}
		if a.refreshing {
			add(0, tr("Updating leagues…", "Обновление лиг…"), false, true)
		} else if a.leagueOffline {
			add(0, tr("Offline · saved leagues", "Нет соединения · сохранённые лиги"), false, true)
		}
	case settingMode:
		for i, mode := range listingModes {
			add(firstMode+uintptr(i), a.modeLabel(mode), mode == a.leagues.Mode.Normalize(), false)
		}
	case settingExtra:
		for key := firstExtra; key < firstMode; key++ {
			v := extraForMenu(key)
			label := a.limitExtraLabel(v)
			if v == market.DefaultLimitExtra {
				label += tr("  (default)", "  (по умолчанию)")
			}
			add(key, label, v == a.leagues.LimitExtra(), false)
		}
	case settingClient:
		d.choices = a.loginChoices()
	case settingCache:
		for i, entry := range cacheSettings {
			add(uintptr(i), tr(entry.en, entry.ru), *entry.flag(&a.leagues.DisabledCaches), false)
		}
	case settingChat:
		keyName := func(k uint8) string {
			if k == 0 {
				return tr("Off", "Выкл.")
			}
			return fmt.Sprintf("F%d", k)
		}
		if command >= 0 {
			for k := uint8(0); k < commandChoices; k++ {
				selected := a.commands[command] == k
				add(uintptr(firstCommand+command*commandChoices+int(k)), keyName(k), selected, !selected && !a.commandAvailable(command, k))
			}
		} else {
			for i, cmd := range chatCommands {
				add(uintptr(i), cmd, false, false)
			}
			if a.customInvalid {
				add(0, tr("Check bindings.json", "Проверь bindings.json"), false, true)
			} else {
				add(customCommandMenu, tr("+ Add command…", "+ Добавить команду…"), false, false)
				for i, b := range a.custom {
					add(customCommandMenu+1+uintptr(i), b.Command, false, false)
				}
			}
		}
	}
	if len(d.choices) == 0 {
		return
	}
	d.top = settingY(id) + 38
	if id == settingCache {
		d.top = 120
	} else if id == settingChat {
		d.top = 90
	} else if d.top+d.rows()*choiceHeight > settingsHeight-6 {
		d.top = settingY(id) - d.rows()*choiceHeight
	}
	d.reveal()
	a.settings.list = d
}

func (d *settingsList) rows() int {
	if d.id == settingChat {
		return min((settingsHeight-d.top-16)/d.rowHeight(), len(d.choices))
	}
	return min(8, len(d.choices))
}

func (d *settingsList) rowHeight() int {
	if d.id == settingCache {
		return 76
	}
	if d.id == settingChat {
		if d.command < 0 {
			return 40
		}
		return 33
	}
	return choiceHeight
}
func (d *settingsList) reveal() { d.offset = max(d.index-d.rows()+1, min(d.index, d.offset)) }
func (d *settingsList) scroll(delta int) {
	if delta == 0 {
		return
	}
	step := 3
	if delta < 0 {
		step = -step
	}
	d.offset = max(0, min(len(d.choices)-d.rows(), d.offset+step))
	d.index = max(d.offset, min(d.index, d.offset+d.rows()-1))
}

func (d *settingsList) draw(u *canvas) {
	h := d.rows() * choiceHeight
	u.fill(choiceLeft-2, d.top-2, choiceWidth+4, h+4, lineColor)
	u.fill(choiceLeft, d.top, choiceWidth, h, 0x11161d)
	for j := 0; j < d.rows(); j++ {
		i := d.offset + j
		c := d.choices[i]
		y := d.top + j*choiceHeight
		tint := uintptr(white)
		if i == d.index && !c.disabled {
			u.fill(choiceLeft, y, choiceWidth, choiceHeight, 0x293742)
		}
		if c.selected {
			tint = mint
			u.text(choiceLeft+4, y, 24, choiceHeight, symbolFont, mint, "✓", true)
		}
		if c.id == privateLeagueMenu {
			tint = mint
		} else if c.disabled {
			tint = dim
		}
		u.text(choiceLeft+32, y, choiceWidth-46, choiceHeight, 5, tint, c.label, false)
	}
	if n := len(d.choices); n > d.rows() {
		thumb := max(16, h*d.rows()/n)
		u.fill(choiceLeft+choiceWidth-4, d.top+(h-thumb)*d.offset/(n-d.rows()), 3, thumb, mint)
	}
}

func (a *application) showCommands(index int) {
	a.openList(settingChat, -1)
	d := a.settings.list
	d.index = min(index, len(d.choices)-1)
	d.reveal()
}

func (a *application) drawChatCommands() {
	d, u := a.settings.list, &a.settings.canvas
	tr := a.language().Text
	title := tr("Chat commands", "Команды чата")
	if d.command >= 0 {
		title = chatCommands[d.command]
		u.text(220, 43, 320, 32, 3, dim, tr("Press F1–F12 or select a key", "Нажми F1–F12 или выбери клавишу"), true)
	}
	u.text(margin, 43, 320, 32, 1, gold, title, false)
	h := d.rowHeight()
	for j := 0; j < d.rows(); j++ {
		i := j + d.offset
		c, y := d.choices[i], d.top+j*h
		bg, fg := uintptr(panel), uintptr(white)
		if c.disabled {
			fg = dim
		} else if c.selected || c.id == customCommandMenu {
			fg = mint
		}
		if i == d.index && !c.disabled {
			bg = 0x293742
			u.fill(17, y, 3, h-1, mint)
		}
		u.fill(20, y, settingsWidth-40, h-1, bg)
		u.text(34, y, 322, h-1, 0, fg, c.label, false)
		switch {
		case c.selected:
			u.text(490, y, 40, h-1, symbolFont, mint, "✓", true)
		case d.command >= 0 || c.disabled || c.id == customCommandMenu:
			continue
		default:
			key := tr("Off", "Выкл.")
			if c.id > customCommandMenu {
				key = a.custom[c.id-customCommandMenu-1].String()
			} else if k := a.commands[c.id]; k != 0 {
				key = fmt.Sprintf("F%d", k)
			}
			w := u.textWidth(3, key) + 4
			u.text(settingsWidth-62-w, y, w, h-1, 3, gold, key, false)
			u.text(settingsWidth-54, y, 30, h-1, navigationFont, dim, chevronRight, true)
		}
	}
	if n := len(d.choices); n > d.rows() {
		height := h * d.rows()
		thumb := max(16, height*d.rows()/n)
		u.fill(settingsWidth-24, d.top+(height-thumb)*d.offset/(n-d.rows()), 3, thumb, mint)
	}
}

func (a *application) chooseSetting() {
	s := &a.settings
	d := s.list
	c := d.choices[d.index]
	if c.disabled {
		return
	}
	s.list = nil
	if a.demo && d.id != settingLeague {
		return
	}
	prefs := a.leagues
	switch d.id {
	case settingCache:
		flag := cacheSettings[c.id].flag(&prefs.DisabledCaches)
		*flag = !*flag
		d.choices[d.index].selected = *flag
		s.list = d
	case settingLeague:
		if c.id == privateLeagueMenu {
			a.openLeagueEditor()
			return
		}
		if !slices.Contains(prefs.Options(a.cfg.Leagues), c.label) {
			return
		}
		prefs.Selected = c.label
	case settingMode:
		prefs.Mode = listingModes[c.id-firstMode]
	case settingExtra:
		prefs.RateLimitExtraMS = extraForMenu(c.id).Milliseconds()
	case settingChat:
		switch {
		case d.command >= 0:
			a.selectCommand(c.id)
			a.showCommands(d.command)
		case c.id >= customCommandMenu:
			s.list = d
			a.openBinding(int(c.id) - customCommandMenu - 1)
		default:
			a.openList(settingChat, int(c.id))
		}
		return
	case settingClient:
		switch c.id {
		case loginMenu:
			a.startLogin()
		case cancelLoginMenu:
			if a.login.cancel != nil {
				a.login.cancel()
				a.login = loginState{}
			}
		case forgetProfileMenu:
			a.login.profile = ""
		}
		return
	default:
		return
	}
	a.applyLeagues(prefs)
}

func (a *application) listKey(key uintptr) {
	s := &a.settings
	defer s.redraw()
	d := s.list
	if d.id == settingChat && d.command >= 0 && key >= vkF1 && key < vkF1+12 {
		d.index = int(key-vkF1) + 1
		a.chooseSetting()
		return
	}
	switch key {
	case vkEscape, vkLeft:
		if d.command >= 0 {
			a.showCommands(d.command)
		} else {
			s.list = nil
		}
	case vkEnter, vkSpace:
		a.chooseSetting()
	case vkUp, vkDown, vkTab, vkHome, vkEnd:
		step := 1
		if key == vkUp || key == vkTab && pressed(vkShift) {
			step = -1
		}
		switch key {
		case vkHome:
			d.index = -1
		case vkEnd:
			d.index = len(d.choices)
			step = -1
		}
		for range d.choices {
			d.index = (d.index + step + len(d.choices)) % len(d.choices)
			if !d.choices[d.index].disabled {
				break
			}
		}
		d.reveal()
	}
}

func (a *application) settingsPointer(pt point, click bool) {
	s := &a.settings
	u := &s.canvas
	if s.editing() {
		if !click {
			return
		}
		x, y := int(pt.x)*96/u.dpi, int(pt.y)*96/u.dpi
		switch {
		case y < 36 && x < 165:
			s.closeEditor()
		case s.binding != nil:
			a.clickBinding(x, y)
		case s.leagueEditor != nil:
			a.clickLeagueEditor(x, y)
		default:
			a.clickSellers(x, y)
		}
		return
	}
	if d := s.list; d != nil {
		left, width, height := choiceLeft, choiceWidth, d.rowHeight()
		if d.id == settingChat || d.id == settingCache {
			left, width = 20, settingsWidth-40
			if click && containsPoint(u.area(0, 0, 165, 36), pt) {
				a.listKey(vkEscape)
				return
			}
		}
		if len(d.choices) > d.rows() && containsPoint(u.area(left+width-10, d.top, 10, d.rows()*height), pt) {
			if click {
				y := int(pt.y)*96/u.dpi - d.top
				d.index = max(0, min(len(d.choices)-1, y*len(d.choices)/(d.rows()*height)))
				d.reveal()
				s.redraw()
			}
			return
		}
		for i := 0; i < d.rows(); i++ {
			if containsPoint(u.area(left, d.top+i*height, width, height), pt) {
				if !click && d.index == d.offset+i {
					return
				}
				d.index = d.offset + i
				if click {
					a.chooseSetting()
				}
				s.redraw()
				return
			}
		}
		if click && d.id != settingChat && d.id != settingCache {
			s.list = nil
			s.redraw()
		}
		return
	}
	id := s.hit(pt)
	s.highlight(id)
	if click && id != 0 {
		a.activateSetting(id)
	}
}

func (s *settingsWindow) closeEditor() {
	var fields []uintptr
	if e := s.sellerEditor; e != nil {
		fields = []uintptr{e.self, e.friends, e.enemies}
		s.sellerEditor = nil
	}
	if e := s.leagueEditor; e != nil {
		fields = append(fields, e.field, e.session)
		s.leagueEditor = nil
	}
	if e := s.binding; e != nil {
		fields = append(fields, e.field)
		s.binding = nil
	}
	for _, h := range fields {
		if h != 0 {
			destroyWindow.Call(h)
		}
	}
	setFocus.Call(s.hwnd)
	s.redraw()
}
