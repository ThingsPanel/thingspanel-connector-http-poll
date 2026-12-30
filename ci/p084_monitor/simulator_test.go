package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExactReadOnlyFixture(t *testing.T) {
	for i := 0; i < 3; i++ {
		h := trydan(i)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/RealTimeData", nil))
		var m map[string]any
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &m) != nil {
			t.Fatal("valid fixture failed")
		}
		if i == 0 {
			if m["VoltageMeasure_L2"] != float64(0) || len(m) != 9 {
				t.Fatal("voltage fixture missing/extra")
			}
		}
		if i == 1 {
			if m["FVPower"] != float64(0) || len(m) != 8 {
				t.Fatal("power fixture missing/extra")
			}
		}
		if i == 2 && len(m) != 6 {
			t.Fatal("sparse fixture invented values")
		}
		invalid := []*http.Request{
			httptest.NewRequest("POST", "/RealTimeData", nil),
			httptest.NewRequest("GET", "/RealTimeData?x=1", nil),
			httptest.NewRequest("GET", "/RealTimeData?", nil),
			httptest.NewRequest("GET", "/%52ealTimeData", nil),
			httptest.NewRequest("GET", "/RealTimeDat%61", nil),
			httptest.NewRequest("GET", "/write/Paused/1", nil),
			httptest.NewRequest("GET", "/other", nil),
			httptest.NewRequest("GET", "/RealTimeData", strings.NewReader("body")),
		}
		chunked := httptest.NewRequest("GET", "/RealTimeData", nil)
		chunked.TransferEncoding = []string{"chunked"}
		invalid = append(invalid, chunked)
		unknownLength := httptest.NewRequest("GET", "/RealTimeData", nil)
		unknownLength.ContentLength = -1
		invalid = append(invalid, unknownLength)
		for _, header := range []string{"Authorization", "Proxy-Authorization", "Apikey", "Api-Key", "X-Api-Key"} {
			for _, value := range []string{"", "synthetic-unexpected"} {
				got := httptest.NewRequest("GET", "/RealTimeData", nil)
				got.Header.Set(header, value)
				invalid = append(invalid, got)
			}
		}
		for _, r := range invalid {
			w = httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatal("unauthorized path/method accepted")
			}
		}
	}
}
