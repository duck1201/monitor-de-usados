// Package scheduler runs the radar: per product, the first page of each
// search (newest first), the detail of what may alert, and the alert itself.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"runtime/debug"
	"sync"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/alert"
	"github.com/duck1201/monitor-de-usados/internal/config"
	"github.com/duck1201/monitor-de-usados/internal/notify"
	"github.com/duck1201/monitor-de-usados/internal/rules"
	"github.com/duck1201/monitor-de-usados/internal/source"
	"github.com/duck1201/monitor-de-usados/internal/storage"
)

// Reader is a listing source; *olx.Reader implements it.
type Reader interface {
	Search(ctx context.Context, term, region string, page int) (source.SearchPage, error)
	Detail(ctx context.Context, l source.Listing) (source.Listing, error)
}

// Store is the persistence the radar needs; *storage.DB implements it.
type Store interface {
	alert.Store
	UpsertListing(ctx context.Context, l source.Listing, now time.Time) (storage.UpsertResult, error)
	SearchSeededAt(ctx context.Context, product, src, term string) (time.Time, bool, error)
	MarkSearchCollected(ctx context.Context, product, src, term string, now time.Time) error
}

// Scheduler wires a source, the rules, the alert decisions and a notifier.
type Scheduler struct {
	Source    string
	Reader    Reader
	Store     Store
	Notifier  notify.Notifier
	Evaluator rules.Evaluator
	// Warnings returns caveats shown in the alert, never blocking it (the
	// domain's scam seal). May be nil.
	Warnings   func(source.Listing) []string
	Logger     *log.Logger
	Now        func() time.Time
	Rand       func() float64
	checkedFor sync.Map // product name → fields already checked for typos
}

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Scheduler) logf(format string, args ...any) {
	if s.Logger != nil {
		s.Logger.Printf(format, args...)
	}
}

// Report is what one radar round did, for logs and tests.
type Report struct {
	Seen      int
	Matched   int
	Alerted   int
	Failures  []error
	Delivered int
}

type found struct {
	listing      source.Listing
	afterSeeding bool
	seeding      bool
}

// RunProduct does one radar round for p. A failing search is reported and
// the others go on (degrade, don't stop).
func (s *Scheduler) RunProduct(ctx context.Context, p config.Product) Report {
	var rep Report
	now := s.now()
	byID := map[string]*found{}
	var order []string
	var sample []source.Listing

	for _, term := range p.Searches {
		seededAt, seeded, err := s.Store.SearchSeededAt(ctx, p.Name, s.Source, term)
		if err != nil {
			rep.Failures = append(rep.Failures, err)
			continue
		}
		page, err := s.Reader.Search(ctx, term, p.Region, 1)
		if err != nil {
			err = fmt.Errorf("busca %q de %q: %w", term, p.Name, err)
			s.logf("aviso: %v", err)
			rep.Failures = append(rep.Failures, err)
			continue
		}
		for _, w := range page.Warnings {
			s.logf("aviso: busca %q de %q: %s", term, p.Name, w)
		}
		for _, l := range page.Listings {
			rep.Seen++
			res, err := s.Store.UpsertListing(ctx, l, now)
			if err != nil {
				rep.Failures = append(rep.Failures, err)
				continue
			}
			sample = append(sample, l)
			f, ok := byID[l.ExternalID]
			if !ok {
				f = &found{listing: l, seeding: true}
				byID[l.ExternalID] = f
				order = append(order, l.ExternalID)
			}
			// A listing seeds only if every search that found it is seeding.
			if seeded {
				f.seeding = false
				if res.FirstSeenAt.After(seededAt) {
					f.afterSeeding = true
				}
			}
		}
		if err := s.Store.MarkSearchCollected(ctx, p.Name, s.Source, term, now); err != nil {
			rep.Failures = append(rep.Failures, err)
		}
	}
	s.checkFields(p, sample)

	cands := make([]alert.Candidate, 0, len(order))
	for _, id := range order {
		f := byID[id]
		if ok, err := s.matches(p, f.listing); err != nil {
			rep.Failures = append(rep.Failures, err)
			continue
		} else if !ok {
			continue
		}
		rep.Matched++
		cands = append(cands, alert.Candidate{
			Product: alert.Product{Name: p.Name, TargetCents: p.TargetCents},
			Listing: f.listing, Seeding: f.seeding, AfterSeeding: f.afterSeeding,
		})
	}

	decider := alert.Decider{Store: s.Store, Now: s.Now}
	first, err := decider.Select(ctx, cands)
	if err != nil {
		rep.Failures = append(rep.Failures, err)
		return rep
	}
	// Only what would alert gets the detail visit: description and seller
	// can still reject it (filters on texto, republication), and the visit
	// is the request most likely to be blocked.
	var final []alert.Candidate
	for _, a := range first {
		c := alert.Candidate{Product: a.Product, Listing: a.Listing, AfterSeeding: byID[a.Listing.ExternalID].afterSeeding}
		full, err := s.Reader.Detail(ctx, a.Listing)
		if err != nil {
			s.logf("aviso: detalhe de %s falhou; alerta sai incompleto: %v", a.Listing.URL, err)
			c.Partial = true
		} else {
			c.Listing = full
			if _, err := s.Store.UpsertListing(ctx, full, now); err != nil {
				rep.Failures = append(rep.Failures, err)
			}
			ok, err := s.matches(p, full)
			if err != nil {
				rep.Failures = append(rep.Failures, err)
				continue
			}
			if !ok {
				continue
			}
		}
		if s.Warnings != nil {
			c.Warnings = s.Warnings(c.Listing)
		}
		final = append(final, c)
	}
	alerts, err := decider.Select(ctx, final)
	if err != nil {
		rep.Failures = append(rep.Failures, err)
		return rep
	}
	rep.Alerted = len(alerts)
	if len(alerts) == 0 {
		return rep
	}
	n, sendErr := s.Notifier.Send(ctx, alerts)
	rep.Delivered = n
	if err := decider.Record(ctx, alerts[:n]); err != nil {
		rep.Failures = append(rep.Failures, err)
	}
	if sendErr != nil {
		err := fmt.Errorf("enviar alertas de %q (%d de %d entregues; o resto fica para a próxima rodada): %w", p.Name, n, len(alerts), sendErr)
		s.logf("aviso: %v", err)
		rep.Failures = append(rep.Failures, err)
	}
	return rep
}

