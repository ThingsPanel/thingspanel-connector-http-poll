package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func fixture(t *testing.T, mode, model, firmware string, ignore bool) (*httptest.Server, *int) {
	t.Helper()
	brightness := 50
	led := 70
	writes := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/measures/current":
			if r.Method != "GET" {
				t.Error("unexpected measure write")
				w.WriteHeader(405)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"serialno": "aabbccddeeff", "model": model, "firmware": firmware})
		case "/config":
			if r.Method == "PUT" {
				writes++
				var m map[string]int
				if json.NewDecoder(r.Body).Decode(&m) != nil || len(m) != 1 {
					t.Error("unexpected body")
					w.WriteHeader(400)
					return
				}
				if x, ok := m["displayBrightness"]; ok && !ignore {
					brightness = x
				} else if x, ok := m["ledBarBrightness"]; ok && !ignore {
					led = x
				}
				return
			}
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"model": model, "configurationControl": mode, "displayBrightness": brightness, "ledBarBrightness": led})
		default:
			w.WriteHeader(404)
		}
	}))
	return s, &writes
}
func safeClient(s *httptest.Server) *http.Client {
	c := s.Client()
	c.Timeout = time.Second
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}
func TestBrightnessReadback(t *testing.T) {
	s, n := fixture(t, "local", "I-9PSL-DE", "3.1.4", false)
	defer s.Close()
	c := safeClient(s)
	u := s.URL + "/measures/current"
	for _, cmd := range []map[string]any{{"set_display_brightness": 42}, {"set_led_brightness": 90}, {"set_display_brightness": 42}} {
		if e := airgradientBrightness(context.Background(), c, u, "aabbccddeeff", true, cmd); e != nil {
			t.Fatal(e)
		}
	}
	if *n != 2 {
		t.Fatal(*n)
	}
}
func TestInvalidCommands(t *testing.T) {
	s, n := fixture(t, "local", "I-9PSL", "3.0.10", false)
	defer s.Close()
	c := safeClient(s)
	for _, cmd := range []map[string]any{{"set_display_brightness": 101}, {"set_display_brightness": 1.5}, {"set_display_brightness": "50"}, {"co2CalibrationRequested": true}, {"set_display_brightness": 20, "set_led_brightness": 2}} {
		if e := airgradientBrightness(context.Background(), c, s.URL+"/measures/current", "aabbccddeeff", true, cmd); e == nil {
			t.Fatal(cmd)
		}
	}
	if e := airgradientBrightness(context.Background(), c, s.URL+"/measures/current", "aa00bb00cc00", true, map[string]any{"set_display_brightness": 10}); e == nil {
		t.Fatal("wrong serial")
	}
	if e := airgradientBrightness(context.Background(), c, s.URL+"/measures/current", "aabbccddeeff", false, map[string]any{"set_display_brightness": 10}); e == nil {
		t.Fatal("disabled")
	}
	if *n != 0 {
		t.Fatal("unexpected writes")
	}
}
func TestCapabilityGuards(t *testing.T) {
	for _, v := range [][3]string{{"both", "I-9PSL", "3.1.4"}, {"cloud", "I-9PSL", "3.1.4"}, {"local", "O-1PST", "3.1.4"}, {"local", "I-9PSL", "3.0.9"}, {"local", "I-9PSL", "4.0.0"}} {
		s, n := fixture(t, v[0], v[1], v[2], false)
		if e := airgradientBrightness(context.Background(), safeClient(s), s.URL+"/measures/current", "aabbccddeeff", true, map[string]any{"set_led_brightness": 0}); e == nil {
			t.Fatal(v)
		}
		s.Close()
		if *n != 0 {
			t.Fatal(v)
		}
	}
}
func TestReadbackMismatch(t *testing.T) {
	s, n := fixture(t, "local", "I-9PSL", "3.1.4", true)
	defer s.Close()
	if e := airgradientBrightness(context.Background(), safeClient(s), s.URL+"/measures/current", "aabbccddeeff", true, map[string]any{"set_led_brightness": 0}); e == nil {
		t.Fatal("false success")
	}
	if *n != 1 {
		t.Fatal(*n)
	}
}
