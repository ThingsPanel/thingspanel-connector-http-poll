package main

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestExplicitIntegerApplicationStatus(t *testing.T) {
	one := int64(1)
	for _, tc := range []struct {
		name, payload string
		accept        bool
	}{
		{"recent", `{"hm":1,"power":321}`, true},
		{"zero reading", `{"hm":1,"power":0}`, true},
		{"stale", `{"hm":2,"power":321}`, false},
		{"error", `{"hm":3,"power":321}`, false},
		{"missing", `{"power":321}`, false},
		{"null", `{"hm":null,"power":321}`, false},
		{"string", `{"hm":"1","power":321}`, false},
		{"boolean", `{"hm":true,"power":321}`, false},
		{"decimal", `{"hm":1.0,"power":321}`, false},
		{"exponent", `{"hm":1e0,"power":321}`, false},
		{"overflow", `{"hm":9223372036854775808,"power":321}`, false},
		{"noninteger", `{"hm":1.0000000000000001,"power":321}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := serveJSON(tc.payload)
			defer srv.Close()
			c := base(srv.URL)
			c.SuccessPath = "/hm"
			c.SuccessValueInteger = &one
			c = validated(t, c)
			out, err := poll(context.Background(), c, makeHTTPClient(c), time.Now())
			if tc.accept {
				if err != nil || len(out) != 1 || out[0].Err != nil {
					t.Fatalf("valid sample rejected: %v", err)
				}
			} else if err == nil || len(out) != 0 {
				t.Fatal("invalid/stale response accepted")
			}
		})
	}
}
func TestIntegerStatusConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, gate string
		accept     bool
	}{
		{"legacy", `,"success_path":"/message","success_value":"SUCCESS"`, true},
		{"integer", `,"success_path":"/hm","success_value_integer":1`, true},
		{"zero", `,"success_path":"/hm","success_value_integer":0`, true},
		{"both", `,"success_path":"/hm","success_value_integer":1,"success_value":"1"`, false},
		{"path only", `,"success_path":"/hm"`, false},
		{"integer only", `,"success_value_integer":1`, false},
		{"string integer", `,"success_path":"/hm","success_value_integer":"1"`, false},
		{"float", `,"success_path":"/hm","success_value_integer":1.0`, false},
		{"bool", `,"success_path":"/hm","success_value_integer":true`, false},
		{"null integer", `,"success_path":"/hm","success_value_integer":null`, false},
		{"null without path", `,"success_value_integer":null`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseConfig(map[string]any{"poll_config": `{"endpoint":"http://localhost/data.json","static_device_id":"meter","fields":[{"key":"power","path":"/w"}]` + tc.gate + "}"})
			if (err == nil) != tc.accept {
				t.Fatalf("validation mismatch %v", err)
			}
		})
	}
}

// Both existing independent gates must remain conjunctive after reconciliation.
func TestIntegerStatusAndFreshnessCombined(t *testing.T) {
	one := int64(1)
	now := time.Now().UTC()
	for _, tc := range []struct {
		name, hm string
		age      time.Duration
		good     bool
	}{
		{"fresh matching", "1", time.Second, true},
		{"fresh wrong state", "2", time.Second, false},
		{"stale matching", "1", 30 * time.Second, false},
		{"future matching", "1", -time.Minute, false},
		{"string status", "\"1\"", time.Second, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := fmt.Sprintf("{\"hm\":%s,\"power\":0,\"ts\":%d}", tc.hm, now.Add(-tc.age).UnixMilli())
			srv := serveJSON(raw)
			defer srv.Close()
			c := base(srv.URL)
			c.SuccessPath = "/hm"
			c.SuccessValueInteger = &one
			c.TimestampPath = "/ts"
			c.TimestampMode = "unix_ms"
			c.Freshness = &freshnessConfig{Mode: "timestamp", MaxAgeSeconds: 10}
			c = validated(t, c)
			out, err := poll(context.Background(), c, makeHTTPClient(c), now)
			good := err == nil && len(out) == 1 && out[0].Err == nil
			if good != tc.good {
				t.Fatalf("unexpected combined gate result: %v", err)
			}
			if good && out[0].Values["power"] != float64(0) {
				t.Fatal("actual zero not preserved")
			}
		})
	}
}
