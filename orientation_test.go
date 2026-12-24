package main

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"testing"
)

func TestRowMask(t *testing.T) {
	p := Input{Mount: Mount{Tilt: 35, Azimuth: 0, RowGap: .2}}
	g := p.geometry(24)
	r := newRack(g, p.Mount)
	if r.rise <= 0 || len(g.Panels) != 24 {
		t.Fatal("missing tilted geometry")
	}
	lower := Sun{0, .98, .2}
	first, _ := r.masks(0, lower, nil)
	if first != 0 {
		t.Fatal("first row shaded")
	}
	count := 0
	for i := range g.Panels {
		m, _ := r.masks(i, lower, nil)
		if m != 0 {
			count++
		}
		for _, s := range []Sun{{0, 0, 1}, {0, -1, .1}, {0, 0, -1}} {
			m, _ := r.masks(i, s, nil)
			if m != 0 {
				t.Fatal("false shadow", m)
			}
		}
	}
	if count == 0 {
		t.Fatal("no mutual shadow")
	}
	_, north := r.irradiance(Sun{0, .8, .6}, 500)
	_, south := r.irradiance(Sun{0, -.8, .6}, 500)
	if north <= south {
		t.Fatal("direction reversed")
	}
	// Independently intersect each sampled ray with every panel plane.
	for _, az := range []float64{0, 41, 90, 180, 270} {
		p.Mount.Azimuth = az
		g = p.geometry(22)
		r = newRack(g, p.Mount)
		for _, s := range []Sun{{.6, .7, .2}, {-.8, -.4, .15}, {-.1, .95, .25}} {
			if r.incidence(s) <= 0 {
				continue
			}
			for i, samples := range r.points {
				mask, _ := r.masks(i, s, nil)
				for k, q := range samples {
					z := r.rise * (float64(k/4) + .5) / 4
					found := false
					for j, other := range g.Panels {
						if j == i {
							continue
						}
						a := other[0]
						dist := (r.sin*((a.X-q.X)*r.east+(a.Y-q.Y)*r.north) - z*r.cos) / r.incidence(s)
						if dist <= 1e-6 {
							continue
						}
						dx, dy := q.X+s.East*dist-a.X, q.Y+s.North*dist-a.Y
						across, up := -dx*r.north+dy*r.east, -dx*r.east-dy*r.north
						if across >= 0 && across <= r.width && up >= 0 && up <= r.length*r.cos {
							found = true
						}
					}
					if (mask&(1<<k) != 0) != found {
						t.Fatal(az, i, k)
					}
				}
			}
		}
	}
}
func TestTiltedAnnual(t *testing.T) {
	p := Input{Profile: "school", Day: 166, Load: 22, Budget: 12000, Mount: Mount{Tilt: 30, RowGap: .2}, Blocks: []Block{{1, 7, 3, 1, 6}}}
	ghi := estimate(p.location())
	plans, err := plan(context.Background(), p, ghi)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range plans {
		score, err := p.evaluate(context.Background(), v.Panels, ghi, 1)
		if err != nil {
			t.Fatal(err)
		}
		closeTo(t, score.Net, v.Generated)
		closeTo(t, score.Loss, v.ShadeLoss)
		if score.RowLoss < 0 || score.RowLoss > score.Loss || score.Net <= 0 {
			t.Fatal(score)
		}
	}
	for _, m := range []Mount{{Tilt: 71}, {Azimuth: -1}, {RowGap: 6}} {
		p.Mount = m
		if p.valid() {
			t.Fatal(m)
		}
	}
}
func TestOrientationSearch(t *testing.T) {
	h := routes(&Store{dir: t.TempDir()})
	body := []byte(`{"Params":{"City":0,"Profile":"school","Day":166,"Load":22,"Budget":12000,"Mount":{"Tilt":40,"Azimuth":180,"RowGap":0.2}},"Panels":12}`)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/orientation", bytes.NewReader(body)))
	var answer struct {
		Current, Best Score
		Candidates    int
	}
	if json.Unmarshal(w.Body.Bytes(), &answer) != nil || answer.Candidates == 0 || math.IsNaN(answer.Best.Net) || answer.Best.Net <= answer.Current.Net {
		t.Fatal(w.Body.String())
	}
	t.Log(answer.Current.Net, answer.Best.Net, answer.Best.Mount)
}

func TestTiltedFootprintLimits(t *testing.T) {
	f := plot(xy{}, xy{5, 0}, xy{5, 4}, xy{0, 4})
	p := Input{Profile: "home", Budget: 5000, Load: 12, Day: 8, Footprint: &f, Mount: Mount{Tilt: 25, Azimuth: 90}}
	packed, err := f.pack(p.Mount)
	if err != nil || packed.Count == 0 {
		t.Fatal(err)
	}
	p.Mount.RowGap = 4
	limited, err := f.pack(p.Mount)
	if err != nil || limited.Count >= packed.Count {
		t.Fatal(err, limited.Count)
	}
	raw, _ := json.Marshal(map[string]any{"Params": p, "Panels": packed.Count})
	mux := routes(&Store{dir: t.TempDir()})
	for _, path := range []string{"study", "orientation"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/"+path, bytes.NewReader(raw)))
		if w.Code != 400 {
			t.Fatal(path, w.Code)
		}
	}
}
