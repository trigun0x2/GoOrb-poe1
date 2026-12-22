package desktop

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

// Keep the cached Trade order intact. If a common price is unavailable,
// keep the server's currency slots and sort only within each currency.
func (a *application) sortedListings(rows []trade.Listing) []trade.Listing {
	if len(rows) < 2 {
		return rows
	}
	root := a.root()
	h := root.exchange.history
	useRates := !root.leagues.DisabledCaches.Exchange && h.Hour.Equal(time.Now().UTC().Truncate(time.Hour).Add(-time.Hour))
	rates := map[currencySymbol]float64{}
	if useRates {
		for _, name := range market.Units {
			rates[currencyFor(name)] = h.ExaltedValue(a.leagues.Name(), name)
		}
	}
	groups := make(map[currencySymbol][]int)
	for i, lot := range rows {
		unit := currencyFor(lot.Currency)
		groups[unit] = append(groups[unit], i)
		useRates = useRates && rates[unit] > 0
	}
	out := slices.Clone(rows)
	if useRates && len(groups) > 1 {
		slices.SortStableFunc(out, func(x, y trade.Listing) int {
			return cmp.Compare(x.Amount*rates[currencyFor(x.Currency)], y.Amount*rates[currencyFor(y.Currency)])
		})
		return out
	}
	for _, slots := range groups {
		order := slices.Clone(slots)
		slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(rows[i].Amount, rows[j].Amount) })
		for i, src := range order {
			out[slots[i]] = rows[src]
		}
	}
	return out
}

