package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	http.HandleFunc("/api/v1/charging", func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if r.Method != "GET" || r.URL.RawQuery != "" || !ok || u != "synthetic" || p != "synthetic-only" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"lastActivePower":2300,"energyImported":11.5,"frequency":50,"voltage":[230,231,229],"amperage":[10,0,0]}`)
	})
	http.HandleFunc("/api/v1/transaction", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer synthetic-only" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"state":"Charging","vehicleStatus":"C","chargeControllerStatus":"C2"}`)
	})
	http.HandleFunc("/RealTimeData", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ID":"SYNTH-P084","ChargeState":2,"ChargePower":3800,"ChargeEnergy":8.4,"ChargeTime":3600,"SlaveError":0}`)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
