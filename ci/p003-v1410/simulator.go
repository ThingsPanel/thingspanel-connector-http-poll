// Synthetic fixture only. Reject any request other than the documented read.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api.php" || r.URL.RawQuery != "get=currentstate" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(403)
			return
		}
		var state struct{ Phase string }
		b, e := os.ReadFile("/fixture/state.json")
		if e != nil || json.Unmarshal(b, &state) != nil || (state.Phase != "baseline" && state.Phase != "recovery") {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if state.Phase == "baseline" {
			fmt.Fprint(w, `{"logtime":"2026-01-03 11:11:11","2913":{"0":-170,"3":300},"1634":{"0":1000},"1121":{"1":-600},"1074":{"1":48}}`)
		} else {
			fmt.Fprint(w, `{"logtime":"2026-01-03 11:11:21","2913":{"0":0,"3":0},"1634":{"0":800},"1121":{"1":400},"1074":{"1":49}}`)
		}
	})
	srv := http.Server{Addr: ":18081", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if srv.ListenAndServe() != nil {
		os.Exit(1)
	}
}
