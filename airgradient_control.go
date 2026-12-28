package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var agSerial = regexp.MustCompile("^[0-9a-f]{12}$")
var agVersion = regexp.MustCompile("^3\\.([0-9]+)\\.([0-9]+)$")

// airgradientBrightness changes one cosmetic display property on a bound,
// explicitly enabled and owner-approved ONE. Existing HTTP Poll must pass its
// vetted makeHTTPClient; no arbitrary caller-provided URL or request body.
func airgradientBrightness(ctx context.Context, client *http.Client, endpoint, serial string, enabled bool, command map[string]any, authorize ...func() bool) error {
	if !enabled {
		return errors.New("AirGradient control disabled")
	}
	if !agSerial.MatchString(serial) {
		return errors.New("invalid bound serial")
	}
	if len(command) != 1 {
		return errors.New("exactly one brightness command required")
	}
	var property string
	var requested float64
	for k, v := range command {
		switch k {
		case "set_display_brightness":
			property = "displayBrightness"
		case "set_led_brightness":
			property = "ledBarBrightness"
		default:
			return errors.New("unsupported AirGradient command")
		}
		switch v := v.(type) {
		case float64:
			requested = v
		case int:
			requested = float64(v)
		case json.Number:
			x, e := v.Float64()
			if e != nil {
				return errors.New("invalid brightness")
			}
			requested = x
		default:
			return errors.New("brightness must be integer")
		}
	}
	if math.IsNaN(requested) || math.IsInf(requested, 0) || math.Trunc(requested) != requested || requested < 0 || requested > 100 {
		return errors.New("brightness must be integer 0..100")
	}
	u, e := url.Parse(endpoint)
	if e != nil || u.Scheme != "http" || u.User != nil || u.Path != "/measures/current" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("unsupported AirGradient measurement endpoint")
	}
	ip, e := netip.ParseAddr(u.Hostname())
	if e != nil || !ip.Is4() || (!ip.IsPrivate() && !ip.IsLoopback()) || ip.IsLinkLocalUnicast() {
		return errors.New("private numeric IPv4 required")
	}
	if !ip.IsLoopback() && u.Port() != "" && u.Port() != "80" {
		return errors.New("only device port 80 supported")
	}
	if client == nil || client.Timeout <= 0 || client.CheckRedirect == nil {
		return errors.New("bounded no-redirect client required")
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil {
		return errors.New("direct transport without proxy required")
	}
	// Fixed numeric address and no redirects; passed transport must enforce operator CIDRs.

	origin := u.Scheme + "://" + u.Host
	call := func(method, path string, body any, out any) error {
		var reader io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			reader = bytes.NewReader(raw)
		}
		req, e := http.NewRequestWithContext(ctx, method, origin+path, reader)
		if e != nil {
			return errors.New("invalid request")
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		c := *client
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		resp, e := c.Do(req)
		if e != nil {
			return errors.New("AirGradient request failed")
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("AirGradient HTTP %d", resp.StatusCode)
		}
		raw, e := io.ReadAll(io.LimitReader(resp.Body, 32769))
		if e != nil || len(raw) > 32768 {
			return errors.New("invalid AirGradient response")
		}
		if out != nil && json.Unmarshal(raw, out) != nil {
			return errors.New("invalid AirGradient JSON")
		}
		return nil
	}
	var measures struct {
		Serial   string `json:"serialno"`
		Model    string `json:"model"`
		Firmware string `json:"firmware"`
	}
	if e := call(http.MethodGet, "/measures/current", nil, &measures); e != nil {
		return e
	}
	if !strings.EqualFold(measures.Serial, serial) || !agONE(measures.Model) || !agFirmware(measures.Firmware) {
		return errors.New("bound serial, ONE model or legacy firmware mismatch")
	}
	var config map[string]any
	if e := call(http.MethodGet, "/config", nil, &config); e != nil {
		return e
	}
	mode, _ := config["configurationControl"].(string)
	model, _ := config["model"].(string)
	// Don't modify configurationControl; in 'both' cloud can supersede a change.
	if !agONE(model) || model != measures.Model || mode != "local" {
		return errors.New("ONE local configuration mode required")
	}
	old, ok := config[property].(float64)
	if !ok || math.Trunc(old) != old || old < 0 || old > 100 {
		return errors.New("unsupported brightness property")
	}
	if ctx.Err() != nil || (len(authorize) != 0 && !authorize[0]()) {
		return errors.New("binding authorization changed")
	}
	if old == requested {
		return nil
	}
	if e := call(http.MethodPut, "/config", map[string]int{property: int(requested)}, nil); e != nil {
		return e
	}
	var after map[string]any
	if e := call(http.MethodGet, "/config", nil, &after); e != nil {
		return e
	}
	actual, ok := after[property].(float64)
	if !ok || actual != requested || after["model"] != model || after["configurationControl"] != "local" {
		return errors.New("brightness readback mismatch")
	}
	// Verify device identity once more after write and config readback.
	var verify struct {
		Serial   string `json:"serialno"`
		Model    string `json:"model"`
		Firmware string `json:"firmware"`
	}
	if e := call(http.MethodGet, "/measures/current", nil, &verify); e != nil {
		return e
	}
	if !strings.EqualFold(verify.Serial, serial) || verify.Model != measures.Model || verify.Firmware != measures.Firmware {
		return errors.New("identity changed")
	}
	return nil
}
func agONE(model string) bool { return model == "I-9PSL" || model == "I-9PSL-DE" }
func agFirmware(version string) bool {
	p := agVersion.FindStringSubmatch(version)
	if len(p) != 3 {
		return false
	}
	minor, e := strconv.Atoi(p[1])
	patch, e2 := strconv.Atoi(p[2])
	return e == nil && e2 == nil && (minor > 0 || patch >= 10)
}
