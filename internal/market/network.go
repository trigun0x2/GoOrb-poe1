package market

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/ward-sentry/GoOrb/internal/item"
	"github.com/ward-sentry/GoOrb/internal/trade"
)

// Only timings and connection properties leave the request. In particular,
// never retain a URL, a peer address, headers or a raw transport error.
type RequestTiming struct {
	At                                   time.Time
	DNS, TCP, TLS, Wait, Download, Total time.Duration
	Local                                time.Duration
	Protocol, Family                     string
	OK                                   bool
	Status                               int
}

type requestTrace struct {
	mu                   sync.Mutex
	sample               RequestTiming
	dns, handshake, sent time.Time
	connects             map[string]time.Time
}

func (t *requestTrace) hooks() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.dns = time.Now()
		},
		DNSDone: func(httptrace.DNSDoneInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if !t.dns.IsZero() {
				t.sample.DNS = time.Since(t.dns)
			}
		},
		ConnectStart: func(network, addr string) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if t.connects == nil {
				t.connects = make(map[string]time.Time)
			}
			t.connects[network+addr] = time.Now()
		},
		ConnectDone: func(network, addr string, err error) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if start, ok := t.connects[network+addr]; ok && (err == nil || t.sample.TCP == 0) {
				t.sample.TCP = time.Since(start)
			}
			delete(t.connects, network+addr)
		},
		TLSHandshakeStart: func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.handshake = time.Now()
		},
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if !t.handshake.IsZero() {
				t.sample.TLS = time.Since(t.handshake)
			}
		},
		GotConn: func(info httptrace.GotConnInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if addr, ok := info.Conn.RemoteAddr().(*net.TCPAddr); ok {
				t.sample.Family = "IPv6"
				if addr.IP.To4() != nil {
					t.sample.Family = "IPv4"
				}
			}
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			if info.Err == nil {
				t.sent = time.Now()
			}
		},
		GotFirstResponseByte: func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if !t.sent.IsZero() {
				t.sample.Wait = time.Since(t.sent)
			}
		},
	}
}

// PingTrade runs one search on a fresh connection, using the normal queue,
// cookie jar and limits. It never requests listing details or reads item history.
func (c *Client) PingTrade(ctx context.Context, base, league string) (RequestTiming, error) {
	search := trade.New(item.Item{Class: "Rings", Base: "Ruby Ring", Rarity: "Normal"})
	search.SameBase = true
	payload, err := search.Payload()
	if err != nil {
		return RequestTiming{}, err
	}
	var sample RequestTiming
	_, err = c.searchOffers(ctx, base, league, payload, requestPolicy{ping: &sample}, false)
	sample.OK = err == nil
	return sample, err
}

// A separate pool makes DNS, TCP and TLS observable without closing the
// connections used by regular price checks.
func (c *Client) pingClient() http.Client {
	client := c.http
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	if tr, ok := transport.(*http.Transport); ok {
		client.Transport = tr.Clone()
	}
	return client
}

func (sample *RequestTiming) send(client *http.Client, req *http.Request) (*http.Response, error) {
	trace := &requestTrace{}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace.hooks()))
	start := time.Now()
	resp, err := client.Do(req)
	end := time.Now()
	trace.mu.Lock()
	*sample = trace.sample
	trace.mu.Unlock()
	sample.At, sample.Total = end, end.Sub(start)
	if resp != nil {
		sample.Status, sample.Protocol = resp.StatusCode, resp.Proto
	}
	return resp, err
}
