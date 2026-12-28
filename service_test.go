package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func base(endpoint string) pollConfig {
	return pollConfig{Endpoint: endpoint, Auth: authConfig{Type: "none"}, IntervalSeconds: 5, TimeoutSeconds: 2, StaticDeviceID: "one", Fields: []fieldConfig{{Key: "power", Path: "/power", Unit: "W"}}}
}
func voucher(c pollConfig, remote string) map[string]any {
	return map[string]any{"poll_config": c, "remote_id": remote}
}
func validated(t *testing.T, c pollConfig) pollConfig {
	t.Helper()
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	return c
}
func setDue(s *pollState) { s.mu.Lock(); defer s.mu.Unlock(); s.next = time.Time{} }
func serveJSON(body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		w.Write([]byte(body))
	}))
}
func TestVendorFixtures(t *testing.T) {
	cases := []struct {
		name, doc string
		fields    []fieldConfig
		expected  map[string]float64
	}{
		{"EZ1", `{"status":"OK","data":{"p1":128,"p2":236,"te1":12.2,"te2":3.8}}`, []fieldConfig{{Key: "power", SumPaths: []string{"/data/p1", "/data/p2"}, Unit: "W"}, {Key: "energy", SumPaths: []string{"/data/te1", "/data/te2"}, Unit: "kWh"}}, map[string]float64{"power": 364, "energy": 16}},
		{"IAMMETER single phase", `{"Data":[227.8,1.4,-320,123.5,7.1]}`, []fieldConfig{{Key: "power", Path: "/Data/2", Unit: "W"}, {Key: "import_energy", Path: "/Data/3", Unit: "kWh"}, {Key: "export_energy", Path: "/Data/4", Unit: "kWh"}}, map[string]float64{"power": -320, "import_energy": 123.5, "export_energy": 7.1}},
		{"IAMMETER multi channel", `{"Datas":[[227,1,100,20,0],[228,0,0,0,0],[229,2,-400,77,31]]}`, []fieldConfig{{Key: "power", Path: "/Datas/2/2", Unit: "W"}, {Key: "export_energy", Path: "/Datas/2/4", Unit: "kWh"}}, map[string]float64{"power": -400, "export_energy": 31}},
		{"true zero", `{"power":0}`, []fieldConfig{{Key: "power", Path: "/power", Unit: "W"}}, map[string]float64{"power": 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := serveJSON(tc.doc)
			defer server.Close()
			c := base(server.URL)
			c.Fields = tc.fields
			c = validated(t, c)
			now := time.Now()
			out, err := poll(context.Background(), c, makeHTTPClient(c), now)
			if err != nil || len(out) != 1 || out[0].Err != nil {
				t.Fatalf("poll mapping failed: %v %#v", err, out)
			}
			for key, want := range tc.expected {
				if got := out[0].Values[key]; got != want {
					t.Fatalf("%s=%v want %v", key, got, want)
				}
			}
			if !out[0].Observed.Equal(now) {
				t.Fatal("unexpected source time")
			}
		})
	}
}
func TestMissingInvalidAndOptional(t *testing.T) {
	for _, doc := range []string{`{}`, `{"power":null}`, `{"power":"NaN"}`, `{"power":{"x":0}}`} {
		s := serveJSON(doc)
		c := validated(t, base(s.URL))
		a, err := poll(context.Background(), c, makeHTTPClient(c), time.Now())
		s.Close()
		if err != nil || len(a) != 1 || a[0].Err == nil {
			t.Fatalf("invalid mapping must not fake zero: %s %#v %v", doc, a, err)
		}
	}
	f := false
	scale := -1.0
	s := serveJSON(`{"power":250,"timestamp":1700000000000}`)
	defer s.Close()
	c := base(s.URL)
	c.Fields[0].Scale = &scale
	c.Fields = append(c.Fields, fieldConfig{Key: "optional", Path: "/missing", Required: &f})
	c.TimestampPath = "/timestamp"
	c.TimestampMode = "unix_ms"
	c = validated(t, c)
	a, err := poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if err != nil || a[0].Err != nil || a[0].Values["power"] != -250.0 || len(a[0].Values) != 1 || a[0].Observed.Unix() != 1700000000 {
		t.Fatalf("wrong scaled mapping: %v %#v", err, a)
	}
}
func TestAuthRedirectAndInvalidCredential(t *testing.T) {
	for _, typ := range []string{"none", "basic", "bearer", "header"} {
		t.Run(typ, func(t *testing.T) {
			var got string
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Get("Authorization") + r.Header.Get("X-API-Key")
				w.Write([]byte(`{"power":1}`))
			}))
			defer s.Close()
			c := base(s.URL)
			c.Auth = authConfig{Type: typ, Username: "user", Password: "pass", Token: "secret", HeaderName: "X-API-Key"}
			c = validated(t, c)
			_, err := poll(context.Background(), c, makeHTTPClient(c), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"none": "", "basic": "Basic dXNlcjpwYXNz", "bearer": "Bearer secret", "header": "secret"}[typ]
			if got != want {
				t.Fatal("wrong auth header")
			}
		})
	}
	var leaked atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer redirect.Close()
	c := base(redirect.URL)
	c.Auth = authConfig{Type: "bearer", Token: "must-not-leak"}
	c = validated(t, c)
	if _, err := poll(context.Background(), c, makeHTTPClient(c), time.Now()); err == nil || leaked.Load() {
		t.Fatal("must not follow redirect")
	}
}
func TestPagination(t *testing.T) {
	for _, typ := range []string{"page", "cursor"} {
		t.Run(typ, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				first := q.Get("p") == "1" || q.Get("p") == "" && q.Get("after") == ""
				if first {
					w.Write([]byte(`{"items":[{"id":"A","power":0}],"more":true,"next":"second"}`))
				} else {
					w.Write([]byte(`{"items":[{"id":"B","power":8}],"more":false,"next":null}`))
				}
			}))
			defer server.Close()
			c := base(server.URL)
			c.StaticDeviceID = ""
			c.DeviceIDPath = "/id"
			c.RecordsPath = "/items"
			c.Pagination = paginationConfig{Type: typ, PageParam: "p", StartPage: 1, MaxPages: 3, HasMorePath: "/more", CursorParam: "after", NextCursorPath: "/next"}
			c = validated(t, c)
			a, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
			if e != nil || len(a) != 2 || a[0].ID != "A" || a[1].ID != "B" {
				t.Fatalf("pagination %v %#v", e, a)
			}
		})
	}
}
func TestPaginationCapAndCursorLoop(t *testing.T) {
	s := serveJSON(`{"items":[{"id":"A","power":8}],"next":"loop"}`)
	defer s.Close()
	c := base(s.URL)
	c.StaticDeviceID = ""
	c.DeviceIDPath = "/id"
	c.RecordsPath = "/items"
	c.Pagination = paginationConfig{Type: "cursor", MaxPages: 1, NextCursorPath: "/next", CursorParam: "after"}
	c = validated(t, c)
	if _, err := poll(context.Background(), c, makeHTTPClient(c), time.Now()); err == nil {
		t.Fatal("pagination cap not enforced")
	}
}
func TestCredentialIsolationAndBackoff(t *testing.T) {
	var requests atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.Header.Get("Authorization") {
		case "Bearer good":
			w.Write([]byte(`{"power":12}`))
		case "Bearer busy":
			w.Header().Set("Retry-After", "20")
			w.WriteHeader(429)
		default:
			w.WriteHeader(401)
		}
	}))
	defer s.Close()
	h := newHandler(sdk.ConnectorInfo{})
	c := base(s.URL)
	c.Auth = authConfig{Type: "bearer", Token: "good"}
	c = validated(t, c)
	a, e := h.stateFor(c)
	if e != nil {
		t.Fatal(e)
	}
	for range 2 {
		samples, _, err := a.samplesDue(context.Background(), c)
		if err != nil || samples[0].Values["power"] != 12.0 {
			t.Fatal("good sample")
		}
	}
	if requests.Load() != 1 {
		t.Fatal("poll rate limit not enforced")
	}
	bcfg := c
	bcfg.Auth.Token = "busy"
	b, _ := h.stateFor(bcfg)
	if a == b {
		t.Fatal("credentials not isolated")
	}
	_, _, err := b.samplesDue(context.Background(), bcfg)
	if err == nil || time.Until(b.next) < 19*time.Second {
		t.Fatal("Retry-After not honored")
	}
	_, _, err = b.samplesDue(context.Background(), bcfg)
	if err == nil || requests.Load() != 2 {
		t.Fatal("rate limited request retried too soon")
	}
}
func TestSDKFormDiscoveryAndReadOnly(t *testing.T) {
	source := serveJSON(`{"power":0}`)
	defer source.Close()
	h := newHandler(sdk.ConnectorInfo{})
	c := base(source.URL)
	server := httptest.NewServer(sdk.NewServer(sdk.ConnectorInfo{ServiceIdentifier: "http-poll", InstanceID: "test"}, h))
	defer server.Close()
	get := func(path string) string {
		resp, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var doc any
		if err = json.NewDecoder(resp.Body).Decode(&doc); err != nil {
			t.Fatal(err)
		}
		return marshal(doc)
	}
	if !strings.Contains(get("/health"), `"status":"ok"`) {
		t.Fatal("health failed")
	}
	if !strings.Contains(get("/api/v1/form/config"), "poll_config") || !strings.Contains(get("/api/v1/form/config?form_type=CFG"), "remote_id") {
		t.Fatal("form not exposed")
	}
	cfg := voucher(c, "one")
	cfg["auth_type"] = "none"
	cfg["auth_token"] = "never-return-me"
	r := get("/api/v1/plugin/device/list?voucher=" + url.QueryEscape(marshal(cfg)) + "&page=1&page_size=1")
	if !strings.Contains(r, "remote_id") || strings.Contains(r, "never-return-me") {
		t.Fatalf("discovery invalid or leaked secret")
	}
	discovered, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 1})
	if err != nil || len(discovered.List) != 1 {
		t.Fatal("discovery identity missing", err)
	}
	item := discovered.List[0]
	var protocol map[string]any
	if err := json.Unmarshal([]byte(item.ProtocolConfig), &protocol); err != nil {
		t.Fatal(err)
	}
	if protocol["remote_id"] != "one" || protocol["device_number"] != item.DeviceNumber || !strings.HasPrefix(item.DeviceNumber, "http-") {
		t.Fatal("external identity mismatch")
	}
	// This matches the v1.4.9 backend rediscovery comparison: protocol_config.device_number
	// is used when the stored device number is namespace-prefixed.
	if protocol["device_number"] != deviceNumber(c, "one") {
		t.Fatal("discovery number not stable")
	}
	if strings.Contains(get("/api/v1/plugin/device/list?voucher="+url.QueryEscape(marshal(cfg))+"&page=99999999999&page_size=100"), "device_name") {
		t.Fatal("pagination overflow")
	}
	resp, err := http.Post(server.URL+"/api/v1/device/command", "application/json", strings.NewReader(`{"device_id":"id","command":{"set":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		var result sdk.CommandResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || result.OK {
			t.Fatal("read-only command accepted")
		}
	}
}
func TestMockPlatformReconcileAndFailureRecovery(t *testing.T) {
	ctx := context.Background()
	var fail atomic.Bool
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte(`{"power":0}`))
	}))
	defer source.Close()
	cfg := base(source.URL)
	var mu sync.Mutex
	var token string = "device-a"
	var present = true
	var scale = 1.0
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer runtime-only" || r.Method != "POST" || r.URL.Path != "/api/v1/plugin/service/access/list" {
			w.WriteHeader(403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		var devices []map[string]any
		if present {
			devices = append(devices, map[string]any{"id": "bound1", "device_number": "svc-platform-assigned", "protocol_config": map[string]any{"remote_id": "one", "device_number": deviceNumber(cfg, "one"), "poll_config": "malicious-override"}, "voucher": map[string]any{"username": token}})
		}
		cfg.Fields[0].Scale = &scale
		data := []map[string]any{{"voucher": voucher(cfg, ""), "devices": devices}}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer platform.Close()
	info := sdk.ConnectorInfo{ServiceIdentifier: "http-poll", RuntimeToken: "runtime-only", BackendURL: platform.URL}
	h := newHandler(info)
	client := sdk.NewPlatformClient(info, nil)
	var statuses []bool
	var tokens []string
	var powers []any
	h.publishOverride = func(id, token string, payload map[string]any, online bool) error {
		if id != "bound1" {
			return fmt.Errorf("wrong binding")
		}
		statuses = append(statuses, online)
		tokens = append(tokens, token)
		if payload != nil {
			powers = append(powers, payload["power"])
		}
		return nil
	}
	if e := reconcileOnce(ctx, client, h); e != nil {
		t.Fatal(e)
	}
	rawBindings, _ := h.snapshot()
	if rawBindings["bound1"]["device_number"] != deviceNumber(cfg, "one") || rawBindings["bound1"]["remote_id"] != "one" {
		t.Fatal("platform namespace overwrote external identity")
	}
	jobs := h.jobs()
	if len(jobs) != 1 {
		t.Fatal("binding not imported")
	}
	h.runJob(ctx, jobs[0])
	if len(statuses) != 1 || !statuses[0] || powers[0] != 0.0 || tokens[0] != "device-a" {
		t.Fatal("valid zero or credential lost")
	}
	h.runJob(ctx, jobs[0])
	if len(statuses) != 1 {
		t.Fatal("same sample duplicated")
	}
	state, _ := h.stateFor(jobs[0].cfg)
	fail.Store(true)
	setDue(state)
	h.runJob(ctx, jobs[0])
	if len(statuses) != 2 || statuses[1] || len(powers) != 1 {
		t.Fatal("failure must mark offline without telemetry")
	}
	fail.Store(false)
	setDue(state)
	h.runJob(ctx, jobs[0])
	if len(statuses) != 3 || !statuses[2] {
		t.Fatal("recovery failed")
	}
	mu.Lock()
	token = "device-b"
	scale = 2
	mu.Unlock()
	if err := reconcileOnce(ctx, client, h); err != nil {
		t.Fatal(err)
	}
	h.runJob(ctx, jobs[0])
	if len(statuses) != 3 {
		t.Fatal("stale job published after binding replacement")
	}
	updated := h.jobs()
	h.runJob(ctx, updated[0])
	if tokens[len(tokens)-1] != "device-b" {
		t.Fatal("credential not rotated")
	}
	mu.Lock()
	present = false
	mu.Unlock()
	if err := reconcileOnce(ctx, client, h); err != nil {
		t.Fatal(err)
	}
	if len(h.jobs()) != 0 {
		t.Fatal("unbind failed")
	}
	before := len(statuses)
	h.runJob(ctx, updated[0])
	if len(statuses) != before {
		t.Fatal("stale job published after unbind")
	}
}
func TestValidation(t *testing.T) {
	for _, endpoint := range []string{"file:///etc/passwd", "http://user:pass@example.org", "http://169.254.169.254/latest", "http://localhost/?token=secret"} {
		c := base(endpoint)
		if err := c.validate(); err == nil {
			t.Fatalf("invalid endpoint accepted: %s", endpoint)
		}
	}
	c := base("http://localhost")
	c.Auth = authConfig{Type: "bearer"}
	if err := c.validate(); err == nil {
		t.Fatal("missing credential accepted")
	}
	c = base("http://localhost")
	c.Fields[0].Path = "/x~invalid"
	if err := c.validate(); err == nil {
		t.Fatal("invalid path")
	}
}

func TestApplicationFailurePredicate(t *testing.T) {
	for _, message := range []string{"FAILED", "SUCCESS"} {
		s := serveJSON(`{"message":"` + message + `","deviceId":"EZ-DEMO","power":0}`)
		c := base(s.URL)
		c.StaticDeviceID = ""
		c.DeviceIDPath = "/deviceId"
		c.SuccessPath = "/message"
		c.SuccessValue = "SUCCESS"
		c = validated(t, c)
		a, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
		s.Close()
		if message == "FAILED" && e == nil {
			t.Fatal("application-level error accepted despite HTTP 200")
		}
		if message == "SUCCESS" && (e != nil || len(a) != 1 || a[0].ID != "EZ-DEMO") {
			t.Fatalf("successful response rejected %v %v", e, a)
		}
	}
}

func TestOperatorEgressAllowlist(t *testing.T) {
	source := serveJSON(`{"power":1}`)
	defer source.Close()
	c := validated(t, base(source.URL))
	denied, e := parseAllowCIDRs("192.0.2.0/24")
	if e != nil {
		t.Fatal(e)
	}
	if _, err := poll(context.Background(), c, makeHTTPClient(c, denied...), time.Now()); err == nil {
		t.Fatal("destination outside allowlist was accepted")
	}
	allowed, e := parseAllowCIDRs("127.0.0.1/32")
	if e != nil {
		t.Fatal(e)
	}
	if _, err := poll(context.Background(), c, makeHTTPClient(c, allowed...), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := parseAllowCIDRs("0.0.0.0/0"); err == nil {
		t.Fatal("universal CIDR accepted")
	}
}
