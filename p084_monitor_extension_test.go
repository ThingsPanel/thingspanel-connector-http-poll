package main

import (
	"context"
	"encoding/json"
	"fmt"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type p084Profile struct {
	Profile        string             `json:"profile"`
	ExpectedRemote string             `json:"expected_remote"`
	SyntheticID    string             `json:"synthetic_id"`
	Voucher        map[string]any     `json:"owner_voucher"`
	Expected       map[string]float64 `json:"expected"`
}

func TestP084Exact111NewTelemetry(t *testing.T) {
	raw, err := os.ReadFile("ci/p084_monitor/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Profiles []p084Profile `json:"profiles"`
	}
	if json.Unmarshal(raw, &f) != nil || len(f.Profiles) != 2 {
		t.Fatal("profile shape")
	}
	for _, p := range f.Profiles {
		t.Run(p.Profile, func(t *testing.T) {
			var phase atomic.Int32
			fixture := map[string]any{"ID": p.SyntheticID, "ChargeState": 2, "ChargePower": 3800, "ChargeEnergy": 8.4, "ChargeTime": 3600, "SlaveError": 0}
			fields := map[string]any{}
			if p.Profile == "P084_VOLTAGE" {
				fields = map[string]any{"VoltageMeasure_L1": 231, "VoltageMeasure_L2": 0, "VoltageMeasure_L3": 229}
			} else {
				fields = map[string]any{"HousePower": 1300, "FVPower": 0}
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.RequestURI != "/RealTimeData" || r.URL.Path != "/RealTimeData" ||
					r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery ||
					len(r.Header.Values("Authorization")) != 0 || len(r.Header.Values("Proxy-Authorization")) != 0 ||
					len(r.Header.Values("Apikey")) != 0 || len(r.Header.Values("Api-Key")) != 0 || len(r.Header.Values("X-Api-Key")) != 0 ||
					r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
					t.Error("unexpected request")
					w.WriteHeader(403)
					return
				}
				m := map[string]any{}
				for k, v := range fixture {
					m[k] = v
				}
				switch phase.Load() {
				case 0:
					for k, v := range fields {
						m[k] = v
					}
				case 1:
					m["ID"] = "SYNTH-WRONG"
				case 2:
					delete(m, "ID")
				case 3: // entirely missing optional fields
				case 4:
					for k := range fields {
						m[k] = "bad"
					}
				case 5:
					for k := range fields {
						m[k] = nil
					}
				case 6:
					for k := range fields {
						m[k] = true
					}
				case 7:
					delete(m, "ChargePower")
				case 8:
					w.WriteHeader(503)
					return
				case 9:
					for k := range fields {
						m[k] = 0
					}
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(m)
			}))
			defer srv.Close()
			s, ok := p.Voucher["poll_config"].(string)
			if !ok || len(marshal(p.Voucher)) > 999 {
				t.Fatal("actual string voucher too long")
			}
			var cfg map[string]any
			if json.Unmarshal([]byte(s), &cfg) != nil {
				t.Fatal("config")
			}
			if cfg["endpoint"] != "http://192.0.2.10/RealTimeData" || cfg["success_path"] != "/ID" {
				t.Fatal("placeholder identity")
			}
			cfg["endpoint"] = srv.URL + "/RealTimeData"
			cfg["success_value"] = p.SyntheticID
			cfg["static_device_id"] = p.ExpectedRemote
			p.Voucher["poll_config"] = marshal(cfg)
			if len(marshal(p.Voucher)) > 999 {
				t.Fatal("actual synthetic voucher too long")
			}
			c, err := parseConfig(p.Voucher)
			if err != nil {
				t.Fatal(err)
			}
			cidrs, err := parseAllowCIDRs("127.0.0.1/32")
			if err != nil {
				t.Fatal(err)
			}
			h := newHandler(sdk.ConnectorInfo{})
			h.allowedCIDRs = cidrs
			form, err := h.FormConfig(context.Background())
			if err != nil || !strings.Contains(marshal(form), "poll_config") {
				t.Fatal("actual SDK form mismatch")
			}
			discover := func() (int, error) {
				hh := newHandler(sdk.ConnectorInfo{})
				hh.allowedCIDRs = cidrs
				d, e := hh.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(p.Voucher), Page: 1, PageSize: 10})
				if e == nil && len(d.List) == 1 {
					var proto map[string]any
					if json.Unmarshal([]byte(d.List[0].ProtocolConfig), &proto) != nil || proto["remote_id"] != p.ExpectedRemote || strings.Contains(d.List[0].ProtocolConfig, p.SyntheticID) {
						t.Fatal("identity leak or mismatch")
					}
				}
				return len(d.List), e
			}
			if n, e := discover(); n != 1 || e != nil {
				t.Fatal("initial discovery", n, e)
			}
			pollOnce := func() ([]sample, error) {
				return poll(context.Background(), c, makeHTTPClient(c, cidrs...), time.Now())
			}
			assertValues := func(want map[string]float64) {
				t.Helper()
				rows, e := pollOnce()
				if e != nil || len(rows) != 1 || rows[0].Err != nil || len(rows[0].Values) != len(want) || rows[0].ID != p.ExpectedRemote {
					t.Fatal("poll mismatch", e, rows)
				}
				for k, v := range want {
					got, ok := rows[0].Values[k].(float64)
					if !ok || got != v {
						t.Fatalf("%s: expected %v got %v", k, v, rows[0].Values[k])
					}
				}
			}
			assertValues(p.Expected)
			for _, i := range []int32{1, 2} {
				phase.Store(i)
				n, e := discover()
				if e == nil || n != 0 {
					t.Fatal("wrong/missing owner ID accepted")
				}
			}
			base := map[string]float64{"charge_state": 2, "power": 3800, "session_energy": 8.4, "charge_time": 3600, "slave_error": 0}
			for _, i := range []int32{3, 4, 5, 6} {
				phase.Store(i)
				assertValues(base)
			}
			phase.Store(7)
			rows, e := pollOnce()
			if e == nil && (len(rows) == 0 || rows[0].Err == nil) {
				t.Fatal("required null/missing treated valid")
			}
			phase.Store(8)
			if _, e := pollOnce(); e == nil {
				t.Fatal("HTTP503 treated valid")
			}
			phase.Store(9)
			zero := map[string]float64{}
			for k, v := range p.Expected {
				if _, ok := base[k]; !ok {
					v = 0
				}
				zero[k] = v
			}
			assertValues(zero)
			phase.Store(0)
			assertValues(p.Expected)
			t.Logf("%s full compact voucher %s", p.Profile, fmt.Sprint(len(marshal(p.Voucher))))
		})
	}
}
