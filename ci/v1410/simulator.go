package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
)

const fakeID = "11111111-1111-4111-8111-111111111111"
const fixtureToken = "Bearer SYNTHETIC-NOT-A-MARKET-CREDENTIAL"

var mu sync.Mutex
var packageBody json.RawMessage
var listSeen, downloadSeen bool

func send(w http.ResponseWriter, d any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(d)
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "capture" {
		r, e := http.Get("http://127.0.0.1:8080/lab-capture")
		if e != nil {
			log.Fatal(e)
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			log.Fatal("capture failed")
		}
		_, _ = io.Copy(os.Stdout, io.LimitReader(r.Body, 4<<20))
		return
	}
	http.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	http.HandleFunc("GET /getOutputData", func(w http.ResponseWriter, r *http.Request) {
		data, e := os.ReadFile("/fixtures/getOutputData")
		if e != nil {
			http.Error(w, "sample missing", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	http.HandleFunc("GET /api/market/templates", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		listSeen = true
		mu.Unlock()
		send(w, map[string]any{"code": 0, "message": "LAB-MOCK", "data": []any{}})
	})
	http.HandleFunc("POST /api/market/templates/publish", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != fixtureToken {
			http.Error(w, "lab token required", 401)
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		if e != nil || !json.Valid(b) {
			http.Error(w, "bad package", 400)
			return
		}
		var v struct {
			SourceTemplateID   string            `json:"source_template_id"`
			Version            string            `json:"version"`
			TemplateDefinition map[string]string `json:"template_definition"`
		}
		if json.Unmarshal(b, &v) != nil || v.SourceTemplateID == "" || v.Version != "1.0.0" || v.TemplateDefinition["native_thing_model_encoding"] != "raw-json-string-v1" || !json.Valid([]byte(v.TemplateDefinition["native_thing_model"])) {
			http.Error(w, "native contract required", 400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if !listSeen || len(packageBody) != 0 {
			http.Error(w, "unexpected duplicate or no preflight", 409)
			return
		}
		packageBody = append([]byte(nil), b...)
		send(w, map[string]any{"code": 0, "message": "LAB ONLY", "data": map[string]any{"market_template_id": fakeID, "version": "1.0.0", "status": "published"}})
	})
	http.HandleFunc("GET /api/market/templates/"+fakeID+"/download", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != fixtureToken || r.Header.Get("X-ThingsPanel-Template-Contract") != "native-thing-model-v1" || r.URL.Query().Get("version") != "1.0.0" {
			http.Error(w, "lab token/contract/version required", 400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if len(packageBody) == 0 {
			http.Error(w, "not published in lab", 404)
			return
		}
		var payload map[string]json.RawMessage
		if json.Unmarshal(packageBody, &payload) != nil {
			http.Error(w, "bad capture", 500)
			return
		}
		payload["model_number"] = payload["model"]
		payload["version_id"] = json.RawMessage(fmt.Sprintf("%q", "22222222-2222-4222-8222-222222222222"))
		downloadSeen = true
		send(w, map[string]any{"code": 0, "message": "LAB ONLY", "data": payload})
	})
	http.HandleFunc("GET /lab-capture", func(w http.ResponseWriter, r *http.Request) {
		// Capture requires container loopback. No user or production credentials stored.
		if r.RemoteAddr[:4] != "127." {
			http.Error(w, "loopback only", 403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		send(w, map[string]any{"list_seen": listSeen, "download_seen": downloadSeen, "package": packageBody})
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}
