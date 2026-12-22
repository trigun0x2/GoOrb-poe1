package desktop

import (
	"slices"

	"github.com/ward-sentry/GoOrb/internal/trade"
)

type priceMenu uint8

const (
	noMenu priceMenu = iota
	rarityMenu
	listingMenu
	currencyMenu
	leagueMenu
	leagueWidth = 234
	menuRow     = 28
	menuWidth   = 128
)

var rarityOptions = [...]struct {
	value  trade.Rarity
	en, ru string
	color  uintptr
}{
	{trade.AnyRarity, "Any", "Любая", white},
	{trade.NonUnique, "Non-unique", "Не уник.", white},
	{trade.Normal, "Normal", "Обычная", white},
	{trade.Magic, "Magic", "Магическая", 0x9caaff},
	{trade.Rare, "Rare", "Редкая", 0xffe475},
	{trade.Unique, "Unique", "Уникальная", 0xf3a063},
}
var priceCurrencies = [...]struct{ id, en, ru string }{
	{"", "Any", "Любая"},
	{"exalted", "Exalted", "Экзальт"},
	{"chaos", "Chaos", "Хаос"},
	{"divine", "Divine", "Дивайн"},
}

func (u *overlay) menuButton(m priceMenu) (x, y, w int) {
	switch m {
	case leagueMenu:
		return (width - leagueWidth) / 2, 4, leagueWidth
	case rarityMenu:
		return rarityLeft, scopeTop, width - margin - rarityLeft
	case listingMenu:
		return listingLeft, u.tradeTop() + 7, currencyLeft - listingLeft - 6
	default:
		return currencyLeft, u.tradeTop() + 7, tradeLeft - currencyLeft - 6
	}
}

func (u *overlay) menuCount(m priceMenu) int {
	switch m {
	case leagueMenu:
		return len(u.menuLeagues)
	case rarityMenu:
		return len(rarityOptions)
	case listingMenu:
		return len(listingModes)
	case currencyMenu:
		return len(priceCurrencies)
	}
	return 0
}

func (u *overlay) menuOption(m priceMenu, i int) (label string, tint uintptr, selected bool) {
	tr := u.search.Item.Language.Text
	switch m {
	case rarityMenu:
		opt := rarityOptions[i]
		return tr(opt.en, opt.ru), opt.color, u.search.Rarity == opt.value
	case listingMenu:
		mode := listingModes[i]
		return u.listingLabel(mode), mint, u.search.Mode.Normalize() == mode
	default:
		opt := priceCurrencies[i]
		return tr(opt.en, opt.ru), white, u.search.PriceCurrency == opt.id
	}
}

func (u *overlay) drawMenuButton(m priceMenu) {
	for i := range u.menuCount(m) {
		label, tint, on := u.menuOption(m, i)
		if on {
			if m == currencyMenu {
				tint = mint
			}
			u.menuButtonLabel(m, label, tint)
			return
		}
	}
}

func (u *overlay) menuButtonLabel(m priceMenu, label string, tint uintptr) {
	x, y, w := u.menuButton(m)
	edge, fill, arrow := uintptr(lineColor), uintptr(dark), chevronDown
	if m == listingMenu || m == currencyMenu {
		fill = selected
	}
	if m == leagueMenu {
		edge, fill = panel, panel
	}
	if u.menuHot == m {
		edge, fill = mint, listingHighlight
	}
	if u.menu == m {
		edge, arrow = mint, chevronUp
	}
	u.rounded(x, y, w, modeHeight, edge)
	u.rounded(x+1, y+1, w-2, modeHeight-2, fill)
	u.text(x+1, y, w-19, modeHeight, 6, tint, label, true)
	u.text(x+w-21, y, 20, modeHeight, navigationFont, tint, arrow, true)
}

func (u *overlay) visibleOptions(m priceMenu) int {
	if m == leagueMenu {
		return min(len(u.menuLeagues), max(1, (u.height()-u.limitBar-titleHeight-6)/menuRow))
	}
	return u.menuCount(m)
}

func (m priceMenu) width() int {
	if m == leagueMenu {
		return leagueWidth
	}
	return menuWidth
}

// Use the same logical coordinates for drawing and hit testing. Open above
// the toolbar when the results area has room for only one listing.
func (u *overlay) menuOrigin(m priceMenu) (int, int) {
	x, y, w := u.menuButton(m)
	top := y + modeHeight + 4
	height := u.visibleOptions(m) * menuRow
	if top+height+4 > u.height()-u.limitBar {
		top = y - height - 4
	}
	if m == currencyMenu {
		x -= 14
	}
	return x + w - m.width(), top
}

