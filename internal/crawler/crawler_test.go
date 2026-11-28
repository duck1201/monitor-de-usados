package crawler

import (
	"compress/gzip"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/storage"
)

// fakeClock advances only when the crawler sleeps, and records each sleep.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sleeps = append(c.sleeps, d)
	c.now = c.now.Add(d)
	return nil
}

func (c *fakeClock) lastSleep(t *testing.T) time.Duration {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.sleeps) == 0 {
		t.Fatal("crawler never slept")
	}
	return c.sleeps[len(c.sleeps)-1]
}

func (c *fakeClock) sleepCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sleeps)
}

const minInterval = 2 * time.Second

func newTestCrawler(t *testing.T, clock *fakeClock, store HostStore) *Crawler {
	t.Helper()
	c, err := New(Config{
		MinInterval: minInterval,
		MaxInterval: time.Hour,
		Clock:       clock,
		Rand:        func() float64 { return 0.5 }, // no jitter: exact waits
		Store:       store,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// scripted serves one status (and optional body/header) per request, in order.
type scripted struct {
	mu    sync.Mutex
	steps []step
	seen  []*http.Request
}

type step struct {
	status int
	body   string
	header map[string]string
}

func (s *scripted) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.seen = append(s.seen, r.Clone(context.Background()))
	st := step{status: http.StatusOK, body: "<html>ok</html>"}
	if len(s.steps) > 0 {
		st, s.steps = s.steps[0], s.steps[1:]
	}
	s.mu.Unlock()
	for k, v := range st.header {
		w.Header().Set(k, v)
	}
	w.WriteHeader(st.status)
	_, _ = w.Write([]byte(st.body))
}

func serve(t *testing.T, h http.Handler) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestFetchReturnsPageAndSendsChromeHeaders(t *testing.T) {
	s := &scripted{steps: []step{{status: 200, body: "<html>olá</html>"}}}
	url := serve(t, s)
	c := newTestCrawler(t, newFakeClock(), nil)

	page, err := c.Fetch(context.Background(), url+"/busca")
	if err != nil {
		t.Fatal(err)
	}
	if page.Status != 200 || string(page.Body) != "<html>olá</html>" || page.Tier != TierHTTP {
		t.Fatalf("page = %+v", page)
	}
	if ua := s.seen[0].Header.Get("User-Agent"); ua != chromeUserAgent {
		t.Fatalf("user-agent = %q", ua)
	}
	if al := s.seen[0].Header.Get("Accept-Language"); al == "" {
		t.Fatal("accept-language missing")
	}
}

func TestFetchDecompressesGzip(t *testing.T) {
	url := serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		_, _ = gz.Write([]byte("<html>comprimido</html>"))
		_ = gz.Close()
	}))
	c := newTestCrawler(t, newFakeClock(), nil)
	page, err := c.Fetch(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	if string(page.Body) != "<html>comprimido</html>" {
		t.Fatalf("body = %q", page.Body)
	}
}

func TestSecondRequestToSameHostWaitsMinInterval(t *testing.T) {
	url := serve(t, &scripted{})
	clock := newFakeClock()
	c := newTestCrawler(t, clock, nil)

	for i := 0; i < 2; i++ {
		if _, err := c.Fetch(context.Background(), url); err != nil {
			t.Fatal(err)
		}
	}
	if clock.sleepCount() != 1 {
		t.Fatalf("sleeps = %d, want 1 (only before the 2nd request)", clock.sleepCount())
	}
	if got := clock.lastSleep(t); got != minInterval {
		t.Fatalf("wait = %s, want %s", got, minInterval)
	}
}

func TestJitterSpreadsTheWait(t *testing.T) {
	url := serve(t, &scripted{})
	clock := newFakeClock()
	c, err := New(Config{MinInterval: 10 * time.Second, Jitter: 0.3, Clock: clock, Rand: func() float64 { return 0 }})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := c.Fetch(context.Background(), url); err != nil {
			t.Fatal(err)
		}
	}
	if got := clock.lastSleep(t); got != 7*time.Second {
		t.Fatalf("wait = %s, want 7s (10s − 30%%)", got)
	}
}

