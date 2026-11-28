// Package hardware is the v1 domain: what makes a used-hardware listing the
// product asked for, and the measurements OLX does not give ready.
package hardware

import (
	"github.com/duck1201/monitor-de-usados/internal/rules"
	"github.com/duck1201/monitor-de-usados/internal/source"
)

// Domain plugs hardware into internal/rules.
type Domain struct{}

var _ rules.Domain = Domain{}

// FieldNames are the domain's own filter fields.
func (Domain) FieldNames() []string { return []string{"formato_ram", "revisao_xeon"} }

// Fields returns formato_ram, revisao_xeon and the hz/mhz/gb measurements,
// recomputed from the description once the detail page was read.
func (Domain) Fields(l source.Listing) map[string]any {
	desc := ""
	if l.Detail != nil {
		desc = l.Detail.Description
	}
	out := measurements(l.Title, desc)
	out["formato_ram"] = orNil(listingRAMFormat(l))
	out["revisao_xeon"] = orNil(XeonRevision(l))
	return out
}

// CheckProduct applies the product rules.
func (Domain) CheckProduct(product, title string) *rules.Mismatch {
	return CheckProduct(product, title)
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}
