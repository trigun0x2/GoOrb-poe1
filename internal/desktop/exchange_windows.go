package desktop

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/localfile"
	"github.com/ward-sentry/GoOrb/internal/market"
)

const (
	exchangeHead       = 96
	exchangeRow        = 38
	exchangeSection    = 154
	exchangeFieldWidth = 148
	exchangeField      = width - margin - exchangeFieldWidth - 8
	exchangeFoot       = exchangeHead + 2*exchangeSection
	exchangeHeight     = exchangeFoot + 88
)

var symbols = [3]string{"Ex", "Chaos", "Div"}

type exchangePanel struct {
	client         *market.Client
	history        market.History
	book           market.Book
	path           string
	loading        bool
	retry          time.Time
	warning        error
	unit           int
	buy            bool
	input, message string
}

func (e *exchangePanel) init(configDir string) {
	e.client = market.New()
	e.path = filepath.Join(configDir, "exchange.json")
	var b market.Book
	if data, err := os.ReadFile(e.path); err == nil && len(data) < 2<<20 {
		if err := json.Unmarshal(data, &b); err != nil {
			slog.Warn("invalid exchange rates", "error", err)
			b = nil
		}
	}
	if b == nil {
		b = market.Book{}
	}
	b.Prune(time.Now())
	e.book = b
}

// GGG publishes one digest for all leagues. A single in-flight download is
// shared across items; the current window selects its own league and pair.
func (a *application) startExchange(refresh bool) {
	e := &a.exchange
	e.message = ""
	now := time.Now()
	hour := now.UTC().Truncate(time.Hour).Add(-time.Hour)
	if a.leagues.DisabledCaches.Exchange && !refresh && !e.loading {
		e.history = market.History{}
	}
	if a.demo || e.client == nil || e.loading || !refresh && e.history.Hour.Equal(hour) || now.Before(e.retry) {
		return
	}
	e.loading = true
	a.redrawExchange()
	ctx, inbox, hwnd, client := a.marketContext, a.inbox, a.hwnd, e.client
	go func() {
		h, err := client.Exchange(ctx, hour)
		if ctx.Err() != nil {
			return
		}
		select {
		case inbox <- marketResult{history: &h, err: err}:
			postMessage.Call(hwnd, wmMarket, 0, 0)
		case <-ctx.Done():
		}
	}()
}

func (a *application) redrawExchange() {
	if a.ui.exchange != "" {
		a.redraw()
	}
	for _, p := range a.pins {
		if p.ui.exchange != "" {
			p.redraw()
		}
	}
}

func (e *exchangePanel) receive(h market.History, err error) {
	e.loading = false
	e.warning = err
	if err != nil {
		e.retry = time.Now().Add(time.Minute)
		slog.Warn("currency exchange unavailable", "error", err)
		return
	}
	e.retry = time.Time{}
	e.history = h
}

func (a *application) finishEdit(commit bool) {
	u, e := &a.ui, &a.exchange
	editing := u.edit != 0 && u.field == &e.input
	u.finishEdit(commit)
	if !editing || !commit {
		return
	}
	now := time.Now()
	e.book.Prune(now)
	if err := e.book.Set(a.leagues.Name(), u.exchange, e.unit, e.buy, e.input, now); err != nil {
		tr := a.language().Text
		switch {
		case errors.Is(err, market.ErrInvalidPair):
			e.message = tr("Invalid currency pair", "Недопустимая пара")
		case errors.Is(err, market.ErrInvalidRatio):
			e.message = tr("Enter a ratio such as 1:321", "Введи отношение в виде 1:321")
		default:
			e.message = tr("Enter a positive rate or a ratio such as 1:321", "Введи положительный курс или 1:321")
		}
		return
	}
	e.message = ""
	a.redrawExchange()
	if err := localfile.WriteJSON(e.path, e.book); err != nil {
		e.message = a.language().Text("Rate saved for this session only", "Курс сохранён только до выхода")
		slog.Warn("write exchange rates", "error", err)
	}
}

// Use a stable reference for the best-rate highlight, regardless of which
// currency the player checked previously.
func (a *application) exchangeRates(buy bool, now time.Time) [3]market.Rate {
	base := 0 // Exalted
	if a.ui.exchange == market.Units[0] {
		base = 1
	} // Chaos
	e := &a.root().exchange
	return e.history.Compare(e.book, a.leagues.Name(), a.ui.exchange, base, buy, now)
}

