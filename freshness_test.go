package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestFreshnessConfigValidation(t *testing.T) {
	cases := []struct {
		extra string
		good  bool
	}{
		{`"freshness":null`, false},
		{`"Freshness":null`, false},
		{`"freshness":{}`, false},
		{`"freshness":{"mode":"timestamp","max_age_seconds":30},"timestamp_path":"/ts"`, false},
		{`"freshness":{"mode":"timestamp","max_age_seconds":30},"timestamp_path":"/ts","timestamp_mode":"unix_ms"`, true},
		{`"freshness":{"mode":"timestamp","max_age_seconds":0},"timestamp_path":"/ts","timestamp_mode":"unix_ms"`, false},
		{`"freshness":{"mode":"timestamp","max_age_seconds":86401},"timestamp_path":"/ts","timestamp_mode":"unix_ms"`, false},
		{`"freshness":{"mode":"timestamp","max_age_seconds":30,"age_unit":"seconds"},"timestamp_path":"/ts","timestamp_mode":"unix_ms"`, false},
		{`"freshness":{"mode":"age","max_age_seconds":10,"age_path":"/age","age_unit":"milliseconds"}`, true},
		{`"freshness":{"mode":"age","max_age_seconds":10,"age_path":"/age"}`, false},
		{`"freshness":{"mode":"age","max_age_seconds":10,"age_path":"age","age_unit":"seconds"}`, false},
		{`"freshness":{"mode":"age","max_age_seconds":10,"age_path":"/age","age_unit":"minutes"}`, false},
		{`"freshness":{"mode":"age","max_age_seconds":10,"age_path":"/age","age_unit":"seconds"},"timestamp_path":"/ts"`, false},
		{`"freshness":{"mode":"age","max_age_seconds":10,"age_path":"/age","age_unit":"seconds"},"timestamp_mode":"unix"`, false},
		{`"freshness":{"mode":"age","max_age_seconds":10,"age_path":"/age","age_unit":"seconds","typo":true}`, false},
		{`"freshness":{"mode":"age","max_age_seconds":10,"age_path":"/age","age_unit":"seconds"},"pagination":{"type":"page"}`, false},
	}
	for _, c := range cases {
		_, err := parseConfig(map[string]any{"poll_config": `{"endpoint":"http://example.org/meter","static_device_id":"one","fields":[{"key":"p","path":"/p"}],` + c.extra + `}`})
		if (err == nil) != c.good {
			t.Errorf("%s err=%v", c.extra, err)
		}
	}
}
func TestFreshnessStrictTimestampAndAge(t *testing.T) {
	start := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	received := start.Add(250 * time.Millisecond)
	cases := []struct {
		mode, raw string
		good      bool
		offset    time.Duration
	}{
		{"unix_ms", fmt.Sprint(start.UnixMilli() - 9750), true, -9750 * time.Millisecond},
		{"unix_ms", fmt.Sprint(start.UnixMilli() - 9751), false, 0},
		{"unix_ms", fmt.Sprint(received.UnixMilli() + 1), false, 0},
		{"unix_ms", fmt.Sprintf("%q", fmt.Sprint(start.UnixMilli())), false, 0},
		{"unix_ms", "null", false, 0},
		{"unix_ms", "true", false, 0},
		{"unix_ms", "9223372036854775808", false, 0},
		{"unix_ms", "253402300800000", false, 0},
		{"unix_ms", "1e20", false, 0},
		{"unix_ms", fmt.Sprint(start.UnixMilli()) + ".0", false, 0},
		{"unix", fmt.Sprint(start.Unix()), true, 0},
		{"unix", fmt.Sprint(start.UnixMilli()), false, 0},
		{"rfc3339", `"2026-12-28T01:00:00.125Z"`, true, 125 * time.Millisecond},
		{"rfc3339", `"2026-12-28T01:00:00+00:00"`, true, 0},
		{"rfc3339", `"2026-12-28T02:00:00+01:00"`, false, 0},
		{"rfc3339", `"2026-12-28T01:00:00,125Z"`, false, 0},
		{"rfc3339", `"2026-12-28T01:00:00.250000001Z"`, false, 0},
		{"rfc3339", `"2026-12-28T01:00:00"`, false, 0},
		{"seconds", "0", true, 0},
		{"seconds", "9", true, 0},
		{"seconds", "10", false, 0},
		{"seconds", "-0", false, 0},
		{"seconds", "-1", false, 0},
		{"seconds", "1.0", false, 0},
		{"seconds", "1e0", false, 0},
		{"seconds", "9223372036854775807", false, 0},
		{"seconds", "\"1\"", false, 0},
		{"seconds", "null", false, 0},
		{"seconds", "false", false, 0},
		{"milliseconds", "9750", true, 0},
		{"milliseconds", "9751", false, 0},
	}
	for _, tc := range cases {
		t.Run(tc.mode+tc.raw, func(t *testing.T) {
			var obj any
			d := json.NewDecoder(strings.NewReader(`{"power":1,"time":` + tc.raw + `}`))
			d.UseNumber()
			if err := d.Decode(&obj); err != nil {
				t.Fatal(err)
			}
			c := base("http://example.org")
			c.Freshness = &freshnessConfig{Mode: "timestamp", MaxAgeSeconds: 10}
			if tc.mode == "seconds" || tc.mode == "milliseconds" {
				c.Freshness.Mode = "age"
				c.Freshness.AgePath = "/time"
				c.Freshness.AgeUnit = tc.mode
			} else {
				c.TimestampPath = "/time"
				c.TimestampMode = tc.mode
			}
			c = validated(t, c)
			s, e := mapSampleAt(obj, c, start, received)
			if e != nil || (s.Err == nil) != tc.good {
				t.Fatalf("unexpected sample %+v err=%v", s, e)
			}
			if tc.good && (!s.Observed.Equal(start.Add(tc.offset)) || s.FreshUntil.IsZero() || !s.freshAt(s.FreshUntil) || s.freshAt(s.FreshUntil.Add(time.Nanosecond))) {
				t.Fatal("timestamp or boundary incorrect", s)
			}
			if !tc.good && len(s.Values) != 0 {
				t.Fatal("stale values mapped")
			}
			missing, _ := mapSampleAt(map[string]any{"power": json.Number("1")}, c, start, received)
			if missing.Err == nil || len(missing.Values) != 0 {
				t.Fatal("missing freshness accepted")
			}
		})
	}
}
func TestFreshnessNoGatePreservesLegacyTimestampAndGroup(t *testing.T) {
	c := validated(t, base("http://example.org"))
	old := groupKey(c)
	c2, e := parseConfig(voucher(c, "one"))
	if e != nil || groupKey(c2) != old || c2.Freshness != nil {
		t.Fatal("default changed", e)
	}
	c.TimestampPath = "/ts"
	c.TimestampMode = "unix_ms"
	t0 := time.Now()
	s, e := mapSampleAt(map[string]any{"ts": "1700000000123", "power": json.Number("7")}, c, t0, t0)
	if e != nil || s.Err != nil || s.Values["power"] != 7.0 || !s.FreshUntil.IsZero() {
		t.Fatal("legacy timestamp behavior changed", s, e)
	}
}
func TestFreshnessRejectsPublishAndExpiredCacheThenRecovers(t *testing.T) {
	var mode atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case 1:
			fmt.Fprintf(w, `{"power":999,"ts":%d}`, time.Now().Add(-time.Minute).UnixMilli())
		case 2:
			fmt.Fprintf(w, `{"power":999,"ts":%d}`, time.Now().Add(time.Minute).UnixMilli())
		case 3:
			fmt.Fprint(w, `{"power":999}`)
		default:
			fmt.Fprintf(w, `{"power":%d,"ts":%d}`, mode.Load(), time.Now().UnixMilli())
		}
	}))
	defer srv.Close()
	c := base(srv.URL)
	c.TimestampPath = "/ts"
	c.TimestampMode = "unix_ms"
	c.Freshness = &freshnessConfig{Mode: "timestamp", MaxAgeSeconds: 5}
	c = validated(t, c)
	h := newHandler(sdk.ConnectorInfo{ServiceIdentifier: "http-poll"})
	ctx := context.Background()
	if e := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "bound", DeviceConfig: voucher(c, "one"), AccessToken: "synthetic"}); e != nil {
		t.Fatal(e)
	}
	var got []any
	var statuses []bool
	h.publishOverride = func(id, token string, payload map[string]any, online bool) error {
		statuses = append(statuses, online)
		if payload != nil {
			got = append(got, payload["power"])
		}
		return nil
	}
	st, _ := h.stateFor(c)
	for i := int32(0); i < 5; i++ {
		mode.Store(i)
		setDue(st)
		h.runJob(ctx, h.jobs()[0])
	}
	if len(got) != 2 || got[0] != 0.0 || got[1] != 4.0 || len(statuses) != 5 || !statuses[0] || statuses[1] || statuses[2] || statuses[3] || !statuses[4] {
		t.Fatal("stale or future sample published", got, statuses)
	}
	// A valid discovery result can be cached before the binding worker runs.
	st.mu.Lock()
	st.seq++
	st.samples = []sample{{ID: "one", Values: map[string]any{"power": 999.0}, Observed: time.Now().Add(-time.Minute), FreshUntil: time.Now().Add(-time.Second)}}
	st.next = time.Now().Add(time.Minute)
	st.mu.Unlock()
	h.runJob(ctx, h.jobs()[0])
	if len(got) != 2 || len(statuses) != 6 || statuses[5] {
		t.Fatal("expired cached sample published", got, statuses)
	}
}

