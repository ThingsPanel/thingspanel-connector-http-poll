package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSmartThingsReadOnlyProfile(t *testing.T) {
	fixture, _ := os.ReadFile("docs/webthings-gladys-profiles/smartthings-template/fixture.json")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/status") || r.Header.Get("Authorization") != "Bearer synthetic-token" {
			t.Error("wrong request method/path/header")
		}
		w.Write(fixture)
	}))
	defer server.Close()
	b, _ := os.ReadFile("docs/webthings-gladys-profiles/smartthings-template/smartthings-voucher.json")
	var voucher map[string]any
	if e := json.Unmarshal(b, &voucher); e != nil {
		t.Fatal(e)
	}
	voucher["auth_type"] = "bearer"
	voucher["auth_token"] = "synthetic-token"
	raw := voucher["poll_config"].(map[string]any)
	raw["endpoint"] = server.URL + "/v1/devices/00000000-0000-0000-0000-000000000000/status"
	c, e := parseConfig(voucher)
	if e != nil {
		t.Fatal(e)
	}
	results, e := poll(context.Background(), c, server.Client(), time.Now())
	if e != nil || len(results) != 1 {
		t.Fatalf("%v %v", results, e)
	}
	s := results[0]
	if s.Err != nil || s.ID != "00000000-0000-0000-0000-000000000000" || s.Values["switch_state"] != "off" || s.Values["battery_reported"] != float64(0) || s.Values["temperature_unit"] != "C" || s.Values["temperature_reported"] != float64(21.5) {
		t.Fatalf("%#v", s)
	}
	if _, ok := s.Values["power_reported"]; ok {
		t.Fatal("missing field fabricated")
	}
}
