package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/meter" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(404)
			return
		}
		raw, e := os.ReadFile("/fixtures/phase")
		if e != nil {
			w.WriteHeader(503)
			return
		}
		phase := strings.TrimSpace(string(raw))
		ts := time.Now().UnixMilli() - 500
		doc := map[string]any{"type": "HAN_METER_MESSAGE", "ts": ts, "pi": []float64{350, 100, 100, 150}, "pe": []float64{0, 0, 0, 0}, "ic": 123.5, "ec": 2.1, "u": []float64{230, 231, 229}, "i": []float64{1, 2, 3}}
		switch phase {
		case "baseline":
		case "recovery":
			doc["pi"] = []float64{0, 0, 0, 0}
			doc["pe"] = []float64{250, 100, 50, 100}
			doc["ic"] = 124.0
			doc["ec"] = 2.3
			doc["u"] = []float64{231, 232, 230}
			doc["i"] = []float64{2, 3, 4}
		case "stale", "future", "missing":
			doc["pi"] = []float64{99999, 99999, 99999, 99999}
			doc["pe"] = []float64{99999, 99999, 99999, 99999}
			doc["ic"] = 99999
			doc["ec"] = 99999
			doc["u"] = []float64{99999, 99999, 99999}
			doc["i"] = []float64{99999, 99999, 99999}
			if phase == "stale" {
				doc["ts"] = ts - 600000
			}
			if phase == "future" {
				doc["ts"] = ts + 600000
			}
			if phase == "missing" {
				delete(doc, "ts")
			}
		default:
			w.WriteHeader(503)
			return
		}
		fmt.Fprintln(os.Stderr, "T053_SYNTHETIC_POLL "+phase)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(doc)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
