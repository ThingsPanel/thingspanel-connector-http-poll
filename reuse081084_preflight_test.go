package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestReuse081084ExactHarnessMapping(t *testing.T) {
	raw, e := os.ReadFile("ci/reuse081084/profiles.json")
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
	if len(d.Profiles) != 3 {
		t.Fatal("profile count")
	}
	for _, p := range d.Profiles {
		t.Run(p.Profile, func(t *testing.T) {
			u, e := url.Parse(p.Config["endpoint"].(string))
			if e != nil {
				t.Fatal(e)
			}
			path := u.Path
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.RawQuery != "" || r.URL.Path != path {
					w.WriteHeader(403)
					return
				}
				switch p.Profile {
				case "P081_CHARGING":
					u, p, ok := r.BasicAuth()
					if !ok || u != "synthetic" || p != "synthetic-only" {
						w.WriteHeader(403)
						return
					}
				case "P081_TRANSACTION":
					if r.Header.Get("Authorization") != "Bearer synthetic-only" {
						w.WriteHeader(403)
						return
					}
				case "P084_TRYDAN":
					if r.Header.Get("Authorization") != "" {
						w.WriteHeader(403)
						return
					}
				default:
					w.WriteHeader(403)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(p.Fixture)
			}))
			defer mock.Close()
			p.Config["endpoint"] = mock.URL + path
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
