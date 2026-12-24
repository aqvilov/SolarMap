package main

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"sort"
)

type Vertex struct{ Lat, Lon float64 }
type Footprint struct {
	Vertices                   []Vertex
	Width, Length, Gap, Margin float64
}

// A run describes one continuous row of modules. Corners are ordered
// bottom left, bottom right, top right, top left in the panel frame.
type Run struct {
	Corners [4]Vertex
	Count   int
}
type Layout struct {
	Area, KWp         float64
	Count, UpperBound int
	Rotated           bool
	Rows              []Run
}
type xy struct{ x, y float64 }

func cross(a, b, c xy) float64        { return (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x) }
func overlap(a, b, c, d float64) bool { return max(min(a, b), min(c, d)) <= min(max(a, b), max(c, d)) }
func intersects(a, b, c, d xy) bool {
	return overlap(a.x, b.x, c.x, d.x) && overlap(a.y, b.y, c.y, d.y) && cross(a, b, c)*cross(a, b, d) <= 0 && cross(c, d, a)*cross(c, d, b) <= 0
}
func inside(v []xy, p xy) bool {
	in := false
	for i, a := range v {
		b := v[(i+1)%len(v)]
		if (a.y > p.y) != (b.y > p.y) && p.x < a.x+(b.x-a.x)*(p.y-a.y)/(b.y-a.y) {
			in = !in
		}
	}
	return in
}

// Project into a local WGS84 tangent plane with x along the first edge.
func (f Footprint) measure() (Layout, error) { return f.pack(Mount{}) }
func (f Footprint) pack(m Mount) (Layout, error) {
	var best Layout
	n := len(f.Vertices)
	if n < 3 || n > 64 {
		return best, errors.New("Place 3 to 64 corners.")
	}
	if f.Width < .5 || f.Width > 3 || f.Length < .5 || f.Length > 3 || f.Gap < 0 || f.Gap > 2 || f.Margin < 0 || f.Margin > 10 {
		return best, errors.New("Check panel dimensions, gap and edge clearance.")
	}
	origin := f.Vertices[0]
	sx, sy := metresPerDegree(origin.Lat)
	v := make([]xy, n)
	var cos, sin, low, high float64
	for i, p := range f.Vertices {
		if math.Abs(p.Lat) > 85.05113 || math.Abs(p.Lon) > 180 {
			return best, errors.New("Outside satellite map bounds.")
		}
		x, y := math.Remainder(p.Lon-origin.Lon, 360)*sx, (p.Lat-origin.Lat)*sy
		if math.Hypot(x, y) > 1500 {
			return best, errors.New("Keep all corners within 1.5 km of the first point.")
		}
		if i == 1 {
			theta := math.Atan2(y, x)
			cos, sin = math.Cos(theta), math.Sin(theta)
			if m.Tilt > 0 {
				sin, cos = math.Sincos(m.Azimuth * degree)
				cos = -cos
			}
		}
		v[i] = xy{x*cos + y*sin, -x*sin + y*cos}
		low = min(low, v[i].y)
		high = max(high, v[i].y)
	}
	for i, a := range v {
		b := v[(i+1)%n]
		if math.Hypot(b.x-a.x, b.y-a.y) < .05 {
			return best, errors.New("Corners are too close. Remove the duplicate point.")
		}
		best.Area += a.x*b.y - b.x*a.y
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			if intersects(a, b, v[j], v[(j+1)%n]) {
				return best, errors.New("Edges cross. Move a corner or undo the last point.")
			}
		}
	}
	best.Area = math.Abs(best.Area) / 2
	if best.Area < .01 {
		return best, errors.New("Draw a polygon with nonzero area.")
	}
	best.UpperBound = int(math.Floor(best.Area/(f.Width*f.Length) + 1e-8))
	geo := func(x, y float64) Vertex { return Vertex{origin.Lat + (x*sin+y*cos)/sy, origin.Lon + (x*cos-y*sin)/sx} }
	// Try both orientations and align rows to either edge or the center.
	for _, rotated := range []bool{false, true} {
		w, h := f.Width, f.Length
		if rotated {
			w, h = h, w
		}
		gap := f.Gap
		if m.Tilt > 0 {
			h *= math.Cos(m.Tilt * degree)
			gap += m.RowGap
		}
		step := h + gap
		space := high - low - 2*f.Margin
		num := int(math.Floor((space + gap + 1e-8) / step))
		for _, shift := range []float64{0, .5, 1} {
			var rows []Run
			count := 0
			start := low + shift*(space+gap-float64(num)*step)
			for k := 0; k < num; k++ {
				y := start + float64(k)*step
				nextX := math.Inf(-1)
				for _, span := range strips(v, y, y+h+2*f.Margin) {
					left, right := max(nextX, span.x+f.Margin), span.y-f.Margin
					size := int(math.Floor((right - left + f.Gap + 1e-8) / (w + f.Gap)))
					if size < 1 {
						continue
					}
					right = left + float64(size)*(w+f.Gap) - f.Gap
					nextX = right + f.Gap
					bottom := y + f.Margin
					rows = append(rows, Run{[4]Vertex{geo(left, bottom), geo(right, bottom), geo(right, bottom+h), geo(left, bottom+h)}, size})
					count += size
				}
			}
			if count > best.Count {
				best.Rows = rows
				best.Count = count
				best.Rotated = rotated
			}
		}
	}
	best.KWp = float64(best.Count) * .55
	return best, nil
}

// Clip every boundary segment to the horizontal band. Between the resulting
// blocked x intervals, one midpoint test proves the whole strip is inside.
func strips(v []xy, lo, hi float64) []xy {
	blocked := make([]xy, 0, len(v))
	for i, a := range v {
		b := v[(i+1)%len(v)]
		if a.y > b.y {
			a, b = b, a
		}
		if b.y <= lo+1e-9 || a.y >= hi-1e-9 {
			continue
		}
		x1, x2 := a.x, b.x
		if a.y < lo {
			x1 += (lo - a.y) * (b.x - a.x) / (b.y - a.y)
		}
		if b.y > hi {
			x2 -= (b.y - hi) * (b.x - a.x) / (b.y - a.y)
		}
		blocked = append(blocked, xy{min(x1, x2), max(x1, x2)})
	}
	sort.Slice(blocked, func(i, j int) bool { return blocked[i].x < blocked[j].x })
	var result []xy
	var end float64
	for i, s := range blocked {
		if i > 0 && s.x > end && inside(v, xy{(s.x + end) / 2, (lo + hi) / 2}) {
			result = append(result, xy{end, s.x})
		}
		if i == 0 || s.y > end {
			end = s.y
		}
	}
	return result
}
func measureHandler(w http.ResponseWriter, r *http.Request) {
	var f Footprint
	if !decode(w, r, &f) {
		http.Error(w, "Invalid outline", 400)
		return
	}
	result, err := f.measure()
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
func metresPerDegree(latitude float64) (float64, float64) {
	const rad = math.Pi / 180
	const e2 = .00669437999014
	lat := latitude * rad
	r := 1 - e2*math.Pow(math.Sin(lat), 2)
	sx := 6378137 * rad * math.Cos(lat) / math.Sqrt(r)
	sy := 6378137 * rad * (1 - e2) / math.Pow(r, 1.5)
	return sx, sy
}
