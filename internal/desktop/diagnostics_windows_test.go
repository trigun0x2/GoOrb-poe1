package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/market"
)

func TestDiagnosticsPage(t *testing.T) {
	sample := market.RequestTiming{
		At: time.Now(), Status: 200, OK: true, Protocol: "HTTP/2.0", Family: "IPv4",
		DNS: 124 * time.Millisecond, TCP: 36 * time.Millisecond, TLS: 54 * time.Millisecond,
		Wait: 1700 * time.Millisecond, Download: 7 * time.Millisecond, Local: 240 * time.Millisecond, Total: 1921 * time.Millisecond,
	}
	page := diagnosticsPage(market.TradeURL, sample, nil, item.English)
	for _, text := range []string{"PING TRADE", "POST /search", "Stage", "Ping", "Speed", "Reason", "124 ms │ WARN", "36 ms │ OK", "1700 ms │ SLOW  │ GGG?", "240 ms │ SLOW  │ YOUR PC"} {
		if !strings.Contains(page, text) {
			t.Fatal(text, page)
		}
	}
	for _, text := range []string{"/fetch", "Median", "[1]", "Ctrl+D"} {
		if strings.Contains(page, text) {
			t.Fatal(text, page)
		}
	}
	sample.Status, sample.OK = 429, false
	if s := diagnosticsPage(market.TradeURL, sample, market.ErrLimited, item.Russian); !strings.Contains(s, "FAIL  │ GGG · HTTP 429") {
		t.Fatal(s)
	}
	if s := diagnosticsPage(market.TradeURL, market.RequestTiming{}, market.ErrLimited, item.Russian); !strings.Contains(s, "Запрос не отправлен") || strings.Contains(s, "DNS lookup") {
		t.Fatal(s)
	}
	if s := diagnosticsPage("https://trade.example/api", sample, market.ErrLimited, item.English); strings.Contains(s, "GGG") || !strings.Contains(s, "SERVER · HTTP 429") {
		t.Fatal(s)
	}
}
