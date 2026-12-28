package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestAirGradientProfile(t *testing.T) {
	b, e := os.ReadFile("docs/webthings-gladys-profiles/airgradient/airgradient-voucher.example.json")
	if e != nil {
		t.Fatal(e)
	}
	var voucher map[string]any
	if e = json.Unmarshal(b, &voucher); e != nil {
		t.Fatal(e)
	}
	c, e := parseConfig(voucher)
	if e != nil {
		t.Fatal(e)
	}
	var raw any
	if e = json.Unmarshal([]byte(`{"rco2":700,"pm02":3.7,"atmp":23.5,"rhum":45.1}`), &raw); e != nil {
		t.Fatal(e)
	}
	s, e := mapSample(raw, c, time.Now())
	if e != nil || s.Err != nil || s.Values["co2_ppm"] != float64(700) || s.Values["pm25_ugm3"] != 3.7 || s.Values["temperature_c"] != 23.5 || s.Values["humidity_pct"] != 45.1 {
		t.Fatalf("%+v %v", s, e)
	}
}