func (a *application) clickExchange(x, y int) {
	u, e := &a.ui, &a.exchange
	if x >= tradeLeft && x < tradeLeft+tradeWidth && y >= 41 && y < 69 {
		a.openTrade()
		return
	}
	if x < exchangeField || x >= exchangeField+exchangeFieldWidth {
		return
	}
	for section := range 2 {
		top := exchangeHead + section*exchangeSection + 31
		if y < top || y >= top+3*exchangeRow {
			continue
		}
		i := (y - top) / exchangeRow
		if u.exchange == market.Units[i] {
			return
		}
		e.unit, e.buy = i, section == 1
		e.input, e.message = "", ""
		rate := a.exchangeRates(e.buy, time.Now())[i]
		if !rate.ManualAt.IsZero() {
			e.input = strconv.FormatFloat(rate.Price, 'g', 9, 64)
		}
		a.startEdit(&e.input, exchangeField, top+i*exchangeRow+5, "")
		return
	}
}

func amount(value float64, estimate bool) string {
	if value == 0 {
		return "—"
	}
	text := strconv.FormatFloat(value, 'g', 5, 64)
	if estimate {
		return "≈ " + text
	}
	return text
}

// Keep the full panel's Ex, Chaos, Div order. For cheap items show the
// smallest bundle per unit instead of rounding a fractional price to zero.
func pinRate(asset string, rates [3]market.Rate, lang item.Language) (price, unit string, manual bool) {
	idx := -1
	for i, r := range rates {
		if market.Units[i] == asset || !(r.Price > 0) || math.IsInf(r.Price, 0) {
			continue
		}
		if r.Price >= 1 {
			idx = i
			break
		}
		if idx < 0 || r.Price > rates[idx].Price {
			idx = i
		}
	}
	if idx < 0 {
		return "", "", false
	}
	r := rates[idx]
	n, suffix := r.Price, ""
	if n < 1 {
		n, suffix = 1/n, lang.Text(" for 1", " шт. за 1")
	}
	whole := math.Round(n)
	price = strconv.FormatFloat(whole, 'f', 0, 64) + suffix
	if r.ManualAt.IsZero() || math.Abs(n-whole) > 1e-9 {
		price = "≈ " + price
	}
	return price, market.Units[idx], !r.ManualAt.IsZero()
}

func (a *application) drawExchangePin() {
	u, e := &a.ui, &a.root().exchange
	w, h := u.panelWidth(), u.height()
	lang, now := a.language(), time.Now()
	tr := lang.Text
	row := (h - titleHeight - 22) / 2
	missing := false
	manualRows := 0
	for i, label := range []string{"Sell", "Buy"} {
		y, tint := titleHeight+i*row, uintptr(listingGreen)
		if i == 1 {
			tint = listingBlue
		}
		u.text(14, y, 44, row, 3, tint, label, false)
		price, unit, manual := pinRate(u.exchange, a.exchangeRates(i == 1, now), lang)
		if manual {
			manualRows++
		}
		if unit == "" {
			missing = true
			u.text(68, y, w-80, row, 3, dim, "—", false)
		} else {
			u.drawPrice(68, y, w-80, row, price, unit, white)
		}
		u.fill(12, y+row-1, w-24, 1, lineColor)
	}
	info, tint := tr("≈ Estimated or rounded", "≈ Оценка или округление"), uintptr(dim)
	switch {
	case e.loading:
		info, tint = tr("Updating rates…", "Обновляем курсы…"), listingBlue
	case manualRows == 2:
		info = tr("Manual rates", "Курсы введены вручную")
	case e.warning != nil:
		info, tint = tr("Hourly update failed", "Нет свежей сводки за час"), listingAmber
	case missing:
		info = tr("Missing rate · unpin to enter", "Нет курса · открепи для ввода")
	case manualRows == 1:
		info = tr("Manual rate + estimate", "Ручной курс и оценка")
	case !e.history.Hour.IsZero():
		info = tr("Hourly average · ", "Среднее за час · ") + e.history.Hour.Local().Format("15:04")
	}
	u.text(14, h-22, w-32, 20, 6, tint, info, false)
}

