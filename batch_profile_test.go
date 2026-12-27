package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Runs the actual driver against the separately delivered TP-819-v2 template
// documents, without changing or copying their device-template deliverables.
func TestTP819Batch01TemplateProfiles(t *testing.T) {
	dir := os.Getenv("TP819_TEMPLATE_DIR")
	if dir == "" {
		t.Skip("set TP819_TEMPLATE_DIR to the batch01 templates directory")
	}
	type profile struct {
		Name string         `json:"profile"`
		Poll map[string]any `json:"poll_config"`
	}
	type template struct {
		Profiles []profile `json:"profiles"`
	}
	count := 0
	for _, file := range []string{"T001-apsystems-ez1.json", "T007-iammeter-1p.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		var doc template
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		for _, p := range doc.Profiles {
			count++
			t.Run(file+"/"+p.Name, func(t *testing.T) {
				var fixture string
				expected := map[string]float64{}
				if strings.HasPrefix(file, "T001") {
					fixture = `{"message":"SUCCESS","deviceId":"fixture-ez1","data":{"p1":120,"p2":200,"te1":12,"te2":23}}`
					expected = map[string]float64{"pv1_power": 120, "pv2_power": 200, "pv_power": 320, "pv1_energy": 12, "pv2_energy": 23, "pv_energy": 35}
				} else {
					fixture = `{"Data":[227,1,100,20,7],"Datas":[[227,1,100,20,7],[228,2,200,40,8],[229,3,300,60,9]]}`
					var channel int
					var usage string
					var shape string
					parts := strings.Split(p.Name, "-")
					if len(parts) != 3 {
						t.Fatal("unexpected profile naming")
					}
					shape = parts[0]
					usage = parts[2]
					if _, err := fmt.Sscanf(parts[1], "ch%d", &channel); err != nil {
						t.Fatal(err)
					}
					if shape == "Data" && channel != 1 || channel < 1 || channel > 3 {
						t.Fatal("bad fixture channel")
					}
					power, importEnergy, exportEnergy := float64(channel*100), float64(channel*20), float64(6+channel)
					if usage == "pv" {
						power = -power
						importEnergy, exportEnergy = exportEnergy, importEnergy
					}
					expected = map[string]float64{"active_power": power, "energy": importEnergy, "return_energy": exportEnergy}
				}
				server := serveJSON(fixture)
				defer server.Close()
				p.Poll["endpoint"] = server.URL
				c, err := parseConfig(map[string]any{"poll_config": p.Poll})
				if err != nil {
					t.Fatalf("parse profile: %v", err)
				}
				out, err := poll(context.Background(), c, makeHTTPClient(c), time.Now())
				if err != nil || len(out) != 1 || out[0].Err != nil {
					t.Fatalf("profile replay failed: %v", err)
				}
				if len(out[0].Values) != len(expected) {
					t.Fatalf("unexpected field count: %v", out[0].Values)
				}
				for key, want := range expected {
					if out[0].Values[key] != want {
						t.Fatalf("%s: got %v, expected %v", key, out[0].Values[key], want)
					}
				}
			})
		}
	}
	if count != 13 {
		t.Fatalf("expected 13 profile configurations, got %d", count)
	}
}
