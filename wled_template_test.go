package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestWLEDProfile(t *testing.T) {
	b, _ := os.ReadFile("docs/webthings-gladys-profiles/wled-template/wled-voucher.json")
	var voucher map[string]any
	if e := json.Unmarshal(b, &voucher); e != nil {
		t.Fatal(e)
	}
	c, e := parseConfig(voucher)
	if e != nil {
		t.Fatal(e)
	}
	var r any
	e = json.Unmarshal([]byte(`{"info":{"mac":"aabbccddeeff","name":"Lamp","leds":{"count":60},"ver":"0.14.4"},"state":{"on":false,"bri":42}}`), &r)
	if e != nil {
		t.Fatal(e)
	}
	s, e := mapSample(r, c, time.Now())
	if e != nil || s.Err != nil || s.ID != "aabbccddeeff" || s.Values["on"] != false || s.Values["brightness_raw"] != float64(42) {
		t.Fatalf("%#v %v", s, e)
	}
}
