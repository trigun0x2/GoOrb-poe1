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
	case settingChat:
		keyName := func(k uint8) string {
			if k == 0 {
				return tr("Off", "Выкл.")
			}
			return fmt.Sprintf("F%d", k)
		}
		if command >= 0 {
			add(0, "‹  "+chatCommands[command], false, false)
			for k := uint8(0); k < commandChoices; k++ {
				selected := a.commands[command] == k
				add(uintptr(firstCommand+command*commandChoices+int(k)), keyName(k), selected, !selected && !a.commandAvailable(command, k))
			}
		} else {
			for i, cmd := range chatCommands {
				add(uintptr(i), cmd+"    ·    "+keyName(a.commands[i])+"   ›", false, false)
			}
			if a.customInvalid {
				add(0, tr("Check bindings.json", "Проверь bindings.json"), false, true)
			} else {
				add(customCommandMenu, tr("+ Add command…", "+ Добавить команду…"), false, false)
				for i, b := range a.custom {
					add(customCommandMenu+1+uintptr(i), b.String()+"    ·    "+b.Command, false, false)
				}
			}
		}
	}
	if len(d.choices) == 0 {
		return
	}
	d.top = settingY(id) + 38
	if d.top+d.rows()*choiceHeight > settingsHeight-6 {
		d.top = settingY(id) - d.rows()*choiceHeight
	}
	d.reveal()
	a.settings.list = d
}

func (d *settingsList) rows() int { return min(8, len(d.choices)) }
func (d *settingsList) reveal()   { d.offset = max(d.index-d.rows()+1, min(d.index, d.offset)) }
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
		if c.disabled {
			tint = dim
		}
		u.text(choiceLeft+32, y, choiceWidth-46, choiceHeight, 5, tint, c.label, false)
	}
	if n := len(d.choices); n > d.rows() {
		thumb := max(16, h*d.rows()/n)
		u.fill(choiceLeft+choiceWidth-4, d.top+(h-thumb)*d.offset/(n-d.rows()), 3, thumb, mint)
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
	case settingLeague:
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
		case d.command >= 0 && c.id == 0:
			a.openList(settingChat, -1)
		case d.command >= 0:
			a.selectCommand(c.id)
		case c.id >= customCommandMenu:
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
	switch key {
	case vkEscape, vkLeft:
		if d.command >= 0 {
			a.openList(settingChat, -1)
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
	if s.binding != nil || s.sellerEditor != nil {
		if !click {
			return
		}
		x, y := int(pt.x)*96/u.dpi, int(pt.y)*96/u.dpi
		switch {
		case y < 36 && x < 165:
			s.closeEditor()
		case s.binding != nil:
			a.clickBinding(x, y)
		default:
			a.clickSellers(x, y)
		}
		return
	}
	if d := s.list; d != nil {
		if len(d.choices) > d.rows() && containsPoint(u.area(choiceLeft+choiceWidth-10, d.top, 10, d.rows()*choiceHeight), pt) {
			if click {
				y := int(pt.y)*96/u.dpi - d.top
				d.index = max(0, min(len(d.choices)-1, y*len(d.choices)/(d.rows()*choiceHeight)))
				d.reveal()
				s.redraw()
			}
			return
		}
		for i := 0; i < d.rows(); i++ {
			if containsPoint(u.area(choiceLeft, d.top+i*choiceHeight, choiceWidth, choiceHeight), pt) {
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
		if click {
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
