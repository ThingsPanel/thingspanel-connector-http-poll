package main

import (
	"context"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestCommandJournalRecovery(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "commands.json")
	j, e := openCommandJournal(path)
	if e != nil {
		t.Fatal(e)
	}
	if _, execute, e := j.begin("id", "hash", false); e != nil || !execute {
		t.Fatal("first command must persist")
	}
	j, e = openCommandJournal(path)
	if e != nil {
		t.Fatal(e)
	}
	if r, execute, e := j.begin("id", "hash", false); e != nil || execute || r.Complete {
		t.Fatal("uncertain restart command must not repeat")
	}
	if _, execute, e := j.begin("id", "other", false); e == nil || execute {
		t.Fatal("conflict accepted")
	}
	if _, execute, e := j.begin("new", "hash", true); e == nil || execute {
		t.Fatal("unseen duplicate accepted")
	}
	if e = j.finish("id", 0); e != nil {
		t.Fatal(e)
	}
	j, e = openCommandJournal(path)
	if e != nil {
		t.Fatal(e)
	}
	if r, execute, e := j.begin("id", "hash", true); e != nil || execute || !r.Complete || r.Result != 0 {
		t.Fatal("completed command not recoverable")
	}
}
func TestWireStrict(t *testing.T) {
	for _, raw := range []string{`{"method":"x","method":"y","params":{}}`, `{"method":"x","params":{"on":true,"on":false}}`, `{"method":"x","params":{}} {}`, `{"method":"x","params":{"on":[]}}`, "\x00TP-COMMAND/1\n{}"} {
		if _, e := parseWireCommand([]byte(raw)); e == nil {
			t.Fatal("accepted bad wire", raw)
		}
	}
	if _, e := parseWireCommand([]byte(`{"method":"set_power","params":{"on":true}}`)); e != nil {
		t.Fatal(e)
	}
}
func TestManagedControlMQTTFixture(t *testing.T) {
	path, e := exec.LookPath("mosquitto")
	if e != nil {
		t.Skip("mosquitto unavailable")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := l.Addr().String()
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	dir := t.TempDir()
	if e = os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dir, "broker.conf")
	if e = os.WriteFile(file, []byte(fmt.Sprintf("listener %d 127.0.0.1\nallow_anonymous true\npersistence false\n", port)), 0600); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	proc := exec.CommandContext(ctx, path, "-c", file)
	if e = proc.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { cancel(); _ = proc.Wait() }()
	until := time.Now().Add(5 * time.Second)
	for {
		con, e := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if e == nil {
			con.Close()
			break
		}
		if time.Now().After(until) {
			t.Fatal("broker startup")
		}
		time.Sleep(25 * time.Millisecond)
	}
	broker := "tcp://" + addr
	pub := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(broker).SetClientID("command-dispatch-fixture").SetAutoReconnect(false))
	tok := pub.Connect()
	if !tok.WaitTimeout(3*time.Second) || tok.Error() != nil {
		t.Fatal("pub connection")
	}
	defer pub.Disconnect(100)
	var on atomic.Bool
	var writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" && r.URL.Path == "/json/state" {
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			on.Store(p["on"] == true)
			writes.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
			return
		}
		if r.Method != "GET" || r.URL.Path != "/json" {
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"state": map[string]any{"on": on.Load(), "bri": 100}, "info": map[string]any{"mac": "001122334455"}})
	}))
	defer srv.Close()
	h := newHandler(sdk.ConnectorInfo{MQTTBroker: broker})
	defer h.clearBindings()
	h.allowedCIDRs, _ = parseAllowCIDRs("127.0.0.0/8")
	h.managedControl = true
	h.commandJournal, e = openCommandJournal(filepath.Join(dir, "journal.json"))
	if e != nil {
		t.Fatal(e)
	}
	var fresh atomic.Bool
	fresh.Store(true)
	h.freshRoute = func(_ context.Context, id, number, token string, _ map[string]any) bool {
		return fresh.Load() && id == "fixture-device" && number == "svc-platform-number" && token == "fixture"
	}
	cfg := map[string]any{"remote_id": "001122334455", "poll_config": map[string]any{"endpoint": srv.URL + "/json", "control_profile": "wled", "device_id_path": "/info/mac", "fields": []map[string]any{{"key": "on", "path": "/state/on"}, {"key": "brightness_raw", "path": "/state/bri"}}}}
	if e = h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "fixture-device", DeviceConfig: cfg, AccessToken: "fixture"}); e != nil {
		t.Fatal(e)
	}
	h.mu.Lock()
	h.bound["fixture-device"].platformNumber = "svc-platform-number"
	h.mu.Unlock()
	replies := make(chan string, 10)
	tok = pub.Subscribe("devices/command/response/+", 1, func(_ mqtt.Client, m mqtt.Message) { replies <- string(m.Payload()) })
	if !tok.WaitTimeout(3*time.Second) || tok.Error() != nil {
		t.Fatal("response subscription")
	}
	h.runJob(ctx, h.jobs()[0])
	send := func(number, id, body string, retain bool) {
		tk := pub.Publish("plugin/http-poll/devices/command/"+number+"/"+id, 1, retain, body)
		if !tk.WaitTimeout(3*time.Second) || tk.Error() != nil {
			t.Fatal("publish")
		}
	}
	cmd := "11111111-1111-4111-8111-111111111111"
	payload := `{"method":"set_power","params":{"on":true}}`
	send("svc-platform-number", cmd, payload, false)
	await := func() {
		select {
		case r := <-replies:
			if r != `{"result":0}` {
				t.Fatal(r)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no ACK")
		}
	}
	await()
	if !on.Load() || writes.Load() != 1 {
		t.Fatal("missing verified write")
	}
	send("svc-platform-number", cmd, payload, false)
	await()
	if writes.Load() != 1 {
		t.Fatal("duplicate performed write")
	}
	send("wrong-number", "22222222-2222-4222-8222-222222222222", payload, false)
	fresh.Store(false)
	send("svc-platform-number", "33333333-3333-4333-8333-333333333333", payload, false)
	select {
	case r := <-replies:
		t.Fatal("unexpected ACK", r)
	case <-time.After(500 * time.Millisecond):
	}
	if writes.Load() != 1 {
		t.Fatal("unowned write")
	}
}