func (s *Scheduler) matches(p config.Product, l source.Listing) (bool, error) {
	r, err := s.Evaluator.Evaluate(p.Name, l, p.Filters)
	if err != nil {
		return false, err
	}
	return r.Approved, nil
}

// checkFields warns once per product about filter fields no listing has:
// `tipo_de_tella` would reject everything and nothing would say why.
func (s *Scheduler) checkFields(p config.Product, sample []source.Listing) {
	if len(sample) == 0 {
		return
	}
	if _, done := s.checkedFor.LoadOrStore(p.Name, true); done {
		return
	}
	for _, f := range s.Evaluator.CheckFields(p.Filters, sample) {
		s.logf("aviso: produto %q filtra pelo campo %q, que nenhum anúncio tem; confira se o nome está certo", p.Name, f)
	}
}

// Run starts one loop per product and blocks until ctx ends. A panic in a
// round is logged and the loop goes on.
func (s *Scheduler) Run(ctx context.Context, products []config.Product) {
	var wg sync.WaitGroup
	for _, p := range products {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.loop(ctx, p)
		}()
	}
	wg.Wait()
}

func (s *Scheduler) loop(ctx context.Context, p config.Product) {
	for {
		s.safeRound(ctx, p)
		t := time.NewTimer(s.jittered(p.Radar))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func (s *Scheduler) safeRound(ctx context.Context, p config.Product) {
	defer func() {
		if r := recover(); r != nil {
			s.logf("erro: pânico na rodada de %q: %v\n%s", p.Name, r, debug.Stack())
		}
	}()
	start := s.now()
	rep := s.RunProduct(ctx, p)
	if errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	s.logf("radar %q: %d vistos, %d nos filtros, %d alertas (%d entregues), %d falhas, %s",
		p.Name, rep.Seen, rep.Matched, rep.Alerted, rep.Delivered, len(rep.Failures), s.now().Sub(start).Round(time.Millisecond))
}

// jittered spreads rounds ±20% so products do not hit the source in lockstep.
func (s *Scheduler) jittered(d time.Duration) time.Duration {
	r := s.Rand
	if r == nil {
		r = rand.Float64
	}
	return time.Duration(float64(d) * (0.8 + 0.4*r()))
}