func TestBlockDoublesIntervalAndRecoversGradually(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			url := serve(t, &scripted{steps: []step{{status: status}, {status: status}, {status: 200}, {status: 200}}})
			clock := newFakeClock()
			c := newTestCrawler(t, clock, nil)
			ctx := context.Background()

			_, err := c.Fetch(ctx, url)
			var be *BlockedError
			if !errors.As(err, &be) || !errors.Is(err, ErrBlocked) || errors.Is(err, ErrChallenge) {
				t.Fatalf("err = %v, want plain BlockedError", err)
			}
			if be.Status != status {
				t.Fatalf("status = %d", be.Status)
			}

			if _, err := c.Fetch(ctx, url); !errors.Is(err, ErrBlocked) {
				t.Fatalf("2nd err = %v", err)
			}
			if got := clock.lastSleep(t); got != 2*minInterval {
				t.Fatalf("wait after 1st block = %s, want %s", got, 2*minInterval)
			}

			if _, err := c.Fetch(ctx, url); err != nil {
				t.Fatal(err)
			}
			if got := clock.lastSleep(t); got != 4*minInterval {
				t.Fatalf("wait after 2nd block = %s, want %s", got, 4*minInterval)
			}

			if _, err := c.Fetch(ctx, url); err != nil {
				t.Fatal(err)
			}
			if got := clock.lastSleep(t); got != 3*minInterval {
				t.Fatalf("wait after one success = %s, want %s (¾ of 8s)", got, 3*minInterval)
			}
		})
	}
}

func TestBackOffNeverExceedsMax(t *testing.T) {
	url := serve(t, &scripted{steps: []step{{status: 429}, {status: 429}, {status: 429}, {status: 200}}})
	clock := newFakeClock()
	c, err := New(Config{MinInterval: time.Second, MaxInterval: 3 * time.Second, Clock: clock, Rand: func() float64 { return 0.5 }})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		_, _ = c.Fetch(context.Background(), url)
	}
	if got := clock.lastSleep(t); got != 3*time.Second {
		t.Fatalf("wait = %s, want cap 3s", got)
	}
}

func TestRetryAfterLongerThanBackOffIsHonored(t *testing.T) {
	url := serve(t, &scripted{steps: []step{{status: 429, header: map[string]string{"Retry-After": "60"}}, {status: 200}}})
	clock := newFakeClock()
	c := newTestCrawler(t, clock, nil)
	_, _ = c.Fetch(context.Background(), url)
	if _, err := c.Fetch(context.Background(), url); err != nil {
		t.Fatal(err)
	}
	if got := clock.lastSleep(t); got != time.Minute {
		t.Fatalf("wait = %s, want 1m from Retry-After", got)
	}
}

func TestChallengeWithStatus200IsBlocked(t *testing.T) {
	body := `<html><head><title>Just a moment...</title></head><body><script>window._cf_chl_opt={}</script></body></html>`
	url := serve(t, &scripted{steps: []step{{status: 200, body: body}, {status: 200}}})
	clock := newFakeClock()
	c := newTestCrawler(t, clock, nil)

	page, err := c.Fetch(context.Background(), url)
	var be *BlockedError
	if !errors.As(err, &be) || !errors.Is(err, ErrChallenge) || !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v, want challenge", err)
	}
	if be.Challenge != "Cloudflare" || be.Status != 200 {
		t.Fatalf("blocked = %+v", be)
	}
	if page == nil || page.Status != 200 {
		t.Fatal("challenge page must still be returned for diagnosis")
	}
	if _, err := c.Fetch(context.Background(), url); err != nil {
		t.Fatal(err)
	}
	if got := clock.lastSleep(t); got != 2*minInterval {
		t.Fatalf("wait = %s, want doubled %s", got, 2*minInterval)
	}
}

func TestOtherStatusIsErrorWithoutBackOff(t *testing.T) {
	url := serve(t, &scripted{steps: []step{{status: 404}, {status: 200}}})
	clock := newFakeClock()
	c := newTestCrawler(t, clock, nil)

	_, err := c.Fetch(context.Background(), url)
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 404 || errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v, want StatusError 404", err)
	}
	if _, err := c.Fetch(context.Background(), url); err != nil {
		t.Fatal(err)
	}
	if got := clock.lastSleep(t); got != minInterval {
		t.Fatalf("wait = %s, want unchanged %s", got, minInterval)
	}
}

