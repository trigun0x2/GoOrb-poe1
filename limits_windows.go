package main

import (
	"fmt"
	"math"
	"time"

	"github.com/ward-sentry/GoOrb/internal/market"
)

const (
	limitBarHeight  = 32
	limitLineHeight = 24
	limitYellow     = 0xffd857
)

func limitColor(percent int) uintptr {
	switch {
	case percent < 0:
		return dim
	case percent >= 90:
		return red
	case percent >= 70:
		return limitYellow
	default:
		return mint
	}
}

func usage(w market.RateWindow, age time.Duration) int {
	// Server observations are snapshots, not a local count of all requests
	// from this IP. An expired window is unknown until another response.
	if age >= w.Period || w.Limit == 0 {
		return -1
	}
	return int(uint64(w.Used) * 100 / uint64(w.Limit))
}

func limitSummary(s market.RateSnapshot, now time.Time) (string, uintptr) {
	if left := s.RetryUntil.Sub(now); left > 0 {
		return fmt.Sprintf("%.0fs", math.Ceil(left.Seconds())), red
	}
	highest := -1
	for _, w := range s.Windows {
		highest = max(highest, usage(w, now.Sub(s.Observed)))
	}
	if highest < 0 {
		return "—", dim
	}
	return fmt.Sprintf("%d%%", highest), limitColor(highest)
}

func limitPeriod(period time.Duration) string {
	if period%time.Hour == 0 {
		return fmt.Sprintf("%dh", period/time.Hour)
	}
	if period%time.Minute == 0 {
		return fmt.Sprintf("%dm", period/time.Minute)
	}
	return period.String()
}

func (a *application) drawLimits() {
	if a.ui.limitBar == 0 {
		return
	}
	a.drawLimitBar(time.Now(), [3]market.RateSnapshot{
		a.offerClient.Limits(market.RateSearch),
		a.offerClient.Limits(market.RateFetch),
		a.exchange.client.Limits(market.RateExchange),
	})
}

func (a *application) drawLimitBar(now time.Time, snapshots [3]market.RateSnapshot) {
	u := &a.ui
	tr := a.language().Text
	names := [3]string{tr("Search", "Поиск"), tr("Fetch", "Лоты"), tr("Exchange", "Обмен")}
	bottom := u.height() - limitBarHeight
	u.fill(1, bottom, width-2, limitBarHeight-1, panel)
	u.fill(1, bottom, width-2, 1, lineColor)
	u.text(margin, bottom, 92, limitBarHeight, 6, dim, tr("Rate limits", "Лимиты")+"  ⌃", false)
	lines := 0
	for i, s := range snapshots {
		value, fg := limitSummary(s, now)
		x := 108 + i*115
		u.rounded(x, bottom+12, 7, 7, fg)
		u.text(x+12, bottom, 103, limitBarHeight, 6, fg, names[i]+"  "+value, false)
		lines += max(1, len(s.Windows))
	}
	if !u.limitHover || u.edit != 0 || u.drag.row != nil {
		return
	}
	const chrome = 94
	visible := min(lines, max(1, (bottom-titleHeight-chrome)/limitLineHeight))
	u.limitOffset = min(u.limitOffset, lines-visible)
	h := chrome + visible*limitLineHeight
	y := bottom - h
	u.rounded(8, y, width-16, h, lineColor)
	u.rounded(9, y+1, width-18, h-2, dark)
	u.text(22, y+6, 265, 24, 3, white, tr("Request limits", "Лимиты запросов"), false)
	help := tr("Last server response", "Последний ответ сервера")
	if lines > visible {
		help = fmt.Sprintf(tr("Scroll  %d–%d / %d", "Прокрутка  %d–%d / %d"), u.limitOffset+1, u.limitOffset+visible, lines)
	}
	u.text(238, y+6, 212, 24, 6, dim, help, true)
	for i, label := range []string{"< 70%", "70–89%", "≥ 90%", tr("No data", "Нет данных")} {
		x := 22 + i*108
		fg := [4]uintptr{mint, limitYellow, red, dim}[i]
		u.rounded(x, y+38, 8, 8, fg)
		u.text(x+14, y+31, 92, 22, 6, fg, label, false)
	}
	y += 58
	u.fill(21, y, width-42, 1, lineColor)
	y += 5
	line := -u.limitOffset
	for i, s := range snapshots {
		for j := range max(1, len(s.Windows)) {
			line++
			if line <= 0 || line > visible {
				continue
			}
			label, count, period, value := names[i], "—", "—", "—"
			pct := -1
			if len(s.Windows) > 0 {
				w := s.Windows[j]
				label += " · " + w.Rule
				pct = usage(w, now.Sub(s.Observed))
				period = limitPeriod(w.Period)
				if pct >= 0 {
					count = fmt.Sprintf("%d / %d", w.Used, w.Limit)
					value = fmt.Sprintf("%d%%", pct)
				}
			}
			fg := limitColor(pct)
			if len(s.Windows) == 0 && now.Before(s.RetryUntil) {
				value, fg = limitSummary(s, now)
			}
			u.text(22, y, 142, limitLineHeight, 5, white, label, false)
			u.text(165, y, 88, limitLineHeight, 3, fg, count, true)
			u.text(254, y, 70, limitLineHeight, 5, dim, period, true)
			u.fill(331, y+10, 47, 5, lineColor)
			if pct > 0 {
				u.fill(331, y+10, max(1, min(100, pct)*47/100), 5, fg)
			}
			u.text(382, y, 64, limitLineHeight, 6, fg, value, true)
			y += limitLineHeight
		}
	}
	u.text(22, y, width-44, 24, 6, dim, tr("Used / limit per period  ·  Red timer = requests paused", "Использовано / лимит за период  ·  Красный таймер — пауза"), false)
}
