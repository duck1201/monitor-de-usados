package crawler

import "bytes"

// Signatures are specific to the challenge page itself. Generic markers
// such as "challenge-platform" or "recaptcha" are not used: Cloudflare's
// passive script and ordinary login forms put them on normal pages
// (testdata/pages has real OLX and Terabyte pages with both).
var challengeSignatures = []struct {
	vendor string
	marker []byte
}{
	{"Cloudflare", []byte("_cf_chl_opt")},
	{"Cloudflare", []byte("<title>Just a moment...</title>")},
	{"Cloudflare", []byte("Attention Required! | Cloudflare")},
	{"DataDome", []byte("captcha-delivery.com")},
	{"PerimeterX", []byte("px-captcha")},
}

// DetectChallenge returns the anti-bot vendor whose challenge page body is,
// or "" for a regular page.
func DetectChallenge(body []byte) string {
	for _, s := range challengeSignatures {
		if bytes.Contains(body, s.marker) {
			return s.vendor
		}
	}
	return ""
}
