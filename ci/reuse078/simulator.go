package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	handler := func(power int) http.Handler {
		m := http.NewServeMux()
		m.HandleFunc("/rpc/charger_info.get", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
				w.WriteHeader(403)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"instant_power":%d,"session_energy":1234,"charging_time":600,"charger_state":"C","temperature":38.5}`, power)
		})
		return m
	}
	go func() { log.Fatal(http.ListenAndServe(":8081", handler(6900))) }()
	log.Fatal(http.ListenAndServe(":8080", handler(2300)))
}
