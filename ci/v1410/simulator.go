package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync/atomic"
)

func main() {
	var on atomic.Bool
	var writes atomic.Int32
	var brightness atomic.Int32
	brightness.Store(100)
	http.HandleFunc("GET /json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"state": map[string]any{"on": on.Load(), "bri": brightness.Load()}, "info": map[string]any{"mac": "001122334455"}})
	})
	http.HandleFunc("POST /json/state", func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		if json.NewDecoder(r.Body).Decode(&p) != nil || len(p) != 2 || p["v"] != true {
			w.WriteHeader(400)
			return
		}
		if v, ok := p["on"].(bool); ok {
			on.Store(v)
		} else if v, ok := p["bri"].(float64); ok && v >= 1 && v <= 255 && v == float64(int(v)) {
			brightness.Store(int32(v))
		} else {
			w.WriteHeader(400)
			return
		}
		writes.Add(1)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
	})
	http.HandleFunc("GET /fixture-state", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"on": on.Load(), "writes": writes.Load(), "brightness": brightness.Load()})
	})
	http.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	http.HandleFunc("GET /getOutputData", func(w http.ResponseWriter, r *http.Request) {
		data, e := os.ReadFile("/fixtures/getOutputData")
		if e != nil {
			http.Error(w, "sample missing", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	http.HandleFunc("GET /api/monitorjson", func(w http.ResponseWriter, r *http.Request) {
		data, e := os.ReadFile("/fixtures/api/monitorjson")
		if e != nil {
			http.Error(w, "sample missing", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	// Isolated synthetic AirGradient ONE on its documented device port.
	var display, led, agWrites atomic.Int32
	display.Store(80)
	led.Store(80)
	ag := http.NewServeMux()
	ag.HandleFunc("GET /measures/current", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"serialno": "aabbccddeeff", "model": "I-9PSL", "firmware": "3.0.10", "rco2": 500, "pm02": 12, "atmp": 22, "rhum": 48})
	})
	ag.HandleFunc("GET /config", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"model": "I-9PSL", "configurationControl": "local", "displayBrightness": display.Load(), "ledBarBrightness": led.Load()})
	})
	ag.HandleFunc("PUT /config", func(w http.ResponseWriter, r *http.Request) {
		var p map[string]int
		if json.NewDecoder(r.Body).Decode(&p) != nil || len(p) != 1 {
			w.WriteHeader(400)
			return
		}
		if v, ok := p["displayBrightness"]; ok && v >= 0 && v <= 100 {
			display.Store(int32(v))
		} else if v, ok := p["ledBarBrightness"]; ok && v >= 0 && v <= 100 {
			led.Store(int32(v))
		} else {
			w.WriteHeader(400)
			return
		}
		agWrites.Add(1)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
	})
	ag.HandleFunc("GET /fixture-state", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]int32{"display": display.Load(), "led": led.Load(), "writes": agWrites.Load()})
	})
	if os.Getenv("SMARTTHINGS_SYNTHETIC_TLS") == "1" {
		var stOn atomic.Bool
		var stWrites atomic.Int32
		st := http.NewServeMux()
		const prefix = "/v1/devices/12345678-1234-1234-1234-123456789abc"
		st.HandleFunc("GET "+prefix+"/status", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer synthetic-lab-only-token" {
				http.Error(w, "fixture auth", 401)
				return
			}
			v := "off"
			if stOn.Load() {
				v = "on"
			}
			json.NewEncoder(w).Encode(map[string]any{"components": map[string]any{"main": map[string]any{"switch": map[string]any{"switch": map[string]string{"value": v}}}}})
		})
		st.HandleFunc("POST "+prefix+"/commands", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer synthetic-lab-only-token" {
				http.Error(w, "fixture auth", 401)
				return
			}
			var p struct {
				Commands []map[string]string `json:"commands"`
			}
			if json.NewDecoder(r.Body).Decode(&p) != nil || len(p.Commands) != 1 {
				http.Error(w, "fixture request", 400)
				return
			}
			c := p.Commands[0]
			if len(c) != 3 || c["component"] != "main" || c["capability"] != "switch" || (c["command"] != "on" && c["command"] != "off") {
				http.Error(w, "fixture command", 400)
				return
			}
			stOn.Store(c["command"] == "on")
			stWrites.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"results": []map[string]string{{"status": "ACCEPTED"}}})
		})
		http.HandleFunc("GET /smartthings-fixture-state", func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"on": stOn.Load(), "writes": stWrites.Load()})
		})
		go func() { log.Fatal(http.ListenAndServeTLS(":443", "/tls/fixture.crt", "/tls/fixture.key", st)) }()
	}
	go func() { log.Fatal(http.ListenAndServe(":80", ag)) }()
	log.Fatal(http.ListenAndServe(":8080", nil))
}