func (a *application) drawExchange() {
	u, e := &a.ui, &a.root().exchange
	now := time.Now()
	tr := a.language().Text
	league := a.leagues.Name()
	name := u.search.Item.DisplayBase
	if name == "" {
		name = u.exchange
	}
	left := margin + u.drawCurrencyIcon(currencyFor(u.exchange), margin, 37, 34, 30)
	u.text(left, 37, tradeLeft-left-6, 34, 1, 0xffdf80, "1 × "+name, false)
	u.fill(tradeLeft, 41, tradeWidth, 28, 0x45536b)
	u.text(tradeLeft, 41, tradeWidth, 28, 4, white, tr("Trade ↗", "Трейд ↗"), true)
	info, tint := "", uintptr(listingAmber)
	if errors.Is(e.warning, market.ErrLimited) {
		info = tr("GGG · rate limited, try again later", "GGG · лимит запросов, повтори позже")
	} else if e.warning != nil {
		info = tr("GGG · hourly data unavailable", "GGG · данные за час пока недоступны")
	}
	if e.loading {
		info, tint = tr("GGG · loading exchange history…", "GGG · загружаем историю обмена…"), listingBlue
	}
	if !e.history.Hour.IsZero() {
		start := e.history.Hour.Local()
		stamp := start.Format("02.01 15:04") + "–" + start.Add(time.Hour).Format("15:04")
		if info != "" {
			info = tr("Cached ", "Кеш ") + stamp + " · " + info
		} else if len(e.history.Rates[league]) == 0 {
			info = tr("No data for this league · ", "Нет данных для этой лиги · ") + stamp
		} else if !e.history.HasRates(league, u.exchange) {
			info = tr("No hourly rate for this item · ", "Нет курса для предмета за этот час · ") + stamp
		} else {
			info, tint = tr("GGG  ·  hourly average  ·  ", "GGG  ·  среднее за час  ·  ")+stamp, uintptr(dim)
		}
	}
	if u.status != "" {
		info, tint = u.status, white
	} else if !market.HasHistoryID(u.exchange) {
		info, tint = tr("No exchange ID · enter order book prices manually", "Нет ID биржи · введи цены из стакана вручную"), listingAmber
	}
	u.text(margin, 69, width-2*margin, 21, 2, tint, info, false)
	for section := range 2 {
		buy := section == 1
		rates := a.exchangeRates(buy, now)
		y := exchangeHead + section*exchangeSection
		title, verb, color := tr("Sell", "Продать"), tr("You receive", "Получишь"), uintptr(listingGreen)
		if buy {
			title, verb, color = tr("Buy", "Купить"), tr("You pay", "Заплатишь"), listingBlue
		}
		u.fill(margin, y, width-2*margin, 31, panel)
		u.text(margin+9, y, 150, 31, 4, color, title, false)
		u.text(exchangeField, y, exchangeFieldWidth, 31, 2, white, verb, true)
		for i, r := range rates {
			top := y + 31 + i*exchangeRow
			name := market.Units[i]
			self := name == u.exchange
			fg := uintptr(white)
			if self {
				fg = dim
			}
			if r.Best {
				u.fill(margin, top, width-2*margin, exchangeRow, 0x233d38)
				u.fill(margin, top, 3, exchangeRow, listingGreen)
				fg = listingGreen
			}
			label := tr(name, [3]string{"Сфера возвышения", "Сфера хаоса", "Божественная сфера"}[i])
			left := margin + 7
			left += u.drawCurrencyIcon(currencyFor(name), left, top, exchangeRow, 24)
			u.text(left, top, exchangeField-82-left, exchangeRow, 3, fg, label, false)
			if r.Via != "" {
				for j, via := range market.Units {
					if r.Via == via {
						u.text(exchangeField-78, top, 74, exchangeRow, 2, dim, tr("via "+symbols[j], "через "+[3]string{"возв.", "хаос", "бож."}[j]), true)
					}
				}
			} else if !r.ManualAt.IsZero() {
				u.text(exchangeField-60, top, 54, exchangeRow, 2, listingAmber, r.ManualAt.Local().Format("15:04"), true)
			}
			if !self {
				u.fill(exchangeField, top+5, exchangeFieldWidth, 28, panel)
			}
			u.text(exchangeField, top+5, exchangeFieldWidth, 28, 3, fg, amount(r.Price, !self && r.ManualAt.IsZero()), true)
			u.fill(margin, top+exchangeRow-1, width-2*margin, 1, lineColor)
		}
	}
	u.text(margin, exchangeFoot, width-2*margin, 21, 2, dim, tr("≈ Excludes gold · best estimated rate in green", "≈ Оценка без золота · зелёный — лучший по расчёту"), false)
	tip, fg := tr("Click a price to enter an order book rate · Enter to save", "Нажми на цену для ввода из стакана · Enter для записи"), uintptr(white)
	if u.edit != 0 {
		tip = tr("Competing Trades · selling price per item", "Встречные предложения · цена продажи за 1 шт.")
		if e.buy {
			tip = tr("Available Trades · purchase price per item", "Доступные предложения · цена покупки за 1 шт.")
		}
	} else if e.message != "" {
		tip, fg = e.message, red
	}
	u.text(margin, exchangeFoot+24, width-2*margin, 24, 2, fg, tip, false)
	u.text(margin, exchangeFoot+48, width-2*margin, 23, 2, dim, tr("Saved for 30 min · enter 321 or 1:321 · clear to reset", "Ввод на 30 мин · формат 321 или 1:321 · очисти для сброса"), false)
}
