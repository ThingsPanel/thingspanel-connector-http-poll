package main

import (
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	http.HandleFunc("/connect.php", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"serial":"SYNTH-001","timestamp":%d,"power_all":3500,"imported":12300,"exported":0,"plug_state":true,"charge_state":true,"powers":[1000,1200,1300],"currents":[4.4,5.2,5.7],"voltages":[230,231,229],"phases_actual":3,"phases_target":3,"phases_in_use":3,"offered_current":16,"soc_value":42,"version":9}`, time.Now().Unix())
	})
	http.HandleFunc("/properties/report", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"properties":{"packInputPower":340,"outputPackPower":90,"electricLevel":57}}`)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
