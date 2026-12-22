package desktop

import "github.com/ward-sentry/GoOrb/internal/config"

var cacheSettings = [...]struct {
	en, ru, detail, detailRU string
	flag                     func(*config.DisabledCaches) *bool
}{
	{"Trade · Search", "Trade · Поиск", "Request a new list of listing IDs.", "Заново получать список ID объявлений.", func(c *config.DisabledCaches) *bool { return &c.Search }},
	{"Trade · Fetch", "Trade · Данные лотов", "Reload prices and item details for the IDs.", "Заново загружать цены и свойства найденных вещей.", func(c *config.DisabledCaches) *bool { return &c.Fetch }},
	{"PoE2Scout", "PoE2Scout", "Request a fresh price estimate.", "Заново получать оценку цены предмета.", func(c *config.DisabledCaches) *bool { return &c.Scout }},
	{"Currency Exchange", "Обмен валют", "Reload the last completed hour. Manual rates stay saved.", "Обновлять данные за прошедший час. Ручные курсы сохраняются.", func(c *config.DisabledCaches) *bool { return &c.Exchange }},
}

func (a *application) drawCacheSettings() {
	s := &a.settings
	d, u := s.list, &s.canvas
	tr := a.language().Text
	u.text(margin, 43, settingsWidth-2*margin, 32, 1, gold, tr("Cache", "Кеш"), false)
	u.text(margin, 80, settingsWidth-2*margin, 26, 3, white, tr("Check the sources you want to disable caching for.", "Отметьте источники, для которых нужно отключить кеш."), false)
	for i, c := range d.choices {
		y := d.top + i*d.rowHeight()
		bg := uintptr(panel)
		if i == d.index {
			bg = 0x293742
			u.fill(17, y, 3, 71, mint)
		}
		u.fill(20, y, settingsWidth-40, 71, bg)
		u.text(34, y+8, 430, 26, 0, white, c.label, false)
		entry := cacheSettings[i]
		u.text(34, y+34, settingsWidth-72, 27, 2, dim, tr(entry.detail, entry.detailRU), false)
		u.rounded(settingsWidth-59, y+11, 20, 20, lineColor)
		u.rounded(settingsWidth-58, y+12, 18, 18, dark)
		if c.selected {
			u.text(settingsWidth-60, y+10, 22, 22, symbolFont, mint, "✓", true)
		}
	}
	u.text(margin, 438, settingsWidth-2*margin, 28, 3, gold, tr("More requests can trigger rate limits sooner.", "Чем больше запросов, тем быстрее расходуется лимит."), false)
	u.text(margin, 468, settingsWidth-2*margin, 28, 2, dim, tr("Rate limit protection stays on. Changes are saved automatically.", "Защита от лимитов активна. Изменения сохраняются автоматически."), false)
}
