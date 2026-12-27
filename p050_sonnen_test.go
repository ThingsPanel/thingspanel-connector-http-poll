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

func TestP050Eco56WeightedRuntime(t *testing.T) {
	raw, e := os.ReadFile("examples/fixtures/sonnenbatterie-eco56-status.json")
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/rest/devices/battery" || r.ContentLength > 0 {
			t.Error("non-read-only request")
			w.WriteHeader(400)
			return
		}
		w.Write(raw)
	}))
	defer server.Close()
	c := loadP050Voucher(t, "examples/sonnenbatterie-eco56-voucher.json", server.URL+"/rest/devices/battery")
	got, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e != nil || len(got) != 1 || got[0].Err != nil {
		t.Fatalf("legacy mapping: %v %v", e, got)
	}
	for k, want := range map[string]float64{"grid_power_w": 300, "grid_import_energy_kwh": 12000.5, "pv_power_w": 1800, "pv_energy_kwh": 15000, "battery_power_w": -350, "battery_stored_energy_kwh": 7000.5, "soc_percent": 64} {
		if got[0].Values[k] != want {
			t.Fatalf("%s got %v want %v", k, got[0].Values[k], want)
		}
	}
}
func TestWeightedTermsFailsClosed(t *testing.T) {
	w1, w2 := 1.0, -1.0
	cfg := base("http://127.0.0.1:7979")
	cfg.Fields = []fieldConfig{{Key: "power", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &w1, UpperBoundPath: "/max", AboveUpperBound: "zero"}, {Path: "/b", Weight: &w2, UpperBoundPath: "/max", AboveUpperBound: "zero"}}}}
	cfg = validated(t, cfg)
	for _, tc := range []struct {
		doc  string
		want float64
		bad  bool
	}{
		{`{"a":10,"b":3,"max":10}`, 7, false},
		{`{"a":11,"b":3,"max":10}`, -3, false},
		{`{"a":3,"b":11,"max":10}`, 3, false},
		{`{"a":11,"b":12,"max":10}`, 0, false},
		{`{"a":0,"b":0,"max":10}`, 0, false},
		{`{"a":0,"b":0}`, 0, true}, {`{"a":0,"b":0,"max":0}`, 0, true},
		{`{"a":null,"b":2,"max":10}`, 0, true}, {`{"a":0,"b":false,"max":10}`, 0, true},
		{`{"a":3,"b":2,"max":"NaN"}`, 0, true},
	} {
		var data any
		if e := json.Unmarshal([]byte(tc.doc), &data); e != nil {
			t.Fatal(e)
		}
		got, e := mapSample(data, cfg, time.Now())
		if e != nil || (got.Err != nil) != tc.bad {
			t.Fatalf("case %s error %v/%v", tc.doc, e, got.Err)
		}
		if !tc.bad && got.Values["power"] != tc.want {
			t.Fatalf("case %s got %v want %v", tc.doc, got.Values["power"], tc.want)
		}
	}
}
func TestWeightedTermsValidationAndOverflow(t *testing.T) {
	pos, zero, large := 1.0, 0.0, 1000001.0
	for _, f := range []fieldConfig{
		{Key: "x", WeightedTerms: []weightedTerm{}},
		{Key: "x", Path: "/p", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &pos}}},
		{Key: "x", SumPaths: []string{"/p"}, WeightedTerms: []weightedTerm{{Path: "/a", Weight: &pos}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: nil}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &zero}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &large}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "a", Weight: &pos}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &pos, AboveUpperBound: "zero"}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &pos, UpperBoundPath: "/max"}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &pos, UpperBoundPath: "/a", AboveUpperBound: "zero"}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &pos, UpperBoundPath: "/max", AboveUpperBound: "invalid"}}},
		{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &pos}, {Path: "/a", Weight: &pos}}},
	} {
		c := base("http://127.0.0.1")
		c.Fields = []fieldConfig{f}
		if c.validate() == nil {
			t.Fatalf("invalid weighted config accepted: %+v", f)
		}
	}
	c := base("http://127.0.0.1")
	c.Fields = []fieldConfig{{Key: "x", WeightedTerms: []weightedTerm{{Path: "/a", Weight: &pos}, {Path: "/b", Weight: &pos}}}}
	c = validated(t, c)
	got, e := mapSample(map[string]any{"a": 1e308, "b": 1e308}, c, time.Now())
	if e != nil || got.Err == nil {
		t.Fatal("overflow not rejected")
	}
}
