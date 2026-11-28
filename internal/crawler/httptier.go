package crawler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"
	tlsclient "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

// The profile, user agent and header order must describe the same browser:
// a Chrome TLS hello with a Firefox user agent is itself a fingerprint.
// Chrome 154 is the profile measured on 28/11/2026 (docs/medicoes.md).
var (
	chromeProfile   = profiles.Chrome_154
	chromeUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/154.0.0.0 Safari/537.36"
	chromeHeaders   = [][2]string{
		{"sec-ch-ua", `"Chromium";v="154", "Google Chrome";v="154", "Not?A_Brand";v="99"`},
		{"sec-ch-ua-mobile", "?0"},
		{"sec-ch-ua-platform", `"Windows"`},
		{"upgrade-insecure-requests", "1"},
		{"user-agent", chromeUserAgent},
		{"accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"},
		{"sec-fetch-site", "none"},
		{"sec-fetch-mode", "navigate"},
		{"sec-fetch-user", "?1"},
		{"sec-fetch-dest", "document"},
		{"accept-encoding", "gzip, deflate, br, zstd"},
		{"accept-language", "pt-BR,pt;q=0.9,en-US;q=0.8,en;q=0.7"},
		{"priority", "u=0, i"},
	}
)

// httpTier keeps one client per host, so each host has its own cookie
// session, like separate tabs of a real browser profile.
type httpTier struct {
	timeout time.Duration
	maxBody int64

	mu      sync.Mutex
	clients map[string]tlsclient.HttpClient
}

func newHTTPTier(timeout time.Duration, maxBody int64) (*httpTier, error) {
	return &httpTier{timeout: timeout, maxBody: maxBody, clients: map[string]tlsclient.HttpClient{}}, nil
}

func (t *httpTier) client(host string) (tlsclient.HttpClient, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if c, ok := t.clients[host]; ok {
		return c, nil
	}
	c, err := tlsclient.NewHttpClient(tlsclient.NewNoopLogger(),
		tlsclient.WithClientProfile(chromeProfile),
		tlsclient.WithTimeoutMilliseconds(int(t.timeout.Milliseconds())),
		tlsclient.WithCookieJar(tlsclient.NewCookieJar()),
	)
	if err != nil {
		return nil, fmt.Errorf("criar cliente http: %w", err)
	}
	t.clients[host] = c
	return c, nil
}

func (t *httpTier) fetch(ctx context.Context, u *url.URL) (*Page, error) {
	c, err := t.client(u.Hostname())
	if err != nil {
		return nil, err
	}
	req, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	order := make([]string, 0, len(chromeHeaders))
	for _, h := range chromeHeaders {
		req.Header.Set(h[0], h[1])
		order = append(order, h[0])
	}
	req.Header[fhttp.HeaderOrderKey] = order

	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body := fhttp.DecompressBody(resp)
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(io.LimitReader(body, t.maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("ler corpo: %w", err)
	}
	if int64(len(data)) > t.maxBody {
		return nil, fmt.Errorf("página maior que %d bytes", t.maxBody)
	}
	return &Page{
		URL:    resp.Request.URL.String(),
		Status: resp.StatusCode,
		Header: http.Header(resp.Header),
		Body:   data,
	}, nil
}
