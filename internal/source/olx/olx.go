// Package olx reads OLX Brasil search and listing pages.
//
// The two pages keep their data in different places (checked on real pages
// saved in testdata/pages, August and November 2026):
//
//   - search: several <script>self.__next_f.push([N,"..."])</script> blocks;
//     joined, their text holds "ads":[...] with the 50 listings;
//   - listing: plain JSON in window.dataLayer with an "adDetail" object. The
//     description is not there: it comes from the og:description meta tag.
package olx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/crawler"
	"github.com/duck1201/monitor-de-usados/internal/money"
	"github.com/duck1201/monitor-de-usados/internal/source"
	"github.com/duck1201/monitor-de-usados/internal/textnorm"
)

// Name identifies OLX listings in storage.
const Name = "olx"

const base = "https://www.olx.com.br"

// minPricedShare: below this, prices most likely moved to another key and
// every price filter would silently reject everything.
const minPricedShare = 0.5

// Reader fetches and parses OLX pages.
type Reader struct {
	fetcher crawler.Fetcher
	base    string
}

// New returns a Reader that downloads through f.
func New(f crawler.Fetcher) *Reader { return &Reader{fetcher: f, base: base} }

// SearchURL builds a search URL sorted by most recent.
//
// sf=1 sorts by newest: measured in the legacy, the first listings were
// ~0.2 h old with it and 31 h without (a promoted listing). It is what lets
// the radar read only the first page and still see everything new.
func SearchURL(term, region string, page int) (string, error) {
	return searchURL(base, term, region, page)
}

func searchURL(baseURL, term, region string, page int) (string, error) {
	if page < 1 {
		return "", errors.New("a página começa em 1")
	}
	path := strings.Trim(region, "/")
	if path == "" {
		path = "brasil"
	}
	q := "q=" + url.QueryEscape(term) + "&sf=1"
	if page > 1 {
		q += "&o=" + strconv.Itoa(page)
	}
	return baseURL + "/" + path + "?" + q, nil
}

// Search downloads and parses one search page.
func (r *Reader) Search(ctx context.Context, term, region string, page int) (source.SearchPage, error) {
	u, err := searchURL(r.base, term, region, page)
	if err != nil {
		return source.SearchPage{}, err
	}
	p, err := r.fetcher.Fetch(ctx, u)
	if err != nil {
		return source.SearchPage{}, err
	}
	return ParseSearch(p.Body)
}

// Detail downloads the listing page and returns l completed with it.
func (r *Reader) Detail(ctx context.Context, l source.Listing) (source.Listing, error) {
	p, err := r.fetcher.Fetch(ctx, l.URL)
	if err != nil {
		return l, err
	}
	d, err := ParseDetail(p.Body)
	if err != nil {
		return l, err
	}
	l.Detail = &d
	if l.Neighbourhood == "" {
		l.Neighbourhood = d.Neighbourhood
	}
	return l, nil
}

var pushRe = regexp.MustCompile(`self\.__next_f\.push\(\[\d+,("(?:[^"\\]|\\.)*")\]\)`)

// ParseSearch reads a search results page.
func ParseSearch(body []byte) (source.SearchPage, error) {
	var joined strings.Builder
	matches := pushRe.FindAllSubmatch(body, -1)
	if len(matches) == 0 {
		return source.SearchPage{}, fmt.Errorf("olx: busca sem os blocos self.__next_f.push: %w", source.ErrFormatChanged)
	}
	for _, m := range matches {
		var chunk string
		if err := json.Unmarshal(m[1], &chunk); err != nil {
			return source.SearchPage{}, fmt.Errorf("olx: bloco da busca ilegível (%w): %w", err, source.ErrFormatChanged)
		}
		joined.WriteString(chunk)
	}

	var raws []json.RawMessage
	if err := decodeAfter([]byte(joined.String()), `"ads"`, &raws); err != nil {
		return source.SearchPage{}, fmt.Errorf("olx: busca: %w: %w", err, source.ErrFormatChanged)
	}

	var page source.SearchPage
	priced := 0
	for _, raw := range raws {
		var ad rawAd
		// The list carries empty layout spacers; skip anything that is not
		// a listing instead of failing the page.
		if err := json.Unmarshal(raw, &ad); err != nil || ad.ListID == "" {
			continue
		}
		l := ad.listing()
		if l.HasPrice {
			priced++
		}
		page.Listings = append(page.Listings, l)
	}
	if n := len(page.Listings); n > 0 && float64(priced)/float64(n) < minPricedShare {
		page.Warnings = append(page.Warnings, fmt.Sprintf(
			"olx: só %d de %d anúncios vieram com preço; o campo de preço pode ter mudado", priced, n))
	}
	return page, nil
}

type rawAd struct {
	ListID          flexString                 `json:"listId"`
	Subject         string                     `json:"subject"`
	URL             string                     `json:"url"`
	PriceValue      string                     `json:"priceValue"`
	OldPrice        string                     `json:"oldPrice"`
	Date            int64                      `json:"date"`
	ProfessionalAd  flexBool                   `json:"professionalAd"`
	CategoryName    string                     `json:"categoryName"`
	CategoryID      flexString                 `json:"listingCategoryId"`
	FixedOnTop      bool                       `json:"fixedOnTop"`
	IsFeatured      bool                       `json:"isFeatured"`
	OLXDelivery     struct{ Enabled flexBool } `json:"olxDelivery"`
	LocationDetails struct {
		Municipality  string `json:"municipality"`
		UF            string `json:"uf"`
		Neighbourhood string `json:"neighbourhood"`
		DDD           string `json:"ddd"`
	} `json:"locationDetails"`
	Properties []struct {
		Name  string `json:"name"`
		Label string `json:"label"`
		Value string `json:"value"`
	} `json:"properties"`
	Images []struct {
		Original string `json:"original"`
	} `json:"images"`
}

