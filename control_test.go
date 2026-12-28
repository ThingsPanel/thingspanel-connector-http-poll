package main

import (
	"context"
 "time"
 "errors"
 "io"
 "strings"
	"encoding/json"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestWLEDControlReadbackAndGuards(t *testing.T) {
	var on atomic.Bool
	var writes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" && r.URL.Path == "/json/state" {
			var d map[string]any
			_ = json.NewDecoder(r.Body).Decode(&d)
			if len(d) != 2 || d["v"] != true {
				t.Error("unexpected command")
				w.WriteHeader(400)
				return
			}
			writes.Add(1)
			on.Store(d["on"] == true)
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
	h := newHandler(sdk.ConnectorInfo{})
	h.allowedCIDRs, _ = parseAllowCIDRs("127.0.0.0/8")
	cfg := map[string]any{"remote_id": "001122334455", "poll_config": map[string]any{"endpoint": srv.URL + "/json", "control_profile": "wled", "device_id_path": "/info/mac", "fields": []map[string]any{{"key": "on", "path": "/state/on"}, {"key": "brightness_raw", "path": "/state/bri"}}}}
	ctx := context.Background()
	if e := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "one", DeviceConfig: cfg, AccessToken: "fixture"}); e != nil {
		t.Fatal(e)
	}
	send := func(id, method string, params map[string]any) bool {
		r, e := h.OnCommand(ctx, sdk.CommandRequest{DeviceID: id, Command: map[string]any{"method": method, "params": params}})
		if e != nil {
			t.Fatal(e)
		}
		return r.OK
	}
	if send("one", "set_power", map[string]any{"on": true}) {
		t.Fatal("default must deny")
	}
	h.enableControl = true
	if send("wrong", "set_power", map[string]any{"on": true}) || send("one", "arbitrary", map[string]any{"url": "evil"}) || send("one", "set_power", map[string]any{"on": "true"}) {
		t.Fatal("guard failed")
	}
	if !send("one", "set_power", map[string]any{"on": true}) || !on.Load() || writes.Load() != 1 {
		t.Fatal("expected one verified write")
	}
	if send("one", "set_power", map[string]any{"on": false}) || writes.Load() != 1 {
		t.Fatal("rate limit failed")
	}
}
func TestSmartThingsCanonicalRequest(t *testing.T) {
	c := pollConfig{Endpoint: "https://api.smartthings.com/v1/devices/12345678-1234-1234-1234-123456789abc/status", Auth: authConfig{Type: "bearer", Token: "fixture"}, StaticDeviceID: "12345678-1234-1234-1234-123456789abc", Pagination: paginationConfig{Type: "none"}, ControlProfile: "smartthings-switch", Fields: []fieldConfig{{Key: "switch_state", Path: "/components/main/switch/switch/value"}}}
	if e := validateControl(c); e != nil {
		t.Fatal(e)
	}
	u, p, key, want, e := controlRequest(c, "set_power", map[string]any{"on": false})
	if e != nil || u.Path != "/v1/devices/12345678-1234-1234-1234-123456789abc/commands" || key != "switch_state" || want != "off" {
		t.Fatal("wrong request")
	}
	b, _ := json.Marshal(p)
	if string(b) != "{\"commands\":[{\"capability\":\"switch\",\"command\":\"off\",\"component\":\"main\"}]}" {
		t.Fatal(string(b))
	}
	c.Endpoint = "https://evil.invalid/v1/devices/12345678-1234-1234-1234-123456789abc/status"
	if validateControl(c) == nil {
		t.Fatal("accepted arbitrary URL")
	}
}

