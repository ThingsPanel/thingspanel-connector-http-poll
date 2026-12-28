package main

import (
	"context"
	"encoding/json"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestAirGradientBoundControl(t *testing.T) {
	for _, tc := range []struct {
		name, model, mode, fw, serial string
		stale                         bool
		want                          bool
	}{
		{"display", "I-9PSL", "local", "3.0.10", "aabbccddeeff", false, true},
		{"led", "I-9PSL-DE", "local", "3.1.0", "aabbccddeeff", false, true},
		{"open-air", "O-1PST", "local", "3.1.0", "aabbccddeeff", false, false},
		{"cloud", "I-9PSL", "cloud", "3.1.0", "aabbccddeeff", false, false},
		{"newfw", "I-9PSL", "local", "4.0.0", "aabbccddeeff", false, false},
		{"serial", "I-9PSL", "local", "3.1.0", "000000000000", false, false},
		{"stale", "I-9PSL", "local", "3.1.0", "aabbccddeeff", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes, value atomic.Int32
			value.Store(80)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/measures/current" && r.Method == "GET":
					json.NewEncoder(w).Encode(map[string]any{"serialno": tc.serial, "model": tc.model, "firmware": tc.fw, "rco2": 500})
				case r.URL.Path == "/config" && r.Method == "GET":
					json.NewEncoder(w).Encode(map[string]any{"model": tc.model, "configurationControl": tc.mode, "displayBrightness": value.Load(), "ledBarBrightness": value.Load()})
				case r.URL.Path == "/config" && r.Method == "PUT":
					var body map[string]int
					if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 1 {
						t.Error("invalid body")
						w.WriteHeader(400)
						return
					}
					k := "displayBrightness"
					if tc.name == "led" {
						k = "ledBarBrightness"
					}
					v, ok := body[k]
					if !ok || v != 0 {
						t.Error("wrong control")
						w.WriteHeader(400)
						return
					}
					writes.Add(1)
					if !tc.stale {
						value.Store(int32(v))
					}
				default:
					w.WriteHeader(404)
				}
			}))
			defer s.Close()
			h := newHandler(sdk.ConnectorInfo{})
			h.allowedCIDRs, _ = parseAllowCIDRs("127.0.0.0/8")
			cfg := map[string]any{"remote_id": "aabbccddeeff", "poll_config": map[string]any{"endpoint": s.URL + "/measures/current", "device_id_path": "/serialno", "control_profile": "airgradient-one", "fields": []map[string]any{{"key": "co2_ppm", "path": "/rco2"}}}}
			ctx := context.Background()
			if err := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "ag", DeviceConfig: cfg, AccessToken: "fixture"}); err != nil {
				t.Fatal(err)
			}
			method := "set_display_brightness"
			if tc.name == "led" {
				method = "set_led_brightness"
			}
			send := func(id, method string, v any) bool {
				r, e := h.OnCommand(ctx, sdk.CommandRequest{DeviceID: id, Command: map[string]any{"method": method, "params": map[string]any{"brightness": v}}})
				if e != nil {
					t.Fatal(e)
				}
				return r.OK
			}
			if send("ag", method, float64(0)) || writes.Load() != 0 {
				t.Fatal("default disabled")
			}
			h.enableControl = true
			if send("missing", method, float64(0)) || send("ag", "set_power", float64(0)) || send("ag", method, "0") || send("ag", method, float64(100.5)) {
				t.Fatal("invalid request accepted")
			}
			if send("ag", method, float64(0)) != tc.want {
				t.Fatal("command result")
			}
			expected := int32(0)
			if tc.want || tc.stale {
				expected = 1
			}
			if writes.Load() != expected {
				t.Fatalf("writes=%d", writes.Load())
			}
			if send("ag", method, float64(0)) {
				t.Fatal("rate limit")
			}
		})
	}
}

func TestAirGradientAuthorizationFence(t *testing.T) {
	s, n := fixture(t, "local", "I-9PSL", "3.1.0", false)
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := airgradientBrightness(ctx, safeClient(s), s.URL+"/measures/current", "aabbccddeeff", true, map[string]any{"set_led_brightness": 30}, func() bool { return false })
	if err == nil || *n != 0 {
		t.Fatal("stale binding write")
	}
}
