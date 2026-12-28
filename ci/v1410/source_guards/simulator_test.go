package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoricSourceFixtures(t *testing.T) {
	dir := t.TempDir()
	h := mux(dir)
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("User-Agent", "Go-http-client/1.1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, phase := range []string{"baseline", "stale", "future", "missing", "status", "recovery"} {
		if err := os.WriteFile(filepath.Join(dir, "phase"), []byte(phase), 0600); err != nil {
			t.Fatal(err)
		}
		w := get("/meter")
		if w.Code != 200 {
			t.Fatalf("%s: %d", phase, w.Code)
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &obj); err != nil {
			t.Fatal(err)
		}
		if phase == "missing" {
			if _, ok := obj["ts"]; ok {
				t.Fatal("missing ts actually present")
			}
		} else {
			var ms int64
			if err := json.Unmarshal(obj["ts"], &ms); err != nil {
				t.Fatal(err)
			}
			age := time.Now().UnixMilli() - ms
			if phase == "stale" && age < 600000 || phase == "future" && age >= 0 || phase != "stale" && phase != "future" && (age < 0 || age > 5000) {
				t.Fatalf("%s timestamp %d", phase, age)
			}
		}
		want := `"HAN_METER_MESSAGE"`
		if phase == "status" {
			want = `"OTHER"`
		}
		if string(obj["type"]) != want {
			t.Fatalf("%s status mismatch", phase)
		}
	}
	for _, raw := range []string{`{"hm":1,"w":-321}`, `{"hm":2,"w":98765}`, `{"hm":3,"w":98766}`, `{"w":98767}`, `{"hm":"1","w":98768}`, `{"hm":true,"w":98769}`, `{"hm":1.0,"w":98770}`, `{"hm":null,"w":98771}`, `{"hm":1,"w":-654}`} {
		if err := os.WriteFile(filepath.Join(dir, "T039"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		w := get("/data.json")
		if w.Code != 200 || w.Body.String() != raw {
			t.Fatalf("raw AMS status was altered: %s", w.Body.String())
		}
	}
	if get("/data.json?x=1").Code != 404 || get("/meter?x=1").Code != 404 {
		t.Fatal("query accepted")
	}
}
