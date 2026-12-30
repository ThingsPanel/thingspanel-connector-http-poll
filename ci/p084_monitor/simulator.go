package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

func trydan(i int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.RequestURI != "/RealTimeData" || r.URL.Path != "/RealTimeData" ||
			r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery ||
			len(r.Header.Values("Authorization")) != 0 || len(r.Header.Values("Proxy-Authorization")) != 0 ||
			len(r.Header.Values("Apikey")) != 0 || len(r.Header.Values("Api-Key")) != 0 || len(r.Header.Values("X-Api-Key")) != 0 ||
			r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		body := map[string]any{"ID": fmt.Sprintf("SYNTH-P084-%d", i), "ChargeState": 2, "ChargePower": 3800, "ChargeEnergy": 8.4, "ChargeTime": 3600, "SlaveError": 0}
		if i == 0 {
			body["VoltageMeasure_L1"] = 231
			body["VoltageMeasure_L2"] = 0
			body["VoltageMeasure_L3"] = 229
		}
		if i == 1 {
			body["HousePower"] = 1300
			body["FVPower"] = 0
		}
		// Third independent synthetic charger retains exactly the five base fields,
		// exercising absent optional voltage fields without fake zeros.
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	})
}
func main() {
	// Only an isolated disposable runner starts this fixture. No host ports.
	if os.Getenv("TP819_P084_SYNTHETIC") != "1" {
		log.Fatal("test-only fixture opt-in required")
	}
	for i := 0; i < 3; i++ {
		srv := &http.Server{Addr: fmt.Sprintf(":%d", 8080+i), Handler: trydan(i), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
		go func() { log.Fatal(srv.ListenAndServe()) }()
	}
	select {}
}
