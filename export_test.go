package main

import (
	"encoding/csv"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOvernight(t *testing.T) {
	p := Input{Profile: "school", City: 0, Day: 1, Budget: 5000, Load: 1.2, Devices: []Appliance{{"Light", 2, 200, 23, 3}}}
	if !p.valid() {
		t.Fatal("valid device")
	}
	a := profile(p)
	for h, v := range a {
		if h < 2 || h == 23 {
			closeTo(t, v, .4)
		} else {
			closeTo(t, v, 0)
		}
	}
	p.Load = 3
	if p.valid() {
		t.Fatal("inconsistent demand")
	}
	p.Devices[0].Hours = -2
	if p.valid() {
		t.Fatal("negative hours")
	}
}
func TestExport(t *testing.T) {
	mux := routes(&Store{dir: t.TempDir()})
	for _, s := range []string{"{}", `{"Selected":1,"Params":{"Profile":"home","Load":9,"Day":1,"Budget":9000}}`} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/hourly.csv", strings.NewReader(s)))
		if s == "{}" {
			if w.Code != 400 {
				t.Fatal(w.Code)
			}
			continue
		}
		rows, err := csv.NewReader(w.Body).ReadAll()
		if err != nil || len(rows) != 8761 || rows[8760][0] != "2023-12-31T23:00:00+02:00" {
			t.Fatal(err, len(rows))
		}
	}
}
