package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

var smartThingsDevice = regexp.MustCompile(`^/v1/devices/[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}/status$`)

func validateControl(c pollConfig) error {
	if c.ControlProfile == "" {
		return nil
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.RawQuery != "" || u.RawPath != "" || c.RecordsPath != "" || c.Pagination.Type != "none" {
		return errors.New("control requires a single device endpoint without query or pagination")
	}
	mapping := func(key, path string) bool {
		for _, f := range c.Fields {
			if f.Key == key && f.Path == path && f.Scale == nil && f.Offset == 0 && f.Unit == "" && len(f.SumPaths) == 0 {
				return true
			}
		}
		return false
	}
	switch c.ControlProfile {
	case "wled":
		if u.Path != "/json" || c.DeviceIDPath != "/info/mac" || !mapping("on", "/state/on") || !mapping("brightness_raw", "/state/bri") {
			return errors.New("WLED control requires /json and /info/mac identity")
		}
	case "airgradient-one":
		ip, e := netip.ParseAddr(u.Hostname())
		if e != nil || !ip.Is4() || (!ip.IsPrivate() && !ip.IsLoopback()) || ip.IsLinkLocalUnicast() ||
			u.Scheme != "http" || u.Path != "/measures/current" || u.User != nil || u.Fragment != "" || u.ForceQuery ||
			(!ip.IsLoopback() && u.Port() != "" && u.Port() != "80") || c.Auth.Type != "none" ||
			c.DeviceIDPath != "/serialno" || c.StaticDeviceID != "" {
			return errors.New("AirGradient ONE control requires unauthenticated private numeric LAN endpoint and exact serial identity")
		}
	case "smartthings-switch":
		if u.Scheme != "https" || u.Host != "api.smartthings.com" || !smartThingsDevice.MatchString(u.Path) || c.Auth.Type != "bearer" || c.StaticDeviceID != strings.Split(u.Path, "/")[3] || !mapping("switch_state", "/components/main/switch/switch/value") {
			return errors.New("SmartThings control requires canonical authorized device endpoint and matching static UUID")
		}
	default:
		return errors.New("unknown control profile")
	}
	return nil
}

func controlRequest(c pollConfig, method string, params map[string]any) (*url.URL, map[string]any, string, any, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil {
		return nil, nil, "", nil, err
	}
	if len(params) != 1 {
		return nil, nil, "", nil, errors.New("exactly one command parameter required")
	}
	switch c.ControlProfile {
	case "wled":
		u.Path = "/json/state"
		switch method {
		case "set_power":
			on, ok := params["on"].(bool)
			if ok {
				return u, map[string]any{"on": on, "v": true}, "on", on, nil
			}
		case "set_brightness":
			b, ok := params["brightness"].(float64)
			if ok && b >= 1 && b <= 255 && b == float64(int(b)) {
				return u, map[string]any{"bri": int(b), "v": true}, "brightness_raw", b, nil
			}
		}
	case "airgradient-one":
		if method == "set_display_brightness" || method == "set_led_brightness" {
			v, ok := params["brightness"].(float64)
			if ok && v >= 0 && v <= 100 && v == float64(int(v)) {
				u.Path = "/config"
				return u, map[string]any{method: v}, "", nil, nil
			}
		}
	case "smartthings-switch":
		u.Path = strings.TrimSuffix(u.Path, "/status") + "/commands"
		if method == "set_power" {
			on, ok := params["on"].(bool)
			if ok {
				action := "off"
				if on {
					action = "on"
				}
				return u, map[string]any{"commands": []any{map[string]any{"component": "main", "capability": "switch", "command": action}}}, "switch_state", action, nil
			}
		}
	}
	return nil, nil, "", nil, errors.New("unsupported command or invalid typed parameter")
}

func postControl(ctx context.Context, c pollConfig, client *http.Client, u *url.URL, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(raw))
	if err != nil {
		return errors.New("invalid command request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	switch c.Auth.Type {
	case "basic":
		req.SetBasicAuth(c.Auth.Username, c.Auth.Password)
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+c.Auth.Token)
	case "header":
		req.Header.Set(c.Auth.HeaderName, c.Auth.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("command transport uncertain; no retry")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("command HTTP status %d; no retry", resp.StatusCode)
	}
	raw, err = io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(raw) > maxBody {
		return errors.New("command response unavailable")
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return errors.New("invalid command response")
	}
	if c.ControlProfile == "smartthings-switch" {
		results, ok := doc["results"].([]any)
		if !ok || len(results) != 1 {
			return errors.New("command acceptance not confirmed")
		}
		row, ok := results[0].(map[string]any)
		if !ok || row["status"] != "ACCEPTED" {
			return errors.New("SmartThings rejected command")
		}
	} else if _, ok := doc["error"]; ok {
		return errors.New("WLED rejected command")
	}
	return nil
}

// Explicit bounded command executor. Only existing bound identities may be
// selected. Serialized with poll group and binding mutation; never use an
// arbitrary input URL/method/payload. HTTP is an optional SDK test adapter;
// Community managed MQTT downlink integration is a separate release gate.
func (h *handler) OnCommand(ctx context.Context, req sdk.CommandRequest) (sdk.CommandResponse, error) {
	if !h.enableControl {
		return sdk.CommandResponse{OK: false, Message: "operator has not enabled HTTP test callbacks"}, nil
	}
	return h.executeCommand(ctx, req, 0)
}

func (h *handler) executeCommand(ctx context.Context, req sdk.CommandRequest, requestedGeneration uint64) (sdk.CommandResponse, error) {
	fail := func(msg string) (sdk.CommandResponse, error) {
		return sdk.CommandResponse{OK: false, Message: msg}, nil
	}

	h.mu.Lock()
	b := h.bound[req.DeviceID]
	if b == nil || (requestedGeneration != 0 && b.generation != requestedGeneration) {
		h.mu.Unlock()
		return fail("unknown binding")
	}
	c, remote, generation, life := b.config, b.remoteID, b.generation, b.lifetime
	number, token, cfg := b.platformNumber, b.token, clone(b.raw)
	h.mu.Unlock()
	if c.ControlProfile == "" {
		return fail("read-only binding")
	}
	if len(req.Command) != 2 {
		return fail("invalid command envelope")
	}
	method, ok := req.Command["method"].(string)
	params, pok := req.Command["params"].(map[string]any)
	if !ok || !pok {
		return fail("invalid command envelope")
	}
	u, payload, key, expected, err := controlRequest(c, method, params)
	if err != nil {
		return fail(err.Error())
	}
	state, err := h.stateFor(c)
	if err != nil {
		return fail("control state unavailable")
	}
	endpointHash := sha256.Sum256([]byte(u.Scheme + "://" + u.Host + u.Path))
	stripe := &h.commandEndpoints[endpointHash[0]%64]
	stripe.Lock()
	defer stripe.Unlock()
	state.mu.Lock()
	defer state.mu.Unlock()
	current := func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		b := h.bound[req.DeviceID]
		return b != nil && b.generation == generation && life.Err() == nil
	}
	if !current() {
		return fail("binding changed")
	}
	if time.Now().Before(state.nextCommand) {
		return fail("command rate limit")
	}
	if ctx.Err() != nil {
		return fail("cancelled command")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutSeconds)*time.Second)
	defer cancel()
	stop := context.AfterFunc(life, cancel)
	defer stop()
	if c.ControlProfile == "airgradient-one" {
		// The helper verifies /measures/current serial/model/firmware and /config local authority.
		// Authorization runs immediately before the single PUT (or idempotent success); the
		// existing endpoint stripe, poll state lock and binding lifetime are held throughout.
		authorize := func() bool {
			if !current() || ctx.Err() != nil {
				return false
			}
			if requestedGeneration != 0 && (!h.managedControl || h.freshRoute == nil || !h.freshRoute(ctx, req.DeviceID, number, token, cfg)) {
				return false
			}
			return current() && ctx.Err() == nil
		}
		state.nextCommand = time.Now().Add(2 * time.Second)
		state.next = time.Time{}
		if err := airgradientBrightness(ctx, state.client, c.Endpoint, remote, true, payload, authorize); err != nil {
			return fail(err.Error())
		}
		if !current() || ctx.Err() != nil {
			return fail("binding changed after readback")
		}
		return sdk.CommandResponse{OK: true, Message: "requested ONE brightness verified by independent GET"}, nil
	}
	samples, err := poll(ctx, c, state.client, time.Now())
	if err != nil || len(samples) != 1 || samples[0].ID != remote || samples[0].Err != nil {
		return fail("device identity or readback unavailable")
	}
	// Required capability/mapping must exist before writing.
	if _, ok := samples[0].Values[key]; !ok {
		return fail("device field unavailable")
	}
	if !current() || ctx.Err() != nil {
		return fail("binding changed before write")
	}
	if requestedGeneration != 0 && (!h.managedControl || h.freshRoute == nil || !h.freshRoute(ctx, req.DeviceID, number, token, cfg)) {
		return fail("binding authorization changed before write")
	}
	if !current() || ctx.Err() != nil {
		return fail("binding changed before write")
	}
	state.nextCommand = time.Now().Add(2 * time.Second)
	if err := postControl(ctx, c, state.client, u, payload); err != nil {
		state.next = time.Time{}
		return fail(err.Error())
	}
	state.next = time.Time{}
	for {
		samples, err = poll(ctx, c, state.client, time.Now())
		if err == nil && len(samples) == 1 && samples[0].ID == remote && samples[0].Err == nil {
			got := samples[0].Values[key]
			if reflect.DeepEqual(got, expected) && current() && ctx.Err() == nil {
				// A successful readback is evidence of matching state, not proof of causal execution.
				return sdk.CommandResponse{OK: true, Message: "requested state verified by independent GET"}, nil
			}
		}
		select {
		case <-ctx.Done():
			return fail("write accepted but desired state not verified; no retry")
		case <-time.After(500 * time.Millisecond):
		}
	}
}
