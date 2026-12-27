package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
)

const (
	listingAmber = 0xffc475
	listingBlue  = 0x85cbff
	listingGreen = 0x86dfbb
)

type listingStatus struct {
	badge, title, hint string
	color              uintptr
}

func elapsedLabel(lang item.Language, d time.Duration) string {
	s := fmt.Sprintf("%.1f", d.Seconds())
	if lang == item.Russian {
		return strings.Replace(s, ".", ",", 1) + " с"
	}
	return s + " s"
}

func requestLabel(r market.OfferRequest) string {
	if r.Endpoint == market.RateFetch {
		return "GET /fetch"
	}
	return "POST /search"
}

func (a *application) offerProgress(now time.Time) listingStatus {
	lang := a.language()
	tr := lang.Text
	p := &a.prices
	r := p.request
	if r.Started.IsZero() {
		return listingStatus{
			tr("Queued", "В очереди") + " · " + elapsedLabel(lang, now.Sub(p.offerStarted)),
			tr("Waiting in GoOrb", "Ожидание в GoOrb"),
			tr("The request has not been sent yet.", "Запрос ещё не отправлен"), dim,
		}
	}
	stage := tr("Searching", "Поиск")
	hint := tr("Searching with selected filters", "Ищем лоты по фильтрам")
	if r.Endpoint == market.RateFetch {
		stage = tr("Loading", "Загрузка")
		hint = fmt.Sprintf(tr("Listings requested · %d", "Лотов в запросе · %d"), r.Count)
		if p.searchTime > 0 {
			hint += tr("    Search · ", "    Поиск · ") + elapsedLabel(lang, p.searchTime)
		}
	}
	elapsed := now.Sub(r.Started)
	clock := elapsedLabel(lang, elapsed)
	title := requestLabel(r) + " · " + r.Host
	// Pins have no status badge. A refresh with rows uses only the footer.
	if a.parent != nil || len(p.hits) > 0 {
		title = requestLabel(r) + " · " + clock + " · " + r.Host
	}
	color := uintptr(listingBlue)
	if elapsed >= 3*time.Second {
		color = listingAmber
	}
	return listingStatus{stage + " · " + clock, title, hint, color}
}

// Use the column heading strip so cached listings, scroll targets and Compare
// stay in the same place while the warning appears and expires.
func (a *application) drawSearchWarning(y, w int) bool {
	gate := a.offerLimit()
	a.prices.limitShown = !gate.Until.IsZero() && (!gate.Startup || a.cancelOffers == nil)
	if !a.prices.limitShown {
		return false
	}
	u := &a.ui
	tr := a.language().Text
	seconds := max(1, int(math.Ceil(time.Until(gate.Until).Seconds())))
	bg, fg := uintptr(0x392329), uintptr(red)
	label := fmt.Sprintf(tr("Search paused · %d s", "Пауза поиска · %d с"), seconds)
	if gate.Server {
		label = fmt.Sprintf(tr("Server cooldown · %d s", "Пауза сервера · %d с"), seconds)
	} else if gate.Startup {
		bg, fg = 0x362d1b, listingAmber
		label = fmt.Sprintf(tr("Waiting for limits · %d s", "Нет данных о лимитах · %d с"), seconds)
	} else if gate.Safety {
		bg, fg = 0x362d1b, listingAmber
		label = fmt.Sprintf(tr("Safety pause · %d s", "Защитная пауза · %d с"), seconds)
	}
	u.fill(1, y, w-2, 26, bg)
	u.rounded(10, y+10, 7, 7, fg)
	u.text(24, y, w-36, 26, 2, fg, label, false)
	return true
}

