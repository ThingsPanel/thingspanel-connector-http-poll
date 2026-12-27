package main

import (
	"context"
	"encoding/json"
	"fmt"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const batterxMock = `{"logtime":"2026-01-02 03:04:05","2913":{"0":-245,"3":600},"1634":{"0":1700},"1121":{"1":-420},"1074":{"1":58}}`
const batterxNoExt = `{"logtime":"2026-01-02 03:04:05","2913":{"0":0},"1634":{"0":0},"1121":{"1":125},"1074":{"1":0}}`

func batterxFixture(t *testing.T, body *atomic.Value, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api.php" || r.URL.RawQuery != "get=currentstate" || r.Header.Get("Authorization") != "" {
			t.Error("fixture got non-approved method/path/query or credential")
			w.WriteHeader(403)
			return
		}
		calls.Add(1)
		fmt.Fprint(w, body.Load().(string))
	}))
}
func batterxProfile(t *testing.T, name, origin string) map[string]any {
	t.Helper()
	raw, e := os.ReadFile("ci/p003-v1410/P003-batterx.json")
	if e != nil {
		t.Fatal(e)
	}
	var d struct {
		Profiles []struct {
			Name string         `json:"profile"`
			Poll map[string]any `json:"poll_config"`
		} `json:"profiles"`
	}
	if e = json.Unmarshal(raw, &d); e != nil {
		t.Fatal(e)
	}
	for _, p := range d.Profiles {
		if p.Name == name {
			p.Poll["endpoint"] = origin + "/api.php?get=currentstate"
			return p.Poll
		}
	}
	t.Fatal("missing profile")
	return nil
}
func TestP003ActualP001Profiles(t *testing.T) {
	var body atomic.Value
	body.Store(batterxMock)
	var req atomic.Int32
	server := batterxFixture(t, &body, &req)
	defer server.Close()
	for _, name := range []string{"local-pv", "external-pv"} {
		t.Run(name, func(t *testing.T) {
			c, e := parseConfig(map[string]any{"poll_config": batterxProfile(t, name, server.URL)})
			if e != nil {
				t.Fatal(e)
			}
			a, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
			if e != nil || len(a) != 1 || a[0].Err != nil {
				t.Fatalf("profile poll %v %v", a, e)
			}
			expected := map[string]any{"grid_power_w": float64(-245), "pv_local_power_w": float64(1700), "battery_power_w": float64(420), "soc_pct": float64(58), "source_logtime": "2026-01-02 03:04:05", "pv_total_power_w": float64(1700)}
			if name == "external-pv" {
				expected["pv_total_power_w"] = float64(2300)
				expected["pv_external_power_w"] = float64(600)
			}
			if len(a[0].Values) != len(expected) {
				t.Fatal("wrong telemetry fields")
			}
			for k, v := range expected {
				if a[0].Values[k] != v {
					t.Fatalf("wrong %s=%v", k, a[0].Values[k])
				}
			}
		})
	}
	if req.Load() != 2 {
		t.Fatal("each profile must use one vendor endpoint")
	}
	body.Store(batterxNoExt)
	for _, name := range []string{"local-pv", "external-pv"} {
		c, e := parseConfig(map[string]any{"poll_config": batterxProfile(t, name, server.URL)})
		if e != nil {
			t.Fatal(e)
		}
		a, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
		if e != nil || len(a) != 1 {
			t.Fatal("missing device identity")
		}
		if name == "external-pv" && a[0].Err == nil {
			t.Fatal("external meter omitted, but incorrectly accepted")
		}
		if name == "local-pv" && (a[0].Err != nil || a[0].Values["soc_pct"] != float64(0) || a[0].Values["battery_power_w"] != float64(-125) || a[0].Values["pv_total_power_w"] != float64(0)) {
			t.Fatal("zero or direction incorrect")
		}
	}
}
func TestP003ActualSDKDiscoveryLifecycle(t *testing.T) {
	var body atomic.Value
	body.Store(batterxMock)
	var req atomic.Int32
	upstream := batterxFixture(t, &body, &req)
	defer upstream.Close()
	v := map[string]any{"poll_config": batterxProfile(t, "external-pv", upstream.URL)}
	info := sdk.ConnectorInfo{ServiceIdentifier: "http-poll", InstanceID: "p003-test"}
	h := newHandler(info)
	server := httptest.NewServer(sdk.NewServer(info, h))
	defer server.Close()
	res, e := http.Get(server.URL + "/api/v1/plugin/device/list?voucher=" + url.QueryEscape(marshal(v)))
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	var d struct {
		Data sdk.DeviceListResponse `json:"data"`
	}
	if json.NewDecoder(res.Body).Decode(&d) != nil || len(d.Data.List) != 1 {
		t.Fatal("discovery failed")
	}
	dev := d.Data.List[0]
	pc := parseMap(dev.ProtocolConfig)
	if pc["device_number"] != dev.DeviceNumber || pc["remote_id"] != "batterx-home-asset" || len(pc) != 2 {
		t.Fatal("legacy identity contract")
	}
	v["remote_id"] = pc["remote_id"]
	v["device_number"] = pc["device_number"]
	ctx := context.Background()
	if e = h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "bound", AccessToken: "fake-platform-token", DeviceConfig: v}); e != nil {
		t.Fatal(e)
	}
	var states []bool
	h.publishOverride = func(id, tok string, p map[string]any, on bool) error {
		states = append(states, on)
		if id != "bound" || tok != "fake-platform-token" {
			t.Error("wrong platform identity")
		}
		if on && p["pv_total_power_w"] != float64(2300) {
			t.Error("wrong runtime mapping")
		}
		if !on && p != nil {
			t.Error("offline leaked readings")
		}
		return nil
	}
	old := h.jobs()[0]
	h.runJob(ctx, old)
	h.runJob(ctx, old)
	if len(states) != 1 || !states[0] {
		t.Fatal("initial sample/cache")
	}
	reset := func() {
		s, e := h.stateFor(old.cfg)
		if e != nil {
			t.Fatal(e)
		}
		s.mu.Lock()
		s.next = time.Time{}
		s.mu.Unlock()
	}
	body.Store(batterxNoExt)
	reset()
	h.runJob(ctx, old)
	body.Store(batterxMock)
	reset()
	h.runJob(ctx, old)
	if len(states) != 3 || states[1] || !states[2] {
		t.Fatal("missing field offline/recovery")
	}
	if e = h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "bound"}); e != nil {
		t.Fatal(e)
	}
	h.runJob(ctx, old)
	if len(states) != 3 {
		t.Fatal("unbound published")
	}
	// No command API is exposed: the P001 handler's SDK rejects writes.
	r, e := http.Post(server.URL+"/api/v1/device/command", "application/json", strings.NewReader(`{"device_id":"bound","command":{"set":1}}`))
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	if r.StatusCode >= 200 && r.StatusCode < 300 {
		t.Fatal("command accepted")
	}
}
