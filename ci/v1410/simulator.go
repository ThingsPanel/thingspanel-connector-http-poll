package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

const query = "path=secc%2Fport0%2Fmetering&reset="

func mux(file string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.EscapedPath() != "/api/" || r.URL.RawQuery != query {
			http.Error(w, "denied", 403)
			return
		}
		b, e := os.ReadFile(file)
		if e != nil {
			http.Error(w, "missing fixture", 503)
			return
		}
		var d map[string]any
		if json.Unmarshal(b, &d) != nil {
			http.Error(w, "invalid fixture", 503)
			return
		}
		d["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(d)
	})
}
func main() {
	go func() { log.Fatal(http.ListenAndServe(":8081", mux("/fixtures/fixture-cpmu2-pro.json"))) }()
	log.Fatal(http.ListenAndServe(":8080", mux("/fixtures/fixture-cph2.json")))
}
