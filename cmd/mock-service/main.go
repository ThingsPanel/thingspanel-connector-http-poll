// Local HTTP GET simulator: vendor-shaped JSON fixtures, not device hardware.
package main

import (
	"log"
	"net/http"
	"os"
	"strings"
)

func main() {
	addr := os.Getenv("MOCK_LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18081"
	}
	key := os.Getenv("MOCK_API_KEY")
	if key == "" {
		key = "demo-token"
	}
	http.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"status":"ok"}`)) })
	http.HandleFunc("GET /getOutputData", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"message":"SUCCESS","deviceId":"ez1-demo","data":{"p1":128,"p2":236,"te1":12.2,"te2":3.8}}`))
	})
	http.HandleFunc("GET /api/monitorjson", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"Data":[227.8,1.4,-320,123.5,7.1]}`)) })
	http.HandleFunc("GET /api/devices", func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") != key {
			w.WriteHeader(401)
			return
		}
		if r.URL.Query().Get("page") == "2" {
			w.Write([]byte(`{"devices":[{"id":"meter-02","name":"Meter B","power":2}],"more":false}`))
			return
		}
		w.Write([]byte(`{"devices":[{"id":"meter-01","name":"Meter A","power":0}],"more":true}`))
	})
	log.Printf("mock GET service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
