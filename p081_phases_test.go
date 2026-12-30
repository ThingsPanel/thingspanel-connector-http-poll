package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestP081ExactThreePhaseTLSAndIndependentBindingFault(t *testing.T) {
	var profile struct {
		Profiles []struct {
			Config   map[string]any `json:"poll_config"`
			Expected map[string]any `json:"expected"`
			Recovery map[string]any `json:"recovery"`
		}
	}
	b, e := os.ReadFile("ci/p081_phases/profiles.json")
	if e != nil || json.Unmarshal(b, &profile) != nil || len(profile.Profiles) != 2 {
		t.Fatal("profile fixture")
	}
	var phase atomic.Int32
	basic, token := strings.Repeat("B", 64), strings.Repeat("T", 128)
	var unauthorized atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Method != "GET" || r.URL.RawQuery != "" {
			unauthorized.Add(1)
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/v1/charging":
			u, p, ok := r.BasicAuth()
			if !ok || u != "synthetic" || p != basic {
				unauthorized.Add(1)
				w.WriteHeader(401)
				return
			}
			switch phase.Load() {
			case 1:
				w.Write([]byte(`{"lastActivePower":999,"energyImported":12.34,"frequency":50.0,"voltage":[230.1,231.2],"amperage":[1,2,3]}`))
			case 3:
				w.Write([]byte(`{"lastActivePower":0,"energyImported":12.35,"frequency":50.02,"voltage":[229.9,230.9,231.9],"amperage":[0,0,0]}`))
			default:
				w.Write([]byte(`{"lastActivePower":1250.5,"energyImported":12.34,"frequency":49.97,"voltage":[230.1,231.2,232.3],"amperage":[1.1,2.2,3.3]}`))
			}
		case "/api/v1/transaction":
			if r.Header.Get("Authorization") != "Bearer "+token {
				unauthorized.Add(1)
				w.WriteHeader(401)
				return
			}
			if phase.Load() == 2 {
				w.WriteHeader(401)
				return
			}
			if phase.Load() == 3 {
				w.Write([]byte(`{"state":"Idle","vehicleStatus":"A","chargeControllerStatus":"A1"}`))
				return
			}
			w.Write([]byte(`{"state":"Charging","vehicleStatus":"C","chargeControllerStatus":"C2"}`))
		default:
			unauthorized.Add(1)
			w.WriteHeader(403)
		}
	}))
	defer server.Close()
	h := &handler{}
	form, e := h.FormConfig(context.Background())
	if e != nil || form.Schema["properties"].(map[string]any)["poll_config"].(map[string]any)["type"] != "string" || form.UISchema["auth_password"].(map[string]any)["ui:widget"] != "password" || form.UISchema["auth_token"].(map[string]any)["ui:widget"] != "password" {
		t.Fatal("protected form contract")
	}
	var cfg []pollConfig
	var clients []*http.Client
	_, allow, _ := net.ParseCIDR("127.0.0.1/32")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	for n, r := range profile.Profiles {
		// Full actual string-form envelope, not map-only parsing. Check realistic
		// owner-approved HTTPS host length before replacing with disposable fixture.
		inner, _ := json.Marshal(r.Config)
		v := map[string]any{"poll_config": string(inner), "auth_type": "basic", "auth_username": "synthetic", "auth_password": basic, "auth_token": "", "auth_header_name": ""}
		if n == 1 {
			v = map[string]any{"poll_config": string(inner), "auth_type": "bearer", "auth_token": token, "auth_username": "", "auth_password": "", "auth_header_name": ""}
		}
		outer, _ := json.Marshal(v)
		if n == 0 {
			alt := map[string]any{"poll_config": string(inner), "auth_type": "bearer", "auth_token": token, "auth_username": "", "auth_password": "", "auth_header_name": ""}
			full, _ := json.Marshal(alt)
			if len(full) <= 999 {
				t.Fatal("test contract changed: long full bearer charging expected above cap")
			}
		}
		if len(outer) > 999 {
			t.Fatal("actual full voucher over cap")
		}
		suffix := "/api/v1/charging"
		if n == 1 {
			suffix = "/api/v1/transaction"
		}
		r.Config["endpoint"] = server.URL + suffix
		inner, _ = json.Marshal(r.Config)
		v["poll_config"] = string(inner)
		c, e := parseConfig(v)
		if e != nil {
			t.Fatal(e)
		}
		if c.ControlProfile != "" || c.Freshness != nil || c.TimestampPath != "" {
			t.Fatal("unsupported control/freshness claim")
		}
		cl := makeHTTPClient(c, allow)
		cl.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
		defer cl.CloseIdleConnections()
		cfg = append(cfg, c)
		clients = append(clients, cl)
	}
	if cfg[0].StaticDeviceID == cfg[1].StaticDeviceID || groupKey(cfg[0]) == groupKey(cfg[1]) || deviceNumber(cfg[0], cfg[0].StaticDeviceID) == deviceNumber(cfg[1], cfg[1].StaticDeviceID) {
		t.Fatal("binding identity collision")
	}
	// Absent test root must fail: no TLS trust bypass.
	untrusted := makeHTTPClient(cfg[0], allow)
	if _, e := poll(context.Background(), cfg[0], untrusted, time.Now()); e == nil {
		t.Fatal("untrusted TLS accepted")
	}
	untrusted.CloseIdleConnections()
	check := func(i int, want map[string]any, valid bool) {
		t.Helper()
		ss, e := poll(context.Background(), cfg[i], clients[i], time.Now())
		if !valid {
			if e == nil && (len(ss) != 1 || ss[0].Err == nil) {
				t.Fatal("invalid sample accepted")
			}
			return
		}
		if e != nil || len(ss) != 1 || ss[0].Err != nil || ss[0].ID != cfg[i].StaticDeviceID || len(ss[0].Values) != len(want) {
			t.Fatal("valid sample missing")
		}
		for k, v := range want {
			if ss[0].Values[k] != v {
				t.Fatalf("wrong %s", k)
			}
		}
	}
	for i, r := range profile.Profiles {
		check(i, r.Expected, true)
	}
	phase.Store(1)
	check(0, nil, false)
	check(1, profile.Profiles[1].Expected, true)
	phase.Store(2)
	check(0, profile.Profiles[0].Expected, true)
	check(1, nil, false)
	phase.Store(3)
	for i, r := range profile.Profiles {
		check(i, r.Recovery, true)
	}
	if unauthorized.Load() != 0 {
		t.Fatal("unexpected request method path or credential")
	}
}
