package main

import (
	"context"
	"encoding/json"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestWLEDControlReadbackAndGuards(t *testing.T) {
	var on atomic.Bool
	var writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" && r.URL.Path == "/json/state" {
			var d map[string]any
			_ = json.NewDecoder(r.Body).Decode(&d)
			if len(d) != 2 || d["v"] != true {
				t.Error("unexpected command")
				w.WriteHeader(400)
				return
			}
			writes.Add(1)
			on.Store(d["on"] == true)
			_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
			return
		}
		if r.Method != "GET" || r.URL.Path != "/json" {
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"state": map[string]any{"on": on.Load(), "bri": 100}, "info": map[string]any{"mac": "001122334455"}})
	}))
	defer srv.Close()
	h := newHandler(sdk.ConnectorInfo{})
	h.allowedCIDRs, _ = parseAllowCIDRs("127.0.0.0/8")
	cfg := map[string]any{"remote_id": "001122334455", "poll_config": map[string]any{"endpoint": srv.URL + "/json", "control_profile": "wled", "device_id_path": "/info/mac", "fields": []map[string]any{{"key": "on", "path": "/state/on"}, {"key": "brightness_raw", "path": "/state/bri"}}}}
	ctx := context.Background()
	if e := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "one", DeviceConfig: cfg, AccessToken: "fixture"}); e != nil {
		t.Fatal(e)
	}
	send := func(id, method string, params map[string]any) bool {
		r, e := h.OnCommand(ctx, sdk.CommandRequest{DeviceID: id, Command: map[string]any{"method": method, "params": params}})
		if e != nil {
			t.Fatal(e)
		}
		return r.OK
	}
	if send("one", "set_power", map[string]any{"on": true}) {
		t.Fatal("default must deny")
	}
	h.enableControl = true
	if send("wrong", "set_power", map[string]any{"on": true}) || send("one", "arbitrary", map[string]any{"url": "evil"}) || send("one", "set_power", map[string]any{"on": "true"}) {
		t.Fatal("guard failed")
	}
	if !send("one", "set_power", map[string]any{"on": true}) || !on.Load() || writes.Load() != 1 {
		t.Fatal("expected one verified write")
	}
	if send("one", "set_power", map[string]any{"on": false}) || writes.Load() != 1 {
		t.Fatal("rate limit failed")
	}
}
func TestSmartThingsCanonicalRequest(t *testing.T) {
	c := pollConfig{Endpoint: "https://api.smartthings.com/v1/devices/12345678-1234-1234-1234-123456789abc/status", Auth: authConfig{Type: "bearer", Token: "fixture"}, StaticDeviceID: "12345678-1234-1234-1234-123456789abc", Pagination: paginationConfig{Type: "none"}, ControlProfile: "smartthings-switch", Fields: []fieldConfig{{Key: "switch_state", Path: "/components/main/switch/switch/value"}}}
	if e := validateControl(c); e != nil {
		t.Fatal(e)
	}
	u, p, key, want, e := controlRequest(c, "set_power", map[string]any{"on": false})
	if e != nil || u.Path != "/v1/devices/12345678-1234-1234-1234-123456789abc/commands" || key != "switch_state" || want != "off" {
		t.Fatal("wrong request")
	}
	b, _ := json.Marshal(p)
	if string(b) != "{\"commands\":[{\"capability\":\"switch\",\"command\":\"off\",\"component\":\"main\"}]}" {
		t.Fatal(string(b))
	}
	c.Endpoint = "https://evil.invalid/v1/devices/12345678-1234-1234-1234-123456789abc/status"
	if validateControl(c) == nil {
		t.Fatal("accepted arbitrary URL")
	}
}
