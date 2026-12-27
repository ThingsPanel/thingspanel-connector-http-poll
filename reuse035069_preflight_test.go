package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestReuse035069ExactHarnessMapping(t *testing.T) {
	raw, err := os.ReadFile("ci/reuse035069/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	var profiles struct {
		Profiles []struct {
			Profile  string         `json:"profile"`
			Config   map[string]any `json:"poll_config"`
			Expected map[string]any `json:"expected"`
			Remote   string         `json:"expected_remote"`
		}
	}
	if err = json.Unmarshal(raw, &profiles); err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles.Profiles {
		t.Run(p.Profile, func(t *testing.T) {
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
					w.WriteHeader(400)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/connect.php":
					fmt.Fprintf(w, `{"serial":"SYNTH-001","timestamp":%d,"power_all":3500,"imported":12300,"exported":0,"plug_state":true,"charge_state":true,"powers":[1000,1200,1300],"currents":[4.4,5.2,5.7],"voltages":[230,231,229],"phases_actual":3,"phases_target":3,"phases_in_use":3,"offered_current":16,"soc_value":42,"version":9}`, time.Now().Unix())
				case "/properties/report":
					fmt.Fprint(w, `{"properties":{"packInputPower":340,"outputPackPower":90,"electricLevel":57}}`)
				default:
					w.WriteHeader(404)
				}
			}))
			defer mock.Close()
			cfg := p.Config
			switch p.Profile {
			case "P035_OPENWB":
				cfg["endpoint"] = mock.URL + "/connect.php"
			case "P069_BATTERY":
				cfg["endpoint"] = mock.URL + "/properties/report"
			default:
				t.Fatal("unexpected profile")
			}
			cfg["interval_seconds"] = 10
			c, e := parseConfig(map[string]any{"poll_config": cfg})
			if e != nil {
				t.Fatal(e)
			}
			out, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
			if e != nil || len(out) != 1 {
				t.Fatalf("poll length or error %v", e)
			}
			if out[0].Err != nil || out[0].ID != p.Remote {
				t.Fatalf("sample identity/mapping %v", out[0].Err)
			}
			for k, v := range p.Expected {
				if !reflect.DeepEqual(out[0].Values[k], v) {
					t.Fatalf("%s got %v expected %v", k, out[0].Values[k], v)
				}
			}
		})
	}
}
