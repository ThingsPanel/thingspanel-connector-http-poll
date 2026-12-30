// Disposable, authenticated TLS P081 telemetry only. No device API or writes.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
)

// gate accepts only the literal two TLS GET request-targets and exactly one
// matching Authorization field. No alternate credential transport is accepted.
func gate(r *http.Request) int {
	if r.TLS == nil || r.Method != "GET" || r.URL == nil ||
		r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery ||
		r.RequestURI != r.URL.Path || r.URL.IsAbs() || r.URL.Fragment != "" ||
		r.URL.Opaque != "" || r.URL.User != nil ||
		(r.Body != nil && r.Body != http.NoBody) || r.ContentLength != 0 ||
		len(r.TransferEncoding) != 0 || len(r.Trailer) != 0 {
		return http.StatusForbidden
	}
	// Reject alternate API-key/proxy credentials even when empty.
	for name := range r.Header {
		switch strings.ToLower(name) {
		case "proxy-authorization", "x-api-key", "api-key", "apikey", "x-auth-token", "x-access-token", "cookie", "transfer-encoding", "trailer":
			return http.StatusForbidden
		}
	}
	if len(r.Header.Values("Authorization")) != 1 {
		return http.StatusUnauthorized
	}
	switch r.RequestURI {
	case "/api/v1/charging":
		u, p, ok := r.BasicAuth()
		if !ok || u != "synthetic" || p != strings.Repeat("B", 64) {
			return http.StatusUnauthorized
		}
	case "/api/v1/transaction":
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("T", 128) {
			return http.StatusUnauthorized
		}
	default:
		return http.StatusForbidden
	}
	return 0
}

func main() {
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code := gate(r); code != 0 {
			w.WriteHeader(code)
			return
		}
		p, e := os.ReadFile("/fixture/phase")
		if e != nil {
			w.WriteHeader(503)
			return
		}
		phase := strings.TrimSpace(string(p))
		if phase != "baseline" && phase != "charge_missing" && phase != "txn_denied" && phase != "recovery" {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.RequestURI {
		case "/api/v1/charging":
			switch phase {
			case "charge_missing":
				fmt.Fprint(w, `{"lastActivePower":999,"energyImported":12.34,"frequency":50.0,"voltage":[230.1,231.2],"amperage":[1,2,3]}`)
			case "txn_denied":
				fmt.Fprint(w, `{"lastActivePower":800.5,"energyImported":12.345,"frequency":49.99,"voltage":[230.2,231.3,232.4],"amperage":[0.8,1.8,2.8]}`)
			case "recovery":
				fmt.Fprint(w, `{"lastActivePower":0,"energyImported":12.35,"frequency":50.02,"voltage":[229.9,230.9,231.9],"amperage":[0,0,0]}`)
			default:
				fmt.Fprint(w, `{"lastActivePower":1250.5,"energyImported":12.34,"frequency":49.97,"voltage":[230.1,231.2,232.3],"amperage":[1.1,2.2,3.3]}`)
			}
		case "/api/v1/transaction":
			if phase == "txn_denied" {
				w.WriteHeader(401)
				return
			}
			if phase == "charge_missing" {
				fmt.Fprint(w, `{"state":"SuspendedEV","vehicleStatus":"B","chargeControllerStatus":"B1"}`)
				return
			}
			if phase == "recovery" {
				fmt.Fprint(w, `{"state":"Idle","vehicleStatus":"A","chargeControllerStatus":"A1"}`)
				return
			}
			fmt.Fprint(w, `{"state":"Charging","vehicleStatus":"C","chargeControllerStatus":"C2"}`)
		default:
			w.WriteHeader(403)
		}
	})
	log.Fatal(http.ListenAndServeTLS(":8443", "/fixture-tls/leaf.pem", "/fixture-tls/leaf-key.pem", mux))
}
