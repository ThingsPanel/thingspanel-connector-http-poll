package main

import (
	"log"
	"net/http"
	"os"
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
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	return m
}
func main() {
	log.Fatal(http.ListenAndServe(":8080", mux("/fixtures/T039")))
}