func (a *application) drawPriceMenu() {
	u := &a.ui
	m := u.menu
	x, y := u.menuOrigin(m)
	rows := u.visibleOptions(m)
	w, h := m.width(), rows*menuRow
	u.rounded(x-3, y-3, w+6, h+6, lineColor)
	u.rounded(x-2, y-2, w+4, h+4, panel)
	for row := range rows {
		i := row + u.menuOffset
		var label string
		var on bool
		tint := uintptr(white)
		if m == leagueMenu {
			label = u.menuLeagues[i]
			on = label == a.leagues.Name()
		} else {
			label, tint, on = u.menuOption(m, i)
		}
		top := y + row*menuRow
		hot := u.menuRowHot == row+1
		if on {
			fill := uintptr(mint)
			if hot {
				fill = 0xa0f3db
			}
			u.rounded(x, top, w, menuRow, fill)
			tint = dark
			if m != currencyMenu {
				u.text(x, top, 25, menuRow, symbolFont, tint, "✓", true)
			}
		} else if hot {
			u.rounded(x, top, w, menuRow, 0x354858)
		}
		left := x + 26
		if m == currencyMenu {
			left = x + 9
			if i > 0 {
				left += u.drawCurrencyIcon(currencyFor(priceCurrencies[i].id), left, top, menuRow, 17)
			}
		}
		u.text(left, top, x+w-left-5, menuRow, 3, tint, label, false)
	}
	if n := u.menuCount(m); n > rows {
		u.fill(x+w-3, y+h*u.menuOffset/n, 3, h*rows/n, dim)
	}
}

func (u *overlay) closePriceMenu() {
	u.menu, u.menuHot = noMenu, noMenu
	u.menuRowHot, u.menuOffset = 0, 0
	u.menuLeagues = nil
}

// A popup takes precedence over controls underneath it. Row numbers start at one.
func (u *overlay) menuHit(x, y int) (priceMenu, int) {
	if m := u.menu; m != noMenu {
		left, top := u.menuOrigin(m)
		if x >= left && x < left+m.width() && y >= top && y < top+menuRow*u.visibleOptions(m) {
			return noMenu, 1 + (y-top)/menuRow
		}
	}
	for _, m := range [...]priceMenu{leagueMenu, rarityMenu, listingMenu, currencyMenu} {
		if m != leagueMenu && u.exchange != "" || m == rarityMenu && !u.search.CanFilterRarity() {
			continue
		}
		left, top, w := u.menuButton(m)
		if x >= left && x < left+w && y >= top && y < top+modeHeight {
			return m, 0
		}
	}
	return noMenu, 0
}

func (a *application) hoverMenu(x, y int) {
	u := &a.ui
	if a.parent != nil || !u.visible || u.stash != nil || u.search.Item.Base == "" {
		return
	}
	m, row := u.menuHit(u.logical(x), u.logical(y))
	if m != u.menuHot || row != u.menuRowHot {
		u.menuHot, u.menuRowHot = m, row
		a.redraw()
	}
}

func (a *application) clickPriceMenu(x, y int) bool {
	u := &a.ui
	prev := u.menu
	m, row := u.menuHit(x, y)
	if row != 0 {
		i := u.menuOffset + row - 1
		defer u.closePriceMenu()
		if prev == leagueMenu {
			name := u.menuLeagues[i]
			if slices.Contains(a.leagues.Options(a.cfg.Leagues), name) {
				prefs := a.leagues
				prefs.Selected = name
				a.applyLeagues(prefs)
				a.refreshLeagueList()
			}
		} else if _, _, on := u.menuOption(prev, i); !on {
			switch prev {
			case rarityMenu:
				u.search.Rarity = rarityOptions[i].value
				a.resetQuery()
			case currencyMenu:
				u.search.PriceCurrency = priceCurrencies[i].id
				a.clearOffers()
			case listingMenu:
				u.search.Mode = listingModes[i]
				a.clearOffers()
			}
			u.status = idleStatus
		}
		return true
	}
	u.closePriceMenu()
	if m == noMenu {
		return prev != noMenu
	}
	u.menuHot = m
	if m != prev {
		u.menu = m
		if m == leagueMenu {
			u.menuLeagues = a.leagues.Options(a.cfg.Leagues)
			u.menuOffset = max(0, slices.Index(u.menuLeagues, a.leagues.Name())-u.visibleOptions(m)+1)
		}
		a.priceHover(-1, -1)
		u.hovered = -1
		u.hoverColumn, u.hoverSource, u.hoverSlider = nil, nil, nil
	}
	return true
}
