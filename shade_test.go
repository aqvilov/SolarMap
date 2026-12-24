package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"math"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestSunPath(t *testing.T) {
	for _, l := range []Location{{}, {Lat: 90}, {Lat: -75, Lon: 80, Offset: 330}} {
		for i := 0; i < 24; i++ {
			s := sunAt(l, 81, float64(i))
			closeTo(t, s.East*s.East+s.North*s.North+s.Up*s.Up, 1)
		}
	}
	if sunAt(Location{}, 81, 12).Up < .99 || sunAt(Location{}, 81, 0).Up >= 0 || sunAt(Location{}, 81, 8).East <= 0 || sunAt(Location{}, 81, 16).East >= 0 {
		t.Fatal("solar direction")
	}
	if sunAt(Location{Lat: 90}, 172, 0).Up <= 0 || sunAt(Location{Lat: 90}, 355, 12).Up >= 0 {
		t.Fatal("polar seasons")
	}
	closeTo(t, sunAt(Location{Lon: 82.5, Offset: 330}, 90, 13).Up, sunAt(Location{}, 90, 13).Up)
}
func TestShadowRays(t *testing.T) {
	panel := Panel{{0, 0}, {2, 0}, {2, 2}, {0, 2}}
	grid := grids([]Panel{panel})[0]
	b := Block{3, .5, 1, 1, 3}
	closeTo(t, shade(grid, Sun{1, 0, 1}, []Block{b, b}), .5)
	closeTo(t, shade(grid, Sun{-1, 0, 1}, []Block{b}), 0)
	closeTo(t, shade(grid, Sun{0, 0, -1}, []Block{b}), 0)
	b.Height = .2
	closeTo(t, shade(grid, Sun{1, 0, 1}, []Block{b}), 0)
}
func TestStudyMatchesPlanAndCSV(t *testing.T) {
	t.Run("flat", func(t *testing.T) { checkOutputs(t, Mount{}) })
	t.Run("tilted", func(t *testing.T) { checkOutputs(t, Mount{Tilt: 35, Azimuth: 0, RowGap: .2}) })
}
func checkOutputs(t *testing.T, m Mount) {
	mux := routes(&Store{dir: t.TempDir()})
	call := func(path string, data any) *bytes.Buffer {
		raw, _ := json.Marshal(data)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", path, bytes.NewReader(raw)))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body
	}
	f := plot(xy{}, xy{8, 0}, xy{8, 6}, xy{0, 6})
	p := Input{Mount: m, Footprint: &f, Profile: "school", Load: 22, Budget: 12000, Day: 166, Storm: true, Blocks: []Block{{0, 5, 8, 2, 6}}}
	var plans [3]Result
	if err := json.Unmarshal(call("/api/plan", p).Bytes(), &plans); err != nil {
		t.Fatal(err)
	}
	plan := plans[1]
	var study Study
	if err := json.Unmarshal(call("/api/v1/study", map[string]any{"Params": p, "Panels": plan.Panels}).Bytes(), &study); err != nil {
		t.Fatal(err)
	}
	if len(study.Frames) != 288 || len(study.Panels) != plan.Panels || len(study.Boundary) != 4 || study.Loss <= 0 || study.Loss >= study.Potential {
		t.Fatal(study.Loss)
	}
	closeTo(t, study.Loss, plan.ShadeLoss)
	closeTo(t, study.Potential-study.Loss, plan.Generated)
	sum := 0.
	for _, loss := range study.MonthlyLoss {
		sum += loss
	}
	closeTo(t, sum, study.Loss)
	rows, err := csv.NewReader(call("/api/v1/hourly.csv", map[string]any{"Params": p, "Selected": 1})).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	sum = 0
	generated := 0.
	for _, row := range rows[1:] {
		energy, _ := strconv.ParseFloat(row[1], 64)
		generated += energy
		loss, _ := strconv.ParseFloat(row[5], 64)
		sum += loss
	}
	if math.Abs(generated-plan.Generated) > .005 {
		t.Fatal(generated, plan.Generated)
	}
	if math.Abs(sum-study.Loss) > .005 {
		t.Fatal(sum, study.Loss)
	}
	p.Blocks[0].Height = -1
	if p.valid() {
		t.Fatal("negative height")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.shadows(ctx, 10); err != context.Canceled {
		t.Fatal(err)
	}
}