func TestCookiesPersistWithinHost(t *testing.T) {
	var got []string
	var mu sync.Mutex
	url := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if ck, err := r.Cookie("sess"); err == nil {
			got = append(got, ck.Value)
		} else {
			got = append(got, "")
		}
		mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "sess", Value: "abc", Path: "/"})
		_, _ = w.Write([]byte("<html></html>"))
	}))
	c := newTestCrawler(t, newFakeClock(), nil)
	for i := 0; i < 2; i++ {
		if _, err := c.Fetch(context.Background(), url+"/p"); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 || got[0] != "" || got[1] != "abc" {
		t.Fatalf("cookies seen = %q, want [\"\" \"abc\"]", got)
	}
}

func TestHostsAreIndependent(t *testing.T) {
	blocked := serve(t, &scripted{steps: []step{{status: 429}}})
	// A second host name for a separate server: 127.0.0.1 vs localhost.
	other := httptest.NewServer(&scripted{})
	t.Cleanup(other.Close)
	_, port, err := net.SplitHostPort(other.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	otherURL := "http://localhost:" + port

	clock := newFakeClock()
	c := newTestCrawler(t, clock, nil)
	_, _ = c.Fetch(context.Background(), blocked)
	if _, err := c.Fetch(context.Background(), otherURL); err != nil {
		t.Fatal(err)
	}
	if clock.sleepCount() != 0 {
		t.Fatalf("other host waited %v; a block must only slow its own host", clock.sleeps)
	}
}

func TestStateSurvivesRestartThroughStorage(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "usados.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	url := serve(t, &scripted{steps: []step{{status: 429}, {status: 200}}})
	clock := newFakeClock()
	first := newTestCrawler(t, clock, db)
	_, _ = first.Fetch(ctx, url)

	host := "127.0.0.1"
	s, ok, err := db.HostState(ctx, host)
	if err != nil || !ok {
		t.Fatalf("state not saved: ok=%v err=%v", ok, err)
	}
	if s.LastStatus != 429 || s.Interval != 2*minInterval || s.BlockedUntil.IsZero() {
		t.Fatalf("saved state = %+v", s)
	}

	// A fresh process must honor the back-off it inherited.
	second := newTestCrawler(t, clock, db)
	if _, err := second.Fetch(ctx, url); err != nil {
		t.Fatal(err)
	}
	if got := clock.lastSleep(t); got != 2*minInterval {
		t.Fatalf("wait after restart = %s, want %s", got, 2*minInterval)
	}
	s, _, _ = db.HostState(ctx, host)
	if !s.BlockedUntil.IsZero() || s.LastStatus != 200 {
		t.Fatalf("state after recovery = %+v", s)
	}
}

func TestHostMarkedBrowserFailsWithoutThatTier(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "usados.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.SaveHostState(ctx, storage.HostState{
		Host: "127.0.0.1", Tier: "browser", Interval: minInterval, UpdatedAt: newFakeClock().Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	url := serve(t, &scripted{})
	c := newTestCrawler(t, newFakeClock(), db)
	if _, err := c.Fetch(ctx, url); !errors.Is(err, ErrTierUnavailable) {
		t.Fatalf("err = %v, want ErrTierUnavailable", err)
	}
}

func TestDetectChallengeIgnoresRealPages(t *testing.T) {
	// Real pages that carry generic markers (Cloudflare's passive script,
	// recaptcha on login forms) must not count as challenges.
	pages, err := filepath.Glob("../../testdata/pages/*.html")
	if err != nil || len(pages) == 0 {
		t.Fatalf("no real pages found: %v", err)
	}
	for _, p := range pages {
		body, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if v := DetectChallenge(body); v != "" {
			t.Errorf("%s: detected %s challenge on a real page", filepath.Base(p), v)
		}
	}
}

func TestDetectChallengeSignatures(t *testing.T) {
	cases := map[string]string{
		`<script>window._cf_chl_opt={cvId:'3'}</script>`:                          "Cloudflare",
		`<title>Just a moment...</title>`:                                         "Cloudflare",
		`<title>Attention Required! | Cloudflare</title>`:                         "Cloudflare",
		`<script src="https://ct.captcha-delivery.com/c.js"></script>`:            "DataDome",
		`<div id="px-captcha"></div>`:                                             "PerimeterX",
		`<script src="/cdn-cgi/challenge-platform/scripts/jsd/main.js"></script>`: "",
	}
	for body, want := range cases {
		if got := DetectChallenge([]byte(body)); got != want {
			t.Errorf("DetectChallenge(%q) = %q, want %q", body, got, want)
		}
	}
}