func (a *application) listingStatus() listingStatus {
	p := &a.prices
	tr := a.language().Text
	gate := a.offerLimit()
	switch {
	case !a.ui.search.HasTradeName():
		return listingStatus{tr("Unknown name", "Нет перевода"), tr("Item name not found in the catalogue", "Название не найдено в справочнике"), tr("Copy the item from the English client to search.", "Для поиска скопируй предмет из английского клиента"), listingAmber}
	case a.ui.status != "":
		return listingStatus{"GoOrb", a.ui.status, "", white}
	case p.filterError != "":
		return listingStatus{tr("Check filters", "Проверь фильтры"), p.filterError, tr("Correct the value and hover again.", "Исправь значение и наведи курсор снова"), red}
	case a.demo:
		return listingStatus{tr("Demo", "Демо"), tr("Search is disabled in demo mode", "Поиск в деморежиме отключён"), tr("Sample item · no network requests", "Демонстрационный предмет · без сетевых запросов"), dim}
	case !a.remoteOffers():
		return listingStatus{tr("Search off", "Поиск выключен"), tr("Seller prices are unavailable", "Цены продавцов не загружаются"), tr("No listing source configured. Open Trade ↗ in your browser.", "Источник не задан. Открой лоты в браузере через «Трейд» ↗"), listingAmber}
	case a.cancelOffers != nil:
		return a.offerProgress(time.Now())
	case gate.Startup:
		return listingStatus{tr("Waiting", "Пауза"), tr("No rate limits reported yet", "Сервер ещё не сообщил лимиты"), tr("Hover again after the countdown.", "После паузы наведи курсор снова"), listingAmber}
	case gate.Safety:
		return listingStatus{tr("Near limit", "Близко к лимиту"), tr("Keeping one request in reserve", "Оставляем один запрос в запасе"), tr("After the pause, hover again or click Refresh.", "После паузы наведи курсор снова или нажми «Обновить»"), listingAmber}
	case !gate.Until.IsZero():
		return listingStatus{tr("Rate limit", "Лимит запросов"), tr("Taking a break", "Дай трейду остыть"), tr("Wait for the countdown to finish.", "Дождись окончания отсчёта"), red}
	case p.blockedHover && p.link == "":
		return listingStatus{tr("Ready", "Готов к поиску"), tr("Search available again", "Поиск снова доступен"), tr("Hover again or click Refresh.", "Наведи курсор снова или нажми «Обновить»"), dim}
	case p.offerError != nil:
		switch {
		case errors.Is(p.offerError, context.DeadlineExceeded) && !p.request.Started.IsZero():
			return listingStatus{tr("Timed out", "Тайм-аут"), requestLabel(p.request) + " · " + p.request.Host, tr("No response in time. Click Refresh to retry.", "Ответ не пришёл вовремя. Нажми «Обновить»"), red}
		case errors.Is(p.offerError, market.ErrQueueBusy):
			return listingStatus{tr("Busy", "Занято"), tr("Another price check is in progress", "Другая проверка ещё выполняется"), tr("Hover again or click Refresh.", "Наведи курсор снова или нажми «Обновить»"), listingAmber}
		case errors.Is(p.offerError, market.ErrLimited):
			return listingStatus{tr("Retry", "Повторить"), tr("Search available again", "Поиск снова доступен"), tr("Click Refresh to try again.", "Нажми «Обновить», чтобы повторить"), dim}
		case errors.Is(p.offerError, market.ErrDenied):
			return listingStatus{tr("Access denied", "Нет доступа"), tr("The trade service denied the request", "Сервис отклонил запрос"), a.sessionHint(tr("Open Trade ↗ in your browser.", "Открой лоты в браузере через «Трейд» ↗")), red}
		}
		if failed, ok := errors.AsType[*market.StatusError](p.offerError); ok {
			message := failed.Message
			if message == "" {
				message = tr("The trade site returned an error", "Сайт торговли вернул ошибку")
			}
			hint := tr("Click Refresh to try again.", "Нажми «Обновить», чтобы повторить")
			if failed.Code < 500 {
				hint = a.sessionHint(hint)
			}
			return listingStatus{fmt.Sprintf("HTTP %d", failed.Code), message, hint, red}
		}
		if a.parent != nil {
			return listingStatus{tr("Loading failed", "Ошибка загрузки"), tr("Could not update prices", "Не удалось обновить цены"), tr("Click Refresh to try again.", "Нажми «Обновить», чтобы повторить"), red}
		}
		if p.offers.More() && !p.nextOffers().Pending() {
			return listingStatus{tr("Loading failed", "Ошибка загрузки"), tr("Could not load prices", "Не удалось загрузить цены"), tr("Scroll down to retry.", "Прокрути вниз, чтобы повторить"), red}
		}
		return listingStatus{tr("Loading failed", "Ошибка загрузки"), tr("Could not load listings", "Не удалось получить лоты"), tr("Move the cursor away and hover again to retry.", "Уведи курсор и наведи снова для повтора"), red}
	case p.link == "":
		if p.hover {
			return listingStatus{tr("Starting soon", "Перед поиском"), tr("Keep the cursor here to search", "Курсор в зоне поиска"), tr("Search starts after 0.4 seconds.", "Через 0,4 с начнётся поиск лотов"), listingBlue}
		}
		hint := tr("After 0.4 seconds, GoOrb will search using your filters.", "Через 0,4 с запросим лоты по выбранным свойствам")
		if a.cfg.ListingsURL == market.TradeURL {
			hint = tr("After 0.4 s, filters are sent to pathofexile.com", "Через 0,4 с отправим фильтры на pathofexile.com")
		}
		return listingStatus{tr("Ready", "Готов к поиску"), tr("Hover here to search", "Наведи курсор сюда для поиска"), hint, dim}
	case len(p.hits) == 0 && len(p.offers.Rows) > 0:
		hint := tr("Widen the local ranges.", "Расширь локальные диапазоны")
		if p.offers.More() {
			hint = tr("Scroll down to load more.", "Прокрути вниз для загрузки следующих")
		}
		return listingStatus{tr("Local", "Локально"), tr("No matches in loaded listings", "Среди загруженных лотов совпадений нет"), hint, listingAmber}
	case len(p.hits) == 0 && p.offers.More():
		return listingStatus{tr("Unavailable", "Лоты сняты"), tr("These listings are no longer available", "Эти объявления уже недоступны"), tr("Scroll down to load more.", "Прокрути вниз для загрузки следующих"), listingAmber}
	}
	if p.cached || !p.offers.Fresh() {
		return listingStatus{fmt.Sprintf(tr("Cached · %d", "Кеш · %d"), len(p.hits)), tr("No matches in the cache", "В кеше нет совпадений"), tr("Last search at ", "Последний поиск в ") + p.offers.Fetched.Local().Format("15:04:05"), dim}
	}
	if len(p.hits) == 0 {
		if a.parent != nil {
			return listingStatus{tr("No listings", "Нет лотов"), tr("No matching listings found", "Поиск завершён, совпадений нет"), tr("Refresh or unpin to edit the filters.", "Обнови список или открепи окно, чтобы изменить фильтры"), dim}
		}
		return listingStatus{tr("No listings", "Нет лотов"), tr("No matching listings found", "Поиск завершён, совпадений нет"), tr("Try a wider range or remove a filter.", "Попробуй расширить диапазон или снять фильтр"), dim}
	}
	return listingStatus{fmt.Sprintf(tr("Loaded · %d", "Загружено · %d"), len(p.hits)), "", "", listingGreen}
}

func (a *application) sessionHint(public string) string {
	root, tr := a.root(), a.language().Text
	switch {
	case !root.leagues.IsPrivate(a.leagues.Name()):
		return public
	case root.hasSession:
		return tr("Your POESESSID may have expired. Update it in Settings.", "POESESSID мог устареть. Обнови его в настройках")
	}
	return tr("Private league: add POESESSID in Settings, Trade league.", "Частная лига: добавь POESESSID в настройках лиги")
}
