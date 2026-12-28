package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestReuse078ExactHarnessMapping(t *testing.T) {
	raw, e := os.ReadFile("ci/reuse078/profiles.json")
	if e != nil {
		t.Fatal(e)
	}
	var d struct {
		Profiles []struct {
			Profile  string         `json:"profile"`
			Config   map[string]any `json:"poll_config"`
			Expected map[string]any `json:"expected"`
			Remote   string         `json:"expected_remote"`
			Fixture  map[string]any `json:"fixture"`
		}
	}
	if e = json.Unmarshal(raw, &d); e != nil {
		t.Fatal(e)
	}
	if len(d.Profiles) != 2 {
		t.Fatal("profile count")
	}
	for _, p := range d.Profiles {
		t.Run(p.Profile, func(t *testing.T) {
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.RawQuery != "" || r.URL.Path != "/rpc/charger_info.get" || r.Header.Get("Authorization") != "" {
					w.WriteHeader(403)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(p.Fixture)
			}))
			defer mock.Close()
			p.Config["endpoint"] = mock.URL + "/rpc/charger_info.get"
			voucher := map[string]any{"poll_config": p.Config}
			v, _ := json.Marshal(voucher)
			if len(v) > 999 {
				t.Fatal("voucher exceeds platform cap")
			}
			c, e := parseConfig(voucher)
			if e != nil {
				t.Fatal(e)
			}
			out, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
			if e != nil || len(out) != 1 || out[0].Err != nil {
				t.Fatalf("poll failure %v", e)
			}
			if out[0].ID != p.Remote || !reflect.DeepEqual(out[0].Values, p.Expected) {
				t.Fatalf("wrong mapping: %+v", out[0])
			}
		})
	}
}
