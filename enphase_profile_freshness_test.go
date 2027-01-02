package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// IQ Gateway reports inverter measurements roughly every five minutes.
// Test the checked-in template with the published connector's freshness gate.
func TestEnphaseInverterTemplateFreshness(t *testing.T) {
	raw, err := os.ReadFile("docs/webthings-gladys-profiles/enphase-iq-gateway-template/inverters.json")
	if err != nil {
		t.Fatal(err)
	}
	var voucher map[string]any
	if err := json.Unmarshal(raw, &voucher); err != nil {
		t.Fatal(err)
	}
	var mode atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/production/inverters" || r.Header.Get("Authorization") != "Bearer synthetic-token" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		ts := time.Now().Add(-4 * time.Minute).Unix()
		watts := 0
		switch mode.Load() {
		case 1:
			ts = time.Now().Add(-11 * time.Minute).Unix()
			watts = 999
		case 2:
			ts = time.Now().Add(time.Minute).Unix()
			watts = 999
		case 3:
			fmt.Fprint(w, `[{"serialNumber":"synthetic-inverter","lastReportWatts":999,"maxReportWatts":999}]`)
			return
		case 4:
			ts = time.Now().Unix()
			watts = 42
		}
		fmt.Fprintf(w, `[{"serialNumber":"synthetic-inverter","lastReportDate":%d,"lastReportWatts":%d,"maxReportWatts":45}]`, ts, watts)
	}))
	defer srv.Close()
	voucher["poll_config"].(map[string]any)["endpoint"] = srv.URL + "/api/v1/production/inverters"
	voucher["auth_token"] = "synthetic-token"
	cfg, err := parseConfig(voucher)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Freshness == nil || cfg.Freshness.MaxAgeSeconds != 600 || cfg.IntervalSeconds != 300 {
		t.Fatal("template freshness policy missing")
	}
	for i := int32(0); i <= 4; i++ {
		mode.Store(i)
		samples, err := poll(context.Background(), cfg, srv.Client(), time.Now())
		if err != nil || len(samples) != 1 || samples[0].ID != "synthetic-inverter" {
			t.Fatalf("phase %d lost identity: %v %v", i, samples, err)
		}
		s := samples[0]
		if i >= 1 && i <= 3 {
			if s.Err == nil || len(s.Values) != 0 {
				t.Fatalf("phase %d stale/invalid data mapped: %+v", i, s)
			}
		} else {
			want := float64(0)
			if i == 4 {
				want = 42
			}
			if s.Err != nil || s.Values["last_report_w"] != want || s.Values["max_report_w"] != float64(45) || s.FreshUntil.Sub(s.Observed) != 600*time.Second {
				t.Fatalf("phase %d fresh sample mismatch: %+v", i, s)
			}
		}
	}
}
