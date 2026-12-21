package market

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
)

func TestRefreshTradeStats(t *testing.T) {
	dir := t.TempDir()
	defer item.SetTradeStats(nil)
	var body strings.Builder
	body.WriteString(`{"result":[{"entries":[{"id":"explicit.stat_3299347043","text":"# to maximum Life"},{"id":"implicit.stat_3299347043","text":"# to maximum Life"},{"id":"explicit.stat_4248928173","text":"#% increased Strength and Dexterity"},{"id":"explicit.stat_42|7","text":"Option"}`)
	for i := 1000; i < 2000; i++ {
		fmt.Fprintf(&body, `,{"id":"explicit.stat_%d","text":"Test"}`, i)
	}
	body.WriteString(`]}]}`)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		requests := 0
		c := stub(body.String(), func(req *http.Request) {
			requests++
			if req.Method != "GET" || req.URL.String() != TradeURL+"/data/stats" || req.Body != nil {
				t.Error(req)
			}
		})
		go c.MaintainStats(ctx, dir)
		time.Sleep(time.Minute)
		synctest.Wait()
		path := filepath.Join(dir, "trade-stats.json")
		cache := loadStats(path, time.Now())
		if requests != 1 || len(cache.Arity) != 1003 || cache.Arity["explicit.stat_4248928173"] != 1 {
			t.Fatal(requests, len(cache.Arity))
		}
		cancel()
		synctest.Wait()
		go c.MaintainStats(t.Context(), dir)
		time.Sleep(5 * time.Hour)
		synctest.Wait()
		if requests != 1 {
			t.Fatal("fresh cache reloaded over HTTP")
		}
		c.http.Transport = stub(`{"result":[]}`, func(*http.Request) { requests++ }).http.Transport
		time.Sleep(time.Hour)
		synctest.Wait()
		if requests != 2 || !loadStats(path, time.Now()).Updated.Equal(cache.Updated) {
			t.Fatal("failed refresh replaced cache", requests)
		}
		if loadStats(path, cache.Updated.Add(maxStatsAge)).Arity != nil {
			t.Fatal("expired cache used")
		}
	})
}
