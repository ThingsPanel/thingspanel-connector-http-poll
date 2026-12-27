package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	http.HandleFunc("/getdevdata.cgi", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Query().Get("sn") != "TP819-P049-SYNTHETIC" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("device") {
		case "3":
			fmt.Fprint(w, `{"pac":-320}`)
		case "4":
			fmt.Fprint(w, `{"ppv":0,"pb":240,"soc":0}`)
		default:
			w.WriteHeader(400)
		}
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
