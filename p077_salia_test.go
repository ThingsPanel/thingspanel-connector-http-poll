package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestP077SaliaMeteringReuse(t *testing.T) {
	for _, v := range []struct {
		model, file            string
		power, energy, current float64
	}{
		{"cPH2", "fixture-cph2.json", 5321, 12.456, 7.65}, {"cPμ2 Pro", "fixture-cpmu2-pro.json", 10876, 27.123, 15.92},
	} {
		t.Run(v.model, func(t *testing.T) {
			dir := filepath.Join("ci", "v1410", "p077")
			data, err := os.ReadFile(filepath.Join(dir, v.file))
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err = json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			var mode atomic.Value
			mode.Store("")
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.EscapedPath() != "/api/" || r.URL.RawQuery != "path=secc%2Fport0%2Fmetering&reset=" || r.Header.Get("Authorization") != "" || r.Header.Get("Apikey") != "" {
					t.Error("unexpected request")
					http.Error(w, "denied", 403)
					return
				}
				var d map[string]any
				json.Unmarshal(data, &d)
				if mode.Load().(string) == "unavailable" {
					d["meter"] = map[string]any{"available": "0"}
				}
				if mode.Load().(string) == "bad-number" {
					d["power"] = map[string]any{"active_total": map[string]any{"actual": "NaN"}}
				}
				if mode.Load().(string) == "bad-time" {
					d["timestamp"] = "invalid"
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(d)
			}))
			defer srv.Close()
			raw, err := exec.Command("python3", filepath.Join(dir, "configure.py"), "--model", v.model, "--firmware", "2.5.1", "--gateway-origin", srv.URL, "--local-id", "site-pole").Output()
			if err != nil {
				t.Fatal(err)
			}
			if len(raw) > 1024 {
				t.Fatal("voucher exceeds platform limit")
			}
			var voucher map[string]any
			if err = json.Unmarshal(raw, &voucher); err != nil {
				t.Fatal(err)
			}
			cfg, err := parseConfig(voucher)
			if err != nil {
				t.Fatal(err)
			}
			x, err := poll(context.Background(), cfg, makeHTTPClient(cfg), time.Now())
			if err != nil || len(x) != 1 || x[0].Err != nil {
				t.Fatalf("read failed: %v", err)
			}
			if x[0].Observed.Format(time.RFC3339) != "2026-12-28T00:00:00Z" {
				t.Fatal("source timestamp not preserved")
			}
			for k, want := range map[string]float64{"active_power": v.power, "meter_energy": v.energy, "current_l1": v.current} {
				got, ok := x[0].Values[k].(float64)
				if !ok || math.Abs(got-want) > 1e-9 {
					t.Fatalf("%s %v want %v", k, got, want)
				}
			}
			if len(x[0].Values) != 3 {
				t.Fatal("unexpected fields")
			}
			for _, m := range []string{"unavailable", "bad-number", "bad-time"} {
				mode.Store(m)
				out, e := poll(context.Background(), cfg, makeHTTPClient(cfg), time.Now())
				if e == nil && (len(out) != 1 || out[0].Err == nil) {
					t.Fatalf("bad fixture accepted: %s", m)
				}
			}
		})
	}
}