func (a rawAd) listing() source.Listing {
	l := source.Listing{
		Source:        Name,
		ExternalID:    string(a.ListID),
		Title:         strings.TrimSpace(a.Subject),
		URL:           a.URL,
		Municipality:  a.LocationDetails.Municipality,
		State:         a.LocationDetails.UF,
		Neighbourhood: a.LocationDetails.Neighbourhood,
		DDD:           a.LocationDetails.DDD,
		Professional:  source.Flag(a.ProfessionalAd),
		Delivery:      source.Flag(a.OLXDelivery.Enabled),
		Category:      a.CategoryName,
		CategoryID:    string(a.CategoryID),
		Featured:      a.FixedOnTop || a.IsFeatured,
		Attributes:    map[string]string{},
	}
	l.PriceCents, l.HasPrice = money.ParseBRL(a.PriceValue)
	if old, ok := money.ParseBRL(a.OldPrice); ok {
		l.OldPriceCents = old
	}
	if a.Date > 0 {
		l.PostedAt = time.Unix(a.Date, 0).UTC()
	}
	// Keyed by the label the user reads ("Tipo de Tela" → tipo_de_tela), not
	// the internal name (info_monitors_screen_type), which changes with the
	// category.
	for _, p := range a.Properties {
		label := p.Label
		if label == "" {
			label = p.Name
		}
		if k := textnorm.Key(label); k != "" && p.Value != "" {
			l.Attributes[k] = p.Value
		}
	}
	l.Brand = l.Attributes["marca"]
	for _, img := range a.Images {
		if img.Original != "" {
			l.Images = append(l.Images, img.Original)
		}
	}
	return l
}

var (
	phoneVerifiedRe = regexp.MustCompile(`&quot;phoneVerified&quot;:(true|false)`)
	ogDescriptionRe = regexp.MustCompile(`<meta[^>]*property="og:description"[^>]*>`)
	contentAttrRe   = regexp.MustCompile(`content="([^"]*)"`)
	brRe            = regexp.MustCompile(`(?i)<br\s*/?>`)
)

// ParseDetail reads a listing page.
func ParseDetail(body []byte) (source.Detail, error) {
	var ad struct {
		SellerID      string `json:"sellerPublicAccountId"`
		Neighbourhood string `json:"neighbourhood"`
	}
	if err := decodeAfter(body, `"adDetail"`, &ad); err != nil {
		return source.Detail{}, fmt.Errorf("olx: anúncio: %w: %w", err, source.ErrFormatChanged)
	}
	d := source.Detail{
		Description:   description(body),
		SellerID:      ad.SellerID,
		Neighbourhood: ad.Neighbourhood,
	}
	// The two seller signals are optional on purpose: if they vanish the
	// visit must still deliver the description, which is why it exists.
	if m := phoneVerifiedRe.FindSubmatch(body); m != nil {
		d.PhoneVerified = source.FlagOf(string(m[1]) == "true")
	}
	var pay struct {
		Enabled *bool `json:"enabled"`
	}
	if decodeAfter(body, `"olxPay"`, &pay) == nil && pay.Enabled != nil {
		d.OnlinePayment = source.FlagOf(*pay.Enabled)
	}
	return d, nil
}

// description reads og:description. The <meta name="description"> carries
// the same text cut at ~250 characters, exactly where sellers list defects.
func description(body []byte) string {
	tag := ogDescriptionRe.Find(body)
	if tag == nil {
		return ""
	}
	m := contentAttrRe.FindSubmatch(tag)
	if m == nil {
		return ""
	}
	// Escaped twice: the attribute decodes to "&lt;br&gt;", then to "<br>".
	text := html.UnescapeString(string(m[1]))
	text = brRe.ReplaceAllString(text, "\n")
	text = html.UnescapeString(text)
	text = brRe.ReplaceAllString(text, "\n")
	return strings.TrimSpace(text)
}

// decodeAfter finds key followed by ':' and decodes the JSON value after it.
// json.Decoder stops at the end of that value, so the rest of a huge page
// does not need to be valid JSON.
func decodeAfter(data []byte, key string, v any) error {
	i := bytes.Index(data, []byte(key))
	for i >= 0 {
		rest := bytes.TrimLeft(data[i+len(key):], " \t\r\n")
		if len(rest) > 0 && rest[0] == ':' {
			if err := json.NewDecoder(bytes.NewReader(rest[1:])).Decode(v); err != nil {
				return fmt.Errorf("%s não é JSON válido: %w", key, err)
			}
			return nil
		}
		next := bytes.Index(data[i+len(key):], []byte(key))
		if next < 0 {
			break
		}
		i += len(key) + next
	}
	return fmt.Errorf("não encontrei %s", key)
}

// flexString accepts a JSON string or number.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*f = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexString(n.String())
	return nil
}

// flexBool accepts true/false, "true"/"sim"/"1", "" and null (unknown).
type flexBool source.Flag

func (f *flexBool) UnmarshalJSON(b []byte) error {
	switch strings.ToLower(strings.Trim(string(b), `"`)) {
	case "true", "sim", "1":
		*f = flexBool(source.Yes)
	case "false", "nao", "não", "0":
		*f = flexBool(source.No)
	default:
		*f = flexBool(source.Unknown)
	}
	return nil
}
