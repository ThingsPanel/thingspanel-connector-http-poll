package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	http.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	for _, path := range []string{"/getOutputData", "/api/monitorjson", "/api/v1/status", "/rest/devices/battery"} {
		path := path
		http.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			data, e := os.ReadFile("/fixtures" + path)
			if e != nil {
				http.Error(w, "sample missing", 503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(data)
		})
	}
	log.Fatal(http.ListenAndServe(":8080", nil))
}