func TestSlowControlDoesNotBlockOtherBindings(t *testing.T){
  entered:= make(chan struct{},1);var writes atomic.Int32
  a:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
    if r.Method=="POST"{writes.Add(1); _=json.NewEncoder(w).Encode(map[string]bool{"success":true});return}
    if writes.Load()>0{select{case entered<-struct{}{}:default:};<-r.Context().Done();return}
    _=json.NewEncoder(w).Encode(map[string]any{"state":map[string]any{"on":false,"bri":100},"info":map[string]any{"mac":"001122334455"}})
  }));defer a.Close()
  b:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_ =json.NewEncoder(w).Encode(map[string]any{"state":map[string]any{"on":false,"bri":100},"info":map[string]any{"mac":"001122334456"}})}));defer b.Close()
  h:=newHandler(sdk.ConnectorInfo{});h.enableControl=true;h.allowedCIDRs,_=parseAllowCIDRs("127.0.0.0/8");defer h.clearBindings()
  for _,x:=range []struct{id,url,mac string}{{"a",a.URL,"001122334455"},{"b",b.URL,"001122334456"}}{
    c:=map[string]any{"remote_id":x.mac,"poll_config":map[string]any{"endpoint":x.url+"/json","control_profile":"wled","timeout_seconds":5,"device_id_path":"/info/mac","fields":[]map[string]any{{"key":"on","path":"/state/on"},{"key":"brightness_raw","path":"/state/bri"}}}}
    if e:=h.OnDeviceAdd(context.Background(),sdk.DeviceAddRequest{DeviceID:x.id,DeviceConfig:c,AccessToken:"fixture"});e!=nil{t.Fatal(e)}
  }
  h.publishOverride=func(id,token string,payload map[string]any,online bool)error{if id!="b"||!online{return errors.New("not b")};return nil}
 done:=make(chan sdk.CommandResponse,1)
  go func(){r,_:=h.OnCommand(context.Background(),sdk.CommandRequest{DeviceID:"a",Command:map[string]any{"method":"set_power","params":map[string]any{"on":true}}});done<-r}()
  select{case <-entered:case <-time.After(2*time.Second):t.Fatal("no slow readback")}
  other:=make(chan bool,1)
  go func(){for _,j:=range h.jobs(){if len(j.bindings)==1&&j.bindings[0].id=="b"{h.runJob(context.Background(),j);break}}
    _=h.OnDeviceDelete(context.Background(),sdk.DeviceDeleteRequest{DeviceID:"b"});other<-true}()
  select{case <-other:case <-time.After(time.Second):t.Fatal("B blocked by A")}
  _=h.OnDeviceDelete(context.Background(),sdk.DeviceDeleteRequest{DeviceID:"a"})
  select{case r:=<-done:if r.OK{t.Fatal("cancelled command falsely succeeded")};case <-time.After(time.Second):t.Fatal("A not cancelled")}
  if writes.Load()!=1{t.Fatal("unexpected writes")}
}
type controlTransport func(*http.Request)(*http.Response,error)
func(f controlTransport) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestSmartThingsAcceptedReadback(t *testing.T){
 for _,applied:=range []bool{true,false}{ t.Run(map[bool]string{true:"switch-changed",false:"accepted-but-stale"}[applied],func(t *testing.T){
    h:=newHandler(sdk.ConnectorInfo{});h.enableControl=true;defer h.clearBindings()
    uuid:="12345678-1234-1234-1234-123456789abc"
    c:=map[string]any{"remote_id":uuid,"poll_config":map[string]any{"endpoint":"https://api.smartthings.com/v1/devices/"+uuid+"/status","control_profile":"smartthings-switch","static_device_id":uuid,"auth":map[string]any{"type":"bearer","token":"fixture"},"timeout_seconds":1,"fields":[]map[string]any{{"key":"switch_state","path":"/components/main/switch/switch/value"}}}}
    if e:=h.OnDeviceAdd(context.Background(),sdk.DeviceAddRequest{DeviceID:"st",DeviceConfig:c,AccessToken:"fixture"});e!=nil{t.Fatal(e)}
    st,e:=h.stateFor(h.bound["st"].config);if e!=nil{t.Fatal(e)};var writes int;on:=false
    st.client=&http.Client{Transport:controlTransport(func(r *http.Request)(*http.Response,error){
      if r.URL.Host!="api.smartthings.com"||r.URL.Scheme!="https"||r.Header.Get("Authorization")!="Bearer fixture"{return nil,errors.New("route/auth")}
      var body string
      if r.Method=="POST"&&strings.HasSuffix(r.URL.Path,"/commands"){
        writes++;raw,_:=io.ReadAll(r.Body);if string(raw)!=`{"commands":[{"capability":"switch","command":"on","component":"main"}]}`{return nil,errors.New("bad command")}
        if applied{on=true};body=`{"results":[{"status":"ACCEPTED"}]}`
      }else if r.Method=="GET"&&strings.HasSuffix(r.URL.Path,"/status"){
        state:="off";if on{state="on"};body=`{"components":{"main":{"switch":{"switch":{"value":"`+state+`"}}}}}`
      }else{return nil,errors.New("bad route")}
      return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(body)),Header:make(http.Header),Request:r},nil
    })}
    r,e:=h.OnCommand(context.Background(),sdk.CommandRequest{DeviceID:"st",Command:map[string]any{"method":"set_power","params":map[string]any{"on":true}}});if e!=nil||r.OK!=applied||writes!=1{t.Fatalf("expected %v verified and single write, got %v / %v / %d",applied,r,e,writes)}
  })}
}
