package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExactTLSFixtureGate(t *testing.T) {
	basic := func(target string) *http.Request {
		// Server parses origin-form request target, not an absolute URL.
		r := httptest.NewRequest("GET", target, nil)
		r.TLS = httptest.NewRequest("GET", "https://fixture.invalid/", nil).TLS
		r.SetBasicAuth("synthetic", strings.Repeat("B", 64))
		return r
	}
	txn := basic("/api/v1/transaction")
	txn.Header.Set("Authorization", "Bearer "+strings.Repeat("T", 128))
	if got := gate(txn); got != 0 {
		t.Fatal("literal transaction rejected", got)
	}
	if got := gate(basic("/api/v1/charging")); got != 0 {
		t.Fatal("literal charging rejected", got)
	}
	for _, p := range []string{"/api/v1/%63harging", "/api/v1/charging?", "/api/v1/charging?x=1", "/api/v1/charging/", "/api/v1/../v1/charging", "/api//v1/charging", "/api/v1/limits"} {
		if got := gate(basic(p)); got == 0 {
			t.Fatal("nonliteral target accepted", p)
		}
	}
	changes := map[string]func(*http.Request){
		"cleartext":           func(r *http.Request) { r.TLS = nil },
		"write":               func(r *http.Request) { r.Method = "POST" },
		"body":                func(r *http.Request) { r.Body = httptest.NewRequest("GET", "/", strings.NewReader("x")).Body },
		"length":              func(r *http.Request) { r.ContentLength = 1 },
		"chunked":             func(r *http.Request) { r.TransferEncoding = []string{"chunked"} },
		"trailer":             func(r *http.Request) { r.Trailer = http.Header{"X-Fake": []string{"x"}} },
		"duplicated":          func(r *http.Request) { r.Header.Add("Authorization", r.Header.Get("Authorization")) },
		"wrong auth":          func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+strings.Repeat("T", 128)) },
		"missing auth":        func(r *http.Request) { r.Header.Del("Authorization") },
		"empty alternate key": func(r *http.Request) { r.Header.Set("X-API-Key", "") },
		"alternate key":       func(r *http.Request) { r.Header.Set("API-Key", "dummy") },
		"proxy auth":          func(r *http.Request) { r.Header.Set("Proxy-Authorization", "Basic dummy") },
		"absolute URI":        func(r *http.Request) { r.RequestURI = "https://fixture.invalid/api/v1/charging" },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			r := basic("/api/v1/charging")
			change(r)
			if gate(r) == 0 {
				t.Fatal("invalid request accepted")
			}
		})
	}
	txn.Header.Add("Authorization", "Bearer "+strings.Repeat("T", 128))
	if gate(txn) == 0 {
		t.Fatal("duplicate transaction authorization accepted")
	}
}
