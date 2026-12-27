package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func loadP050Voucher(t *testing.T, path, endpoint string) pollConfig {
	t.Helper()
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var voucher map[string]any
	if e := json.Unmarshal(raw, &voucher); e != nil {
		t.Fatal(e)
	}
	voucher["poll_config"].(map[string]any)["endpoint"] = endpoint
	c, e := parseConfig(voucher)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func TestP050ModernExistingRuntime(t *testing.T) {
	raw, e := os.ReadFile("examples/fixtures/sonnenbatterie-modern-status.json")
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/status" || r.Header.Get("Authorization") != "" || r.ContentLength > 0 {
			t.Error("not fixed read-only GET")
			w.WriteHeader(400)
			return
		}
		w.Write(raw)
	}))
	defer server.Close()
	c := loadP050Voucher(t, "examples/sonnenbatterie-modern-voucher.json", server.URL+"/api/v1/status")
	got, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e != nil || len(got) != 1 || got[0].Err != nil {
		t.Fatalf("modern P001 reuse: %v %v", e, got)
	}
	for k, want := range map[string]float64{"grid_power_w": -325, "pv_power_w": 1800, "battery_power_w": -500, "soc_percent": 64} {
		if got[0].Values[k] != want {
			t.Fatalf("%s got %v want %v", k, got[0].Values[k], want)
		}
	}
}
