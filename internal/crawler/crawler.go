// Package crawler downloads pages: tiers, per-host pacing, sessions,
// back-off and challenge detection. Sources only see Fetcher.
package crawler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/storage"
)

// Tier is how a page is downloaded.
type Tier string

// Tiers, cheapest first.
const (
	TierHTTP    Tier = "http"
	TierBrowser Tier = "browser"
)

// Page is a downloaded page.
type Page struct {
	URL    string
	Status int
	Header http.Header
	Body   []byte
	Tier   Tier
}

// Fetcher is what sources depend on.
type Fetcher interface {
	Fetch(ctx context.Context, rawURL string) (*Page, error)
}

// Sentinel errors; match with errors.Is.
var (
	// ErrBlocked: the host refused us (403/429) or served a challenge.
	ErrBlocked = errors.New("host bloqueou o pedido")
	// ErrChallenge: an anti-bot page, often with status 200.
	ErrChallenge = errors.New("página de desafio anti-bot")
	// ErrTierUnavailable: the host needs a tier this build does not have.
	ErrTierUnavailable = errors.New("nível do crawler indisponível")
)

// BlockedError describes a refusal by the host.
type BlockedError struct {
	Host      string
	Status    int
	Challenge string // vendor name when a challenge page was detected
	Interval  time.Duration
}

func (e *BlockedError) Error() string {
	if e.Challenge != "" {
		return fmt.Sprintf("%s: desafio %s (status %d); próximo pedido em %s", e.Host, e.Challenge, e.Status, e.Interval)
	}
	return fmt.Sprintf("%s: bloqueado com status %d; próximo pedido em %s", e.Host, e.Status, e.Interval)
}

// Is makes errors.Is work with ErrBlocked and, for challenges, ErrChallenge.
func (e *BlockedError) Is(target error) bool {
	return target == ErrBlocked || (target == ErrChallenge && e.Challenge != "")
}

// StatusError is any other non-2xx answer. It does not change the pace.
type StatusError struct {
	Host   string
	Status int
}

func (e *StatusError) Error() string { return fmt.Sprintf("%s: status %d", e.Host, e.Status) }

// Clock is injected so pacing can be tested without real time.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// HostStore persists HostState; *storage.DB implements it.
type HostStore interface {
	HostState(ctx context.Context, host string) (storage.HostState, bool, error)
	SaveHostState(ctx context.Context, s storage.HostState) error
}

// Config tunes a Crawler. Zero values take the defaults below.
type Config struct {
	// MinInterval between two requests to the same host.
	MinInterval time.Duration
	// MaxInterval caps the back-off.
	MaxInterval time.Duration
	// Jitter spreads each wait by ±Jitter×interval, so requests do not
	// arrive on a fixed beat that is easy to fingerprint.
	Jitter float64
	// Timeout per request.
	Timeout time.Duration
	// MaxBody caps a downloaded page.
	MaxBody int64

	Store  HostStore
	Clock  Clock
	Rand   func() float64 // in [0, 1)
	Logger *log.Logger
}

const (
	// Two seconds keeps a 27-search radar under a minute per host while
	// staying far from the burst that triggered the legacy 403s.
	defaultMinInterval = 2 * time.Second
	defaultMaxInterval = 30 * time.Minute
	defaultJitter      = 0.3
	defaultTimeout     = 30 * time.Second
	// The largest real page saved so far is ~1.7 MB; 16 MB leaves room
	// without letting a broken server fill memory.
	defaultMaxBody = 16 << 20
)

// tierFetcher is one download strategy.
type tierFetcher interface {
	fetch(ctx context.Context, u *url.URL) (*Page, error)
}

// Crawler is safe for concurrent use. Requests to one host are serialized
// so the pace holds even with several goroutines.
type Crawler struct {
	cfg   Config
	tiers map[Tier]tierFetcher

	mu    sync.Mutex
	hosts map[string]*hostEntry
}

type hostEntry struct {
	mu           sync.Mutex
	loaded       bool
	tier         Tier
	interval     time.Duration
	next         time.Time
	lastStatus   int
	blockedUntil time.Time
}

// New builds a Crawler with the http tier.
func New(cfg Config) (*Crawler, error) {
	cfg = withDefaults(cfg)
	h, err := newHTTPTier(cfg.Timeout, cfg.MaxBody)
	if err != nil {
		return nil, err
	}
	return newWithTiers(cfg, map[Tier]tierFetcher{TierHTTP: h}), nil
}

func newWithTiers(cfg Config, tiers map[Tier]tierFetcher) *Crawler {
	return &Crawler{cfg: withDefaults(cfg), tiers: tiers, hosts: map[string]*hostEntry{}}
}

