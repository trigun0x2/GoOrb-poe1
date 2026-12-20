package desktop

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
)

func networkTime(d time.Duration) string {
	switch {
	case d <= 0:
		return "-"
	case d < time.Millisecond:
		return "<1 ms"
	default:
		return fmt.Sprintf("%d ms", d.Round(time.Millisecond).Milliseconds())
	}
}

func diagnosticsPage(base string, sample market.RequestTiming, err error, lang item.Language) string {
	tr := lang.Text
	var b strings.Builder
	line := func(s string) { b.WriteString("  " + s + "\n") }
	u, _ := url.Parse(base)
	host, service := "", "SERVER"
	if u != nil {
		host = strings.Map(func(ch rune) rune {
			if !unicode.IsPrint(ch) {
				return -1
			}
			return ch
		}, u.Host)
		if strings.EqualFold(u.Hostname(), "www.pathofexile.com") {
			service = "GGG"
		}
	}
	line(fmt.Sprintf("GOORB   /   PING TRADE     %.42s", host))
	line(strings.Repeat("─", 67))
	if sample.At.IsZero() {
		switch {
		case errors.Is(err, market.ErrLimited):
			line(tr("Rate limit pause. No request sent.", "Пауза из-за лимита. Запрос не отправлен."))
		case errors.Is(err, market.ErrQueueBusy):
			line(tr("Trade is busy. No request sent.", "Трейд занят другой проверкой. Запрос не отправлен."))
		default:
			line(tr("Could not start the test. No request sent.", "Не удалось начать проверку. Запрос не отправлен."))
		}
	} else {
		line("Stage              │       Ping │ Speed │ Reason")
		line("───────────────────┼────────────┼───────┼────────────────────────")
		drawTiming(&b, sample, service, lang)
		line(strings.Repeat("─", 67))
		line(tr("PC = local work, NET = network, ? = possible cause.", "PC — компьютер, NET — сеть, ? — возможная причина."))
	}
	line(tr("[0 / Esc] Close", "[0 / Esc] Закрыть"))
	return b.String()
}

// Thresholds describe elapsed time, not proof of where a fault occurred.
func drawTiming(b *strings.Builder, s market.RequestTiming, service string, lang item.Language) {
	tr := lang.Text
	fmt.Fprintf(b, "  POST /search    %s    %s %s\n", s.At.Format("15:04:05"), s.Protocol, s.Family)
	row := func(stage string, d time.Duration, speed, reason string) {
		fmt.Fprintf(b, "  %-18s │ %10s │ %-5s │ %s\n", stage, networkTime(d), speed, reason)
	}
	phase := func(name string, d time.Duration, warn, slow int64, cause string) {
		switch {
		case d <= 0:
			row(name, d, "-", "-")
		case d.Milliseconds() >= slow:
			row(name, d, "SLOW", cause)
		case d.Milliseconds() >= warn:
			row(name, d, "WARN", cause)
		default:
			row(name, d, "OK", "-")
		}
	}
	phase("DNS lookup", s.DNS, 100, 300, "DNS / NET?")
	phase("TCP connect", s.TCP, 100, 300, "NET?")
	phase("TLS handshake", s.TLS, 200, 600, "NET / "+service+"?")
	wait := service + "?"
	if s.TCP == 0 || s.TCP >= 100*time.Millisecond || s.TLS >= 200*time.Millisecond {
		wait = "NET / " + service + "?"
	}
	phase("First byte", s.Wait, 500, 1500, wait)
	phase("Download", s.Download, 150, 600, "NET / "+service+"?")
	phase("GoOrb local", s.Local, 50, 200, "YOUR PC")
	if !s.OK {
		cause := "NET / " + service + "?"
		switch s.Status {
		case 0:
		case 200:
			cause = tr("Incomplete response", "Ошибка чтения ответа")
		case 429:
			cause = service + tr(" · HTTP 429 · limit", " · HTTP 429 · лимит")
		default:
			cause = fmt.Sprintf("%s · HTTP %d", service, s.Status)
		}
		row("HTTP request", s.Total, "FAIL", cause)
	} else {
		phase("Total", s.Total+s.Local, 800, 2000, tr("See stages above", "См. этапы выше"))
	}
}
