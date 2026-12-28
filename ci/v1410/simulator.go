package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
)

func main() {
	http.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	http.HandleFunc("GET /api/monitorjson", func(w http.ResponseWriter, r *http.Request) {
		phase, err := os.ReadFile("/fixtures/phase")
		if err != nil {
			http.Error(w, "fixture phase missing", 503)
			return
		}
		state := strings.TrimSpace(string(phase))
		if state == "unavailable" {
			http.Error(w, "synthetic outage", 503)
			return
		}
		var rows [][]any
		switch state {
		case "baseline":
			rows = [][]any{{227.8, 1.4, -320, 123.5, 7.1}, {230.0, 2.1, 450, 80.4, 12.3}, {231.0, 3.0, -670, 91.2, 14.5}}
		case "missing":
			rows = [][]any{{227.8, 1.4, nil, 123.5, 7.1}, {230.0, 2.1, nil, 80.4, 12.3}, {231.0, 3.0, nil, 91.2, 14.5}}
		case "recovery":
			rows = [][]any{{227.8, 0, 0, 124.5, 7.2}, {230.0, 0, 0, 81.4, 12.4}, {231.0, 0, 0, 92.2, 14.6}}
		default:
			http.Error(w, "fixture phase invalid", 503)
			return
		}
		shape := r.URL.Query().Get("fixture_shape")
		var out map[string]any
		switch shape {
		case "Data":
			out = map[string]any{"Data": rows[0]}
		case "Datas":
			out = map[string]any{"Datas": rows}
		default:
			http.Error(w, "unknown fixture shape", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
