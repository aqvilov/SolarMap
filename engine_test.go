package main

import (
	"encoding/json"
	"math"
	"net/http/httptest"
	"strings"
	"testing"
)

func closeTo(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 || math.IsNaN(got) {
		t.Fatalf("got %f want %f", got, want)
	}
}
func TestDemand(t *testing.T) {
	for _, name := range []string{"school", "home", "farm"} {
		var sum float64
		for _, v := range profile(Input{Profile: name, Load: 22}) {
			sum += v
		}
		closeTo(t, sum, 22)
	}
}
func TestStorage(t *testing.T) {
	p := Input{Profile: "school", Day: 1, Load: 13.6}
	ghi := make([]float64, 8760)
	system := System{Panels: 5, Battery: 5}
	dark := simulate(p, system, ghi, true)
	closeTo(t, dark.Shortfall, 365*p.Load)
	if dark.Hours != 8760 {
		t.Fatal(dark.Hours)
	}
	ghi[1] = 1000
	r := simulate(p, system, ghi, true)
	closeTo(t, r.Daily[0].Solar, 2.2)
	closeTo(t, r.Daily[0].Charge, 2.1*.95)
	closeTo(t, r.Shortfall, dark.Shortfall-.1-2.1*.95*.95)
	system.Battery = 0
	closeTo(t, simulate(p, system, ghi, true).Surplus, 2.1)
	system.Panels = 40
	system.Battery = 5
	closeTo(t, simulate(p, system, ghi, true).Daily[0].Charge, 4.5)
}
func TestCloudsAndMonths(t *testing.T) {
	ghi := make([]float64, 8760)
	for i := range ghi {
		ghi[i] = 500
	}
	p := Input{Day: 365, Load: 30, Profile: "home", Storm: true}
	r := simulate(p, System{Panels: 1}, ghi, true)
	closeTo(t, r.Generated, .22*(8760-72*.8))
	closeTo(t, r.Monthly[1].Demand, 28*30)
	closeTo(t, r.Daily[23].Solar, .044)
}
func TestAPI(t *testing.T) {
	mux := routes(&Store{dir: t.TempDir()})
	for _, body := range []string{"", "{}", "{}{}", strings.Repeat(" ", 4097), `{"City":5,"Load":15,"Profile":"home","Day":1,"Budget":9000}`, `{"City":0,"Load":15,"Profile":"home","Day":366,"Budget":9000}`} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/plan", strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatalf("accepted %q", body)
		}
	}
	for _, path := range []string{"/", "/health", "/app.js", "/za.svg", "/style.css"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Fatal(path)
		}
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/plan", strings.NewReader(`{"city":0,"load":22,"profile":"school","day":166,"budget":12000}`)))
	var out []Result
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out) != 3 {
		t.Fatal(w.Body.String())
	}
	for i, r := range out {
		if r.Cost > 7200+2400*i || r.Coverage < 90 || r.Coverage > 100 || i > 0 && out[i-1].Coverage > r.Coverage {
			t.Fatal(i)
		}
		closeTo(t, r.Generated, 2043.6*.55*.8*float64(r.Panels))
		var missing float64
		for _, m := range r.Monthly {
			missing += m.Missing
		}
		closeTo(t, missing, r.Shortfall)
	}
}