func withDefaults(cfg Config) Config {
	if cfg.MinInterval <= 0 {
		cfg.MinInterval = defaultMinInterval
	}
	if cfg.MaxInterval <= 0 {
		cfg.MaxInterval = defaultMaxInterval
	}
	if cfg.MaxInterval < cfg.MinInterval {
		cfg.MaxInterval = cfg.MinInterval
	}
	if cfg.Jitter < 0 || cfg.Jitter >= 1 {
		cfg.Jitter = defaultJitter
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	if cfg.MaxBody <= 0 {
		cfg.MaxBody = defaultMaxBody
	}
	if cfg.Clock == nil {
		cfg.Clock = realClock{}
	}
	if cfg.Rand == nil {
		cfg.Rand = rand.Float64
	}
	if cfg.Logger == nil {
		cfg.Logger = log.New(io.Discard, "", 0)
	}
	return cfg
}

// Fetch downloads rawURL respecting the host's pace.
func (c *Crawler) Fetch(ctx context.Context, rawURL string) (*Page, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("url inválida: %q", rawURL)
	}
	host := u.Hostname()
	e := c.entry(host)
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.loaded {
		c.load(ctx, host, e)
	}
	if wait := e.next.Sub(c.cfg.Clock.Now()); wait > 0 {
		if err := c.cfg.Clock.Sleep(ctx, wait); err != nil {
			return nil, err
		}
	}

	tf, ok := c.tiers[e.tier]
	if !ok {
		return nil, fmt.Errorf("%s exige o nível %s: %w", host, e.tier, ErrTierUnavailable)
	}
	page, err := tf.fetch(ctx, u)
	now := c.cfg.Clock.Now()
	if err != nil {
		// Network failure: keep the pace, the host did not judge us.
		e.next = now.Add(c.jittered(e.interval))
		return nil, fmt.Errorf("%s: %w", host, err)
	}
	page.Tier = e.tier
	e.lastStatus = page.Status

	var result error
	challenge := DetectChallenge(page.Body)
	switch {
	case page.Status == http.StatusForbidden || page.Status == http.StatusTooManyRequests || challenge != "":
		c.backOff(e, now, retryAfter(page.Header, now))
		result = &BlockedError{Host: host, Status: page.Status, Challenge: challenge, Interval: e.interval}
		c.cfg.Logger.Printf("aviso: %v", result)
	case page.Status < 200 || page.Status > 299:
		result = &StatusError{Host: host, Status: page.Status}
	default:
		c.relax(e)
	}
	e.next = now.Add(c.jittered(e.interval))
	c.save(ctx, host, e, now)
	if result != nil {
		return page, result
	}
	return page, nil
}

// HostSnapshot is the in-memory state of one host, for /status.
type HostSnapshot struct {
	Host         string
	Tier         Tier
	Interval     time.Duration
	LastStatus   int
	BlockedUntil time.Time
}

// Hosts returns the hosts seen in this process.
func (c *Crawler) Hosts() []HostSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]HostSnapshot, 0, len(c.hosts))
	for h, e := range c.hosts {
		e.mu.Lock()
		out = append(out, HostSnapshot{Host: h, Tier: e.tier, Interval: e.interval, LastStatus: e.lastStatus, BlockedUntil: e.blockedUntil})
		e.mu.Unlock()
	}
	return out
}

func (c *Crawler) entry(host string) *hostEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.hosts[host]
	if !ok {
		e = &hostEntry{tier: TierHTTP, interval: c.cfg.MinInterval}
		c.hosts[host] = e
	}
	return e
}

func (c *Crawler) load(ctx context.Context, host string, e *hostEntry) {
	e.loaded = true
	if c.cfg.Store == nil {
		return
	}
	s, ok, err := c.cfg.Store.HostState(ctx, host)
	if err != nil {
		// Degrade, don't stop: start from defaults and say so.
		c.cfg.Logger.Printf("aviso: %v; usando o ritmo padrão", err)
		return
	}
	if !ok {
		return
	}
	e.tier = Tier(s.Tier)
	e.interval = min(max(s.Interval, c.cfg.MinInterval), c.cfg.MaxInterval)
	e.lastStatus = s.LastStatus
	e.blockedUntil = s.BlockedUntil
	e.next = s.UpdatedAt.Add(e.interval)
	if s.BlockedUntil.After(e.next) {
		e.next = s.BlockedUntil
	}
}

func (c *Crawler) save(ctx context.Context, host string, e *hostEntry, now time.Time) {
	if c.cfg.Store == nil {
		return
	}
	err := c.cfg.Store.SaveHostState(ctx, storage.HostState{
		Host: host, Tier: string(e.tier), Interval: e.interval,
		LastStatus: e.lastStatus, BlockedUntil: e.blockedUntil, UpdatedAt: now,
	})
	if err != nil {
		c.cfg.Logger.Printf("aviso: %v", err)
	}
}

// backOff doubles the interval (or honors a longer Retry-After).
func (c *Crawler) backOff(e *hostEntry, now time.Time, retry time.Duration) {
	e.interval = min(e.interval*2, c.cfg.MaxInterval)
	if retry > e.interval {
		e.interval = min(retry, c.cfg.MaxInterval)
	}
	e.blockedUntil = now.Add(e.interval)
}

// relax walks the interval back by a quarter per success: one good answer
// right after a block is weak evidence that full speed is welcome again.
func (c *Crawler) relax(e *hostEntry) {
	e.interval = max(e.interval*3/4, c.cfg.MinInterval)
	e.blockedUntil = time.Time{}
}

func (c *Crawler) jittered(d time.Duration) time.Duration {
	f := 1 + c.cfg.Jitter*(2*c.cfg.Rand()-1)
	return time.Duration(float64(d) * f)
}

func retryAfter(h http.Header, now time.Time) time.Duration {
	v := h.Get("Retry-After")
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return t.Sub(now)
	}
	return 0
}
