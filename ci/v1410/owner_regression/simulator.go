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
	go func() { log.Fatal(http.ListenAndServe(":80", ag)) }()
	log.Fatal(http.ListenAndServe(":8080", nil))
}
