package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestEnphaseProfiles(t *testing.T) {
	observed := time.Now().Add(-time.Minute).Unix()
	cases := []struct {
		name, body, path string
		expected         map[string]float64
		ts               int64
	}{
		{"production", `{"wattHoursToday":21674,"wattHoursSevenDays":719543,"wattHoursLifetime":1608587,"wattsNow":0}`, "/api/v1/production", map[string]float64{"production_today_wh": 21674, "production_week_wh": 719543, "production_lifetime_wh": 1608587, "production_power_w": 0}, 0},
		{"inverters", fmt.Sprintf(`[{"serialNumber":"synthetic-inverter","lastReportDate":%d,"devType":1,"lastReportWatts":15,"maxReportWatts":38}]`, observed), "/api/v1/production/inverters", map[string]float64{"last_report_w": 15, "max_report_w": 38}, observed}}
	for _, a := range cases {
		t.Run(a.name, func(t *testing.T) {
			raw, e := os.ReadFile("docs/webthings-gladys-profiles/enphase-iq-gateway-template/" + a.name + ".json")
			if e != nil {
				t.Fatal(e)
			}
			var v map[string]any
			if e = json.Unmarshal(raw, &v); e != nil {
				t.Fatal(e)
			}
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != a.path || r.Header.Get("Authorization") != "Bearer fixture-token" {
					w.WriteHeader(403)
					return
				}
				w.Write([]byte(a.body))
			}))
			defer srv.Close()
			v["poll_config"].(map[string]any)["endpoint"] = srv.URL + a.path
			v["auth_token"] = "fixture-token"
			cfg, e := parseConfig(v)
			if e != nil {
				t.Fatal(e)
			}
			now := time.Now()
			samples, e := poll(context.Background(), cfg, srv.Client(), now)
			if e != nil || len(samples) != 1 || samples[0].Err != nil {
				t.Fatalf("samples failed: %v %+v", e, samples)
			}
			for k, w := range a.expected {
				if samples[0].Values[k] != w {
					t.Fatalf("%s: got %v want %v", k, samples[0].Values[k], w)
				}
			}
			if a.ts != 0 && samples[0].Observed.Unix() != a.ts {
				t.Fatalf("timestamp mismatch %v", samples[0])
			}
		})
	}
}
