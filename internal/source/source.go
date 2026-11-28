// Package source is the contract every site reader follows. Readers live
// in subpackages (olx, …) and only parse; downloading is the crawler's job.
package source

import (
	"errors"
	"time"
)

// ErrFormatChanged means the page no longer has the structure the reader
// knows. It must surface in /status, never as "no listings".
var ErrFormatChanged = errors.New("formato da página mudou")

// Flag is a yes/no that may be unknown: a filter on a missing field must
// behave differently from a filter on an explicit "no".
type Flag int8

// Flag values.
const (
	Unknown Flag = iota
	Yes
	No
)

// FlagOf converts a known boolean.
func FlagOf(b bool) Flag {
	if b {
		return Yes
	}
	return No
}

// Listing is a used-goods listing as read from a search page, optionally
// completed by its detail page.
type Listing struct {
	Source     string
	ExternalID string
	Title      string
	URL        string

	PriceCents    int64
	HasPrice      bool
	OldPriceCents int64 // 0 when the source shows no previous price

	Municipality  string
	State         string // two-letter UF
	Neighbourhood string
	DDD           string

	Professional Flag
	Delivery     Flag
	Category     string
	CategoryID   string
	Brand        string
	Featured     bool
	Images       []string
	// Attributes are the source's structured fields, keyed by the label the
	// user sees (textnorm.Key), so a filter matches what is on screen.
	Attributes map[string]string
	PostedAt   time.Time // zero when unknown

	Detail *Detail // nil until the detail page was read
}

// Detail is what only the listing's own page has.
type Detail struct {
	Description string
	// SellerID is a stable public id, used to recognize a republished
	// listing. The seller's name is deliberately not kept.
	SellerID      string
	Neighbourhood string
	PhoneVerified Flag
	OnlinePayment Flag
}

// SearchPage is one page of search results.
type SearchPage struct {
	Listings []Listing
	// Warnings describe partial breakage that did not stop parsing, such
	// as most listings coming without a price.
	Warnings []string
}
