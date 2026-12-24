package main

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"testing"
)

func plot(points ...xy) Footprint {
	f := Footprint{Width: 1, Length: 2}
	for _, p := range points {
		f.Vertices = append(f.Vertices, Vertex{p.y / 110574.27582159436, p.x / 111319.49079327358})
	}
	return f
}
func TestRectangleLayout(t *testing.T) {
	f := plot(xy{}, xy{10, 0}, xy{10, 6}, xy{0, 6})
	l, err := f.measure()
	if err != nil || l.Count != 30 || l.UpperBound != 30 {
		t.Fatal(err, l.Count, l.UpperBound)
	}
	closeTo(t, l.Area, 60)
	closeTo(t, l.KWp, 16.5)
	f.Margin = 1
	f.Gap = .1
	l, _ = f.measure()
	if l.Count != 9 {
		t.Fatal(l.Count)
	}
	for i, p := range f.Vertices {
		x, y := p.Lon*111319.49079327358, p.Lat*110574.27582159436
		f.Vertices[i] = Vertex{(x + y) / math.Sqrt2 / 110574.27582159436, (x - y) / math.Sqrt2 / 111319.49079327358}
	}
	rotated, err := f.measure()
	if err != nil || rotated.Count != l.Count {
		t.Fatal(rotated.Count, err)
	}
	closeTo(t, rotated.Area, 60)
}
func TestNotch(t *testing.T) {
	f := plot(xy{}, xy{6, 0}, xy{6, 4}, xy{4, 4}, xy{4, 2}, xy{2, 2}, xy{2, 4}, xy{0, 4})
	l, err := f.measure()
	if err != nil || l.Count != 10 {
		t.Fatal(err, l.Count)
	}
	closeTo(t, l.Area, 20)
	for _, row := range l.Rows {
		if row.Corners[2].Lat > 2.1/110574 && row.Corners[0].Lon < 3/111319 && row.Corners[1].Lon > 3/111319 {
			t.Fatal("panel over notch")
		}
	}
}
func TestFootprintConstraints(t *testing.T) {
	f := plot(xy{}, xy{1, 0}, xy{1, 2}, xy{0, 2})
	p := Input{Footprint: &f, Load: 22, Budget: 12000, Day: 1, Profile: "school"}
	if !p.valid() {
		t.Fatal("one panel should fit")
	}
	out, err := plan(context.Background(), p, make([]float64, 8760))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range out {
		if r.Panels != 1 {
			t.Fatal(r)
		}
	}
	f.Margin = .1
	if p.valid() {
		t.Fatal("accepted unusable site")
	}
	l, err := f.measure()
	if err != nil || l.Count != 0 {
		t.Fatal(err, l.Count)
	}
	for _, bad := range []Footprint{plot(), plot(xy{}, xy{4, 4}, xy{4, 0}, xy{0, 4}), plot(xy{}, xy{}, xy{1, 1}), plot(xy{}, xy{1600, 0}, xy{0, 2})} {
		if _, err := bad.measure(); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestLayoutAPI(t *testing.T) {
	mux := routes(&Store{dir: t.TempDir()})
	f := plot(xy{}, xy{8, 0}, xy{8, 6}, xy{0, 6})
	for _, status := range []int{200, 400} {
		body, _ := json.Marshal(f)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/layout", bytes.NewReader(body)))
		if w.Code != status {
			t.Fatal(w.Code)
		}
		f.Width = 0
	}
}