func (a *application) listingRows() int {
	if a.parent != nil {
		return max(1, (a.ui.height()-pinChrome)/listingHeight)
	}
	u := &a.ui
	return max(1, (u.height()-u.limitBar-u.tradeTop()-barHeight-52)/listingHeight)
}
func (a *application) drawPrices(y int, status listingStatus) {
	u, p := &a.ui, &a.prices
	w := u.panelWidth()
	listed, ageWidth := w-100, 90
	showMode := a.parent != nil && w >= 430 && u.column == nil
	if showMode || u.column != nil {
		listed, ageWidth = w-172, 86
		if w < 430 {
			listed, ageWidth = w-140, 60
		}
	}
	seller, sellerEnd := 152, listed
	columnDPS := u.column != nil && u.column.ColumnKey() == "pdps"
	withDPS := u.search.Item.DPS > 0 && !columnDPS
	if withDPS {
		seller, sellerEnd = 124, listed-71
		if w < width {
			seller = min(102, sellerEnd-52) // Leave room for "Friend" on narrow pins.
		}
	}
	lang := u.search.Item.Language
	bg := uintptr(panel)
	if p.hover {
		bg = selected
	}
	u.fill(1, y, w-2, 26, bg)
	if !a.drawSearchWarning(y, w) {
		u.text(margin, y, seller-margin, 25, 2, dim, lang.Text("Price", "Цена"), false)
		u.text(seller, y, sellerEnd-seller, 25, 2, dim, lang.Text("Seller", "Продавец"), false)
		if withDPS {
			u.text(sellerEnd, y, listed-sellerEnd-4, 25, 6, dim, lang.Text("Phys. DPS", "Физ. DPS"), true)
		}
		u.text(listed, y, ageWidth, 25, 2, dim, lang.Text("Listed", "Давность"), false)
		if u.column != nil {
			title := lang.Text("Roll", "Ролл")
			if columnDPS {
				title = lang.Text("Phys. DPS", "Физ. DPS")
			}
			u.text(w-78, y, 70, 25, 6, columnYellow, title, true)
		} else if showMode {
			u.text(w-84, y, 74, 25, 6, mint, u.modeLabel(), true)
		}
		u.fill(margin, y+25, w-2*margin, 1, lineColor)
	}
	if len(p.hits) == 0 || u.status != "" || p.filterError != "" {
		top := y + 30
		u.rounded(margin, top, w-2*margin, 60, bg)
		u.text(margin+6, top+4, w-2*margin-12, 28, 3, status.color, status.title, true)
		u.text(margin+6, top+30, w-2*margin-12, 24, 2, dim, status.hint, true)
		return
	}
	for i, lot := range p.hits[p.scroll:] {
		if i >= a.listingRows() {
			break
		}
		top := y + 27 + i*listingHeight
		if u.compared == &p.hits[p.scroll+i] {
			u.fill(1, top, w-2, listingHeight, selected)
			u.fill(1, top+3, 3, listingHeight-6, mint)
		} else if p.hover && p.hoverRow == i+1 {
			u.fill(1, top, w-2, listingHeight, listingHighlight)
		} else if i%2 == 1 {
			u.fill(1, top, w-2, listingHeight, listingStripe)
		}

		if u.column != nil {
			label, fg := "—", uintptr(dim)
			if v, ok := lot.Roll(*u.column); ok {
				label, fg = u.column.RollText(v), columnYellow
			}
			u.text(w-78, top, 70, listingHeight, 3, fg, label, true)
		}
		u.drawPrice(margin, top, seller-margin-5, listingHeight, fmt.Sprintf("%g", lot.Amount), lot.Currency, white)
		age := "—"
		if !lot.Indexed.IsZero() {
			d := max(0, time.Since(lot.Indexed))
			switch {
			case d < time.Minute:
				age = lang.Text("<1m", "<1 мин")
			case d < time.Hour:
				age = fmt.Sprintf(lang.Text("%dm", "%d мин"), int(d.Minutes()))
			case d < 24*time.Hour:
				age = fmt.Sprintf(lang.Text("%dh", "%d ч"), int(d.Hours()))
			default:
				age = fmt.Sprintf(lang.Text("%dd", "%d дн"), int(d/(24*time.Hour)))
			}
		}
		u.text(listed, top, ageWidth, listingHeight, 2, dim, age, false)
		nameWidth := sellerEnd - seller - 8
		if label, tint := a.sellerLabel(lot.Seller); label != "" {
			u.fill(seller-5, top+6, 2, listingHeight-12, tint)
			u.text(seller, top+2, nameWidth, 20, 3, tint, lot.Seller, false)
			u.text(seller, top+20, nameWidth, 16, 6, tint, label, false)
		} else {
			u.text(seller, top, nameWidth, listingHeight, 5, white, lot.Seller, false)
		}
		if withDPS {
			value := "—"
			if v, ok := lot.PhysicalDPS(); ok {
				value = fmt.Sprintf("%.1f", v)
			}
			u.text(sellerEnd, top, listed-sellerEnd-4, listingHeight, 3, mint, value, true)
		}
	}
	end := min(p.scroll+a.listingRows(), len(p.hits))
	tint := uintptr(dim)
	source := lang.Text("Fetched at ", "Получено в ") + p.offers.PriceTime().Local().Format("15:04:05")
	switch {
	case p.offerError != nil:
		source = status.hint
		tint = status.color
	case a.cancelOffers != nil:
		source = status.title
		tint = status.color
	case p.offers.More():
		source += lang.Text(" · More ↓", " · Ещё лоты ↓")
	}
	u.text(margin, y+28+(end-p.scroll)*listingHeight, w-margin*2, 22, 2, tint, fmt.Sprintf(lang.Text("%d–%d of %d  ·  %s", "%d–%d из %d  ·  %s"), p.scroll+1, end, len(p.hits), source), false)
}

type priceSummary struct {
	unit        string
	low, median float64
	count, peak int
	bins        [12]int
}

// The first offer determines the unit. Never order raw numbers across currencies.
func priceStats(rows []trade.Listing) priceSummary {
	if len(rows) == 0 {
		return priceSummary{}
	}
	unit := rows[0].Currency
	symbol := currencyFor(unit)
	amounts := make([]float64, 0, len(rows))
	for _, lot := range rows {
		if currencyFor(lot.Currency) == symbol {
			amounts = append(amounts, lot.Amount)
		}
	}
	slices.Sort(amounts)
	n := len(amounts)
	summary := priceSummary{unit: unit, count: n, low: amounts[0], median: amounts[(n-1)/2]/2 + amounts[n/2]/2}
	high := amounts[n-1]
	if n >= 3 && high > summary.low {
		for _, amount := range amounts {
			i := min(len(summary.bins)-1, int((amount-summary.low)/(high-summary.low)*float64(len(summary.bins))))
			summary.bins[i]++
			summary.peak = max(summary.peak, summary.bins[i])
		}
	}
	return summary
}

