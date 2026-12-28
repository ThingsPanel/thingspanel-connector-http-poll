package main

import (
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

// Freshness is opt-in. The operator must get the path, format/unit and
// maximum age from the exact device's documented data contract.
type freshnessConfig struct {
	Mode          string `json:"mode"`
	MaxAgeSeconds int    `json:"max_age_seconds"`
	AgePath       string `json:"age_path,omitempty"`
	AgeUnit       string `json:"age_unit,omitempty"`
}

func (c pollConfig) validateFreshness() error {
	f := c.Freshness
	if f == nil {
		return nil
	}
	if f.MaxAgeSeconds < 1 || f.MaxAgeSeconds > 86400 {
		return errors.New("freshness max_age_seconds must be 1..86400")
	}
	if c.Pagination.Type != "" && c.Pagination.Type != "none" {
		return errors.New("freshness currently requires unpaged records")
	}
	switch f.Mode {
	case "timestamp":
		if c.TimestampPath == "" || f.AgePath != "" || f.AgeUnit != "" {
			return errors.New("timestamp freshness requires timestamp_path and no age fields")
		}
		switch c.TimestampMode {
		case "rfc3339", "unix", "unix_ms":
		default:
			return errors.New("timestamp freshness requires explicit timestamp_mode")
		}
	case "age":
		if c.TimestampPath != "" || c.TimestampMode != "" || f.AgePath == "" || !validPointer(f.AgePath) {
			return errors.New("age freshness requires age_path and no source timestamp fields")
		}
		if f.AgeUnit != "seconds" && f.AgeUnit != "milliseconds" {
			return errors.New("age freshness requires explicit seconds or milliseconds")
		}
	default:
		return errors.New("unsupported freshness mode")
	}
	return nil
}

var utcRFC3339 = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|\+00:00)$`)

// JSON integers only: deliberately reject strings, booleans, fractional or
// exponential encodings and any value outside signed int64.
func strictNonnegativeInteger(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	x, e := n.Int64()
	return x, e == nil && x >= 0 && len(n) > 0 && n[0] != '-'
}

func strictTimestamp(v any, mode string) (time.Time, error) {
	invalid := errors.New("invalid freshness timestamp")
	if mode == "rfc3339" {
		s, ok := v.(string)
		if !ok || !utcRFC3339.MatchString(s) {
			return time.Time{}, invalid
		}
		t, e := time.Parse(time.RFC3339Nano, s)
		if e != nil || t.Year() < 1970 || t.Year() > 9999 {
			return time.Time{}, invalid
		}
		return t.UTC(), nil
	}
	n, ok := strictNonnegativeInteger(v)
	if !ok {
		return time.Time{}, invalid
	}
	switch mode {
	case "unix":
		if n > 253402300799 {
			return time.Time{}, invalid
		}
		return time.Unix(n, 0).UTC(), nil
	case "unix_ms":
		if n > 253402300799999 {
			return time.Time{}, invalid
		}
		return time.UnixMilli(n).UTC(), nil
	}
	return time.Time{}, invalid
}

// Return the timestamp used for observed_at and a freshness deadline. Relative
// age does not claim an inferred source timestamp: keep the existing poll time.
// Charge the entire request duration against a reported relative age to avoid
// asserting a sample is newer than the evidence supports.
func freshnessTimes(record any, c pollConfig, pollStart, received time.Time) (time.Time, time.Time, error) {
	f := c.Freshness
	if f == nil {
		t, e := timestamp(record, c, pollStart)
		return t, time.Time{}, e
	}
	max := time.Duration(f.MaxAgeSeconds) * time.Second
	if f.Mode == "timestamp" {
		v, ok := lookup(record, c.TimestampPath)
		if !ok || v == nil {
			return time.Time{}, time.Time{}, errors.New("missing freshness timestamp")
		}
		t, e := strictTimestamp(v, c.TimestampMode)
		if e != nil {
			return time.Time{}, time.Time{}, e
		}
		if t.After(received) {
			return time.Time{}, time.Time{}, errors.New("future freshness timestamp")
		}
		deadline := t.Add(max)
		if received.After(deadline) {
			return time.Time{}, time.Time{}, errors.New("stale freshness timestamp")
		}
		return t, deadline, nil
	}
	v, ok := lookup(record, f.AgePath)
	if !ok || v == nil {
		return time.Time{}, time.Time{}, errors.New("missing freshness age")
	}
	n, valid := strictNonnegativeInteger(v)
	unit := time.Second
	if f.AgeUnit == "milliseconds" {
		unit = time.Millisecond
	}
	// Compare before multiplying; prevents overflowing time.Duration.
	if !valid || n > int64(max/unit) {
		return time.Time{}, time.Time{}, errors.New("invalid or stale freshness age")
	}
	deadline := pollStart.Add(max - time.Duration(n)*unit)
	if received.After(deadline) {
		return time.Time{}, time.Time{}, errors.New("stale freshness age")
	}
	return pollStart.UTC(), deadline, nil
}

func (s sample) freshAt(now time.Time) bool {
	return s.FreshUntil.IsZero() || !now.After(s.FreshUntil)
}
