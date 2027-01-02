package main

import (
	"context"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net"
	"testing"
)

func TestLocalTLSManagedStateFactory(t *testing.T) {
	_, cert := certFixture(t, "192.168.20.30")
	nets, _ := parseAllowCIDRs("192.168.20.30/32")
	h := newHandler(sdk.ConnectorInfo{})
	h.allowedCIDRs = nets
	var e error
	h.localTrust, e = loadLocalTLS("192.168.20.30:443", cert, nets)
	if e != nil {
		t.Fatal(e)
	}
	v := map[string]any{"auth_type": "bearer", "auth_token": "SYNTHETIC-ONLY", "poll_config": map[string]any{"endpoint": "http://192.168.20.30/api/v1/production", "static_device_id": "synthetic", "fields": []map[string]any{{"key": "power", "path": "/wattsNow"}}}}
	// The actual SDK discovery handler rejects protected plaintext before polling.
	_, e = h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(v), Page: 1, PageSize: 1})
	if e == nil {
		t.Fatal("protected plaintext discovery allowed")
	}
	v["poll_config"].(map[string]any)["endpoint"] = "https://192.168.20.30/api/v1/production"
	c, e := parseConfig(v)
	if e != nil {
		t.Fatal(e)
	}
	s, e := h.stateFor(c)
	if e != nil {
		t.Fatal(e)
	}
	_ = s
	// Credential rotation retains stable device identity and uses new state/client.
	id := deviceNumber(c, "synthetic")
	c.Auth.Token = "SYNTHETIC-ROTATED"
	r, e := h.stateFor(c)
	if e != nil || r == s || deviceNumber(c, "synthetic") != id {
		t.Fatal("rotation lost stable identity or reused stale state")
	}
	// An unrelated endpoint receives default TLS config and protected IP is denied by resolver.
	c.Endpoint = "https://example.invalid/api/v1/production"
	if h.localTrust.deniedIP(c).Equal(net.ParseIP("192.168.20.30")) == false {
		t.Fatal("alternate route not fenced")
	}
}
