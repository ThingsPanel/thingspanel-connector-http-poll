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
	http.HandleFunc("GET /json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"state": map[string]any{"on": on.Load(), "bri": 100}, "info": map[string]any{"mac": "001122334455"}})
	})
	http.HandleFunc("POST /json/state", func(w http.ResponseWriter, r *http.Request) {
		var p map[string]any
		if json.NewDecoder(r.Body).Decode(&p) != nil || len(p) != 2 || p["v"] != true {
			w.WriteHeader(400)
			return
		}
		v, ok := p["on"].(bool)
		if !ok {
			w.WriteHeader(400)
			return
		}
		writes.Add(1)
		on.Store(v)
		json.NewEncoder(w).Encode(map[string]bool{"success": true})
	})
	http.HandleFunc("GET /fixture-state", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"on": on.Load(), "writes": writes.Load()})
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
	log.Fatal(http.ListenAndServe(":8080", nil))
}
