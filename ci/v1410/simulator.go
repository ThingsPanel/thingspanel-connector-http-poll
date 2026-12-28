package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
)

func mux(f string) *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /data.json", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			http.Error(w, "query not allowed", 403)
			return
		}
		data, e := os.ReadFile(f)
		if e != nil {
			http.Error(w, "sample missing", 503)
			return
		}
		if strings.HasPrefix(r.UserAgent(), "Go-http-client/") {
			var x map[string]any
			if json.Unmarshal(data, &x) == nil {
				log.Printf("T039_SYNTHETIC_POLL status=%v marker=%v", x["hm"], x["w"])
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	return m
}
func main() {
	log.Fatal(http.ListenAndServe(":8080", mux("/fixtures/T039")))
}