func TestFreshnessCozifyExactDraftVoucher(t *testing.T) {
	raw, err := os.ReadFile("ci/v1410/T053-cozify.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Profiles []struct {
			PollConfig map[string]any `json:"poll_config"`
		} `json:"profiles"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil || len(doc.Profiles) != 1 {
		t.Fatal(err)
	}
	p := doc.Profiles[0].PollConfig
	p["freshness"] = map[string]any{"mode": "timestamp", "max_age_seconds": 20}
	p["endpoint"] = "http://172.31.219.240:8080/meter"
	p["static_device_id"] = "TP819-COZIFY-LAB-1"
	p["interval_seconds"] = 5
	c, e := parseConfig(map[string]any{"poll_config": p})
	if e != nil || len(c.Fields) != 10 {
		t.Fatal("actual template voucher rejected", e)
	}
	full, err := json.Marshal(map[string]any{"poll_config": p})
	if err != nil || len(full) <= 999 {
		t.Fatal("expected full voucher exceeds stock 999-byte limit", len(full), err)
	}
	for _, f := range p["fields"].([]any) {
		m := f.(map[string]any)
		if m["scale"] == float64(1) {
			delete(m, "scale")
		}
		if m["offset"] == float64(0) {
			delete(m, "offset")
		}
		if m["required"] == true {
			delete(m, "required")
		}
	}
	delete(p, "auth")
	compact, e := json.Marshal(map[string]any{"poll_config": p})
	if e != nil || len(compact) > 999 {
		t.Fatal("compact exact voucher too large", len(compact), e)
	}
	d, e := parseConfig(map[string]any{"poll_config": p})
	if e != nil || d.Auth.Type != "none" || len(d.Fields) != 10 {
		t.Fatal("compact voucher semantics", e)
	}
	now := time.Now()
	baseline := map[string]any{"type": "HAN_METER_MESSAGE", "ts": json.Number(fmt.Sprint(now.UnixMilli())), "pi": []any{json.Number("350")}, "pe": []any{json.Number("0")}, "ic": json.Number("123.5"), "ec": json.Number("2.1"), "u": []any{json.Number("230"), json.Number("231"), json.Number("229")}, "i": []any{json.Number("1"), json.Number("2"), json.Number("3")}}
	before, e := mapSampleAt(baseline, c, now, now)
	after, e2 := mapSampleAt(baseline, d, now, now)
	if e != nil || e2 != nil || before.Err != nil || after.Err != nil || !reflect.DeepEqual(before, after) || len(after.Values) != 10 {
		t.Fatal("default compression changed complete sample", before, after, e, e2)
	}
	delete(baseline, "u")
	before, e = mapSampleAt(baseline, c, now, now)
	after, e2 = mapSampleAt(baseline, d, now, now)
	if e != nil || e2 != nil || before.Err != nil || after.Err != nil || !reflect.DeepEqual(before, after) || len(after.Values) != 7 {
		t.Fatal("default compression changed optional fields", before, after, e, e2)
	}
}
