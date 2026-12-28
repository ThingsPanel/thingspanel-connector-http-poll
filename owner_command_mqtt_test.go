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
"crypto/sha256"
"encoding/hex"
	"path/filepath"
	"sync/atomic"
"sync"
"strings"
	"testing"
	"time"
)

type ownerFixture struct{server *httptest.Server; mu sync.Mutex; state map[string]string}
func newOwnerFixture(t *testing.T)*ownerFixture{
 o:=&ownerFixture{state:map[string]string{}}
 o.server=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!="POST"||r.Header.Get("Authorization")!="Bearer fixture-runtime"{w.WriteHeader(403);return}
  var in ownerCommandRequest;if json.NewDecoder(r.Body).Decode(&in)!=nil||in.DeviceID!="fixture-device"||!ownerHashPattern.MatchString(in.WireSHA256){w.WriteHeader(403);return}
  o.mu.Lock();defer o.mu.Unlock()
  out:=ownerCommandResponse{}
  switch r.URL.Path{
  case "/api/v1/plugin/commands/claim":
   want:=sha256.Sum256([]byte(`{"method":"set_power","params":{"on":true}}`));if strings.HasPrefix(in.CommandID,"6666"){want=sha256.Sum256([]byte(`{"method":"set_power","params":{"on":false}}`))};if in.WireSHA256!=hex.EncodeToString(want[:]){w.WriteHeader(403);return};if strings.HasPrefix(in.CommandID,"4444"){w.WriteHeader(403);return}
   if state:=o.state[in.CommandID];state!=""{out.State=state}else{
    o.state[in.CommandID]="claimed";out.State="execute";out.ClaimToken=strings.Repeat("a",64);out.ExpiresAt=time.Now().Add(time.Minute).UnixMilli()
    if strings.HasPrefix(in.CommandID,"5555"){out.ExpiresAt=time.Now().Add(-time.Second).UnixMilli()}
   }
  case "/api/v1/plugin/commands/complete":
   if strings.HasPrefix(in.CommandID,"6666"){w.WriteHeader(503);return}
   if in.ClaimToken!=strings.Repeat("a",64)||o.state[in.CommandID]!="claimed"{w.WriteHeader(403);return}
   o.state[in.CommandID]=in.Result;out.State=in.Result
  default:w.WriteHeader(404);return
  }
  _=json.NewEncoder(w).Encode(map[string]any{"data":out})
 }));return o
}
func TestOwnerManagedControlMQTTFixture(t *testing.T) {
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
	fixtureOwner:=newOwnerFixture(t)
 defer fixtureOwner.server.Close()
 h.commandOwner=&ownerCommandClient{platform:sdk.NewPlatformClient(sdk.ConnectorInfo{BackendURL:fixtureOwner.server.URL,RuntimeToken:"fixture-runtime"},nil)}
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
 if writes.Load()!=1{t.Fatal("duplicate write")}
 // Explicit denied route, expired claim and unknown / conflicting completion.
 send("svc-platform-number","44444444-4444-4444-8444-444444444444",payload,false)
 send("svc-platform-number","55555555-5555-4555-8555-555555555555",payload,false)
 select{case r:=<-replies:t.Fatal("unexpected denied ACK",r);case <-time.After(500*time.Millisecond):}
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
	if writes.Load()!=1{t.Fatal("unowned write")}
 fresh.Store(true)
 time.Sleep(2100*time.Millisecond)
 // Simulate completion loss after the fixture changed. Owner remains claimed.
 send("svc-platform-number","66666666-6666-4666-8666-666666666666",`{"method":"set_power","params":{"on":false}}`,false)
 end:=time.Now().Add(3*time.Second);for writes.Load()<2&&time.Now().Before(end){time.Sleep(25*time.Millisecond)}
 if on.Load()||writes.Load()!=2{t.Fatal("expected one attempted write before completion loss")}
 select{case r:=<-replies:t.Fatal("completion loss falsely acked",r);case <-time.After(500*time.Millisecond):}
 send("svc-platform-number","66666666-6666-4666-8666-666666666666",`{"method":"set_power","params":{"on":false}}`,false)
 select{case r:=<-replies:t.Fatal("uncertain duplicate falsely acked",r);case <-time.After(500*time.Millisecond):}
 if writes.Load()!=2{t.Fatal("uncertain command re-executed")}
}

func TestOwnerOldPlatformAndWrongIdentity(t *testing.T){
 for _,code:=range []int{404,403,503}{t.Run(fmt.Sprint(code),func(t *testing.T){
  srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(code)}));defer srv.Close()
  h:=newHandler(sdk.ConnectorInfo{});h.commandOwner=&ownerCommandClient{platform:sdk.NewPlatformClient(sdk.ConnectorInfo{BackendURL:srv.URL,RuntimeToken:"fixture"},nil)}
  _,ack:=h.ownerExecute(context.Background(),"fixture-device",1,"fixture-command",strings.Repeat("a",64),map[string]any{"method":"set_power","params":map[string]any{"on":true}})
  if ack{t.Fatal("authority unavailable must not acknowledge or write")}
 })}
}