func (a *application) drawPriceSummary() {
	u, p := &a.ui, &a.prices
	tr := u.search.Item.Language.Text
	unit, low, median, count := p.summary.unit, p.summary.low, p.summary.median, p.summary.count
	const top = scopeTop - 46
	u.rounded(margin, top, width-2*margin, 40, panel)
	medianTitle := tr("MEDIAN", "МЕДИАНА")
	if count > 0 && count != len(p.hits) {
		medianTitle += fmt.Sprintf(" · %d", count)
	}
	for i, label := range []string{tr("MIN PRICE", "МИНИМУМ"), medianTitle, tr("LISTINGS", "ЛОТЫ")} {
		x := margin + 12 + i*145
		if i > 0 {
			u.fill(x-12, top+6, 1, 28, lineColor)
		}
		u.text(x, top+2, 128, 18, 6, dim, label, false)
		if count == 0 {
			u.text(x, top+16, 118, 23, 3, dim, "—", false)
			continue
		}
		switch i {
		case 0:
			u.drawPrice(x, top+16, 130, 23, fmt.Sprintf("%g", low), unit, mint)
		case 1:
			u.drawPrice(x, top+16, 130, 23, fmt.Sprintf("%.6g", median), unit, white)
		case 2:
			u.text(x, top+16, 48, 23, 7, white, fmt.Sprint(len(p.hits)), false)
			if p.summary.peak > 0 {
				u.drawDistribution(x+48, top+33, p.summary)
			}
		}
	}
	if count > 0 && p.unfiltered > 0 {
		u.text(330, 76, 120, 18, 6, dim, fmt.Sprintf(tr("All · %g %s", "Все · %g %s"), p.unfiltered, currencyFor(unit).label), false)
	}
}

// Equal-width price buckets, from the cheapest listing to the most expensive.
func (u *overlay) drawDistribution(x, bottom int, summary priceSummary) {
	for i, n := range summary.bins {
		h, tint := 2, uintptr(lineColor)
		if n > 0 {
			h, tint = max(3, 24*n/summary.peak), mint
		}
		u.fill(x+6*i, bottom-h, 4, h, tint)
	}
}

func (a *application) drawEstimate() {
	u, p := &a.ui, &a.prices
	lang := u.search.Item.Language
	if a.priceQuery() == (market.Query{}) {
		return
	}
	if p.quote.Price == 0 {
		note := p.note
		if p.loading {
			note = "GET /ByCategory · " + market.ScoutHost + " · " + elapsedLabel(lang, time.Since(p.quoteStarted))
		} else if !p.quote.Fetched.IsZero() {
			note = lang.Text("No price estimate", "Нет оценки цены")
		}
		if note == "" {
			note = lang.Text("Hover listings for PoE2Scout estimate", "Оценка PoE2Scout при наведении на лоты")
		}
		u.text(margin, 76, 310, 18, 6, dim, note, false)
		return
	}
	u.drawPrice(margin, 76, 108, 18, fmt.Sprintf("%.5g", p.quote.Price), "exalted", 0xffdf80)
	u.text(margin+108, 76, 80, 18, 2, dim, "PoE2Scout", false)
	if len(p.quote.History) > 0 {
		prev := p.quote.History[0]
		change := (p.quote.Price/prev.Price - 1) * 100
		color := uintptr(0x9fd6be)
		if change < 0 {
			color = red
		}
		u.text(margin+190, 76, 125, 18, 2, color, fmt.Sprintf("%+.1f%% · %s", change, prev.Time.Format("02.01")), false)
	}
}
