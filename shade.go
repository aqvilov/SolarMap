package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
)

// Local ENU frame, metres, with z=0 at the plane of the modules.
type Vec struct{ X, Y float64 }
type Block struct{ X, Y, Width, Depth, Height float64 }
type Panel [4]Vec
type Geometry struct {
	Boundary []Vec
	Panels   []Panel
}
type Sun struct{ East, North, Up float64 }
type Frame struct {
	Sun
	Shade              []float64
	RowMask, BlockMask []uint16
}
type Study struct {
	Geometry
	Frames                         []Frame
	MonthlyLoss                    [12]float64
	Loss, Potential, RowLoss, Rise float64
}

func (p Input) location() Location {
	if p.Location != nil {
		return *p.Location
	}
	return []Location{{-25.75, 28.19, 120, true}, {-33.925, 18.42, 120, true}, {-29.86, 31.02, 120, true}, {-26.2, 28.04, 120, true}, {-28.46, 21.24, 120, true}}[p.City]
}

// Use the same declination and equation of time as the offline climate model.
func sunAt(l Location, day int, hour float64) Sun {
	const rad = math.Pi / 180
	b := 2 * math.Pi * float64(day-81) / 365
	delta := 23.45 * rad * math.Sin(b)
	equation := 9.87*math.Sin(2*b) - 7.53*math.Cos(b) - 1.5*math.Sin(b)
	angle := (hour - 12 + (4*l.Lon+equation-float64(l.Offset))/60) * 15 * rad
	sd, cd := math.Sincos(delta)
	sl, cl := math.Sincos(l.Lat * rad)
	sa, ca := math.Sincos(angle)
	return Sun{-cd * sa, cl*sd - sl*cd*ca, sl*sd + cl*cd*ca}
}
func mix(a, b Vec, k float64) Vec { return Vec{a.X + (b.X-a.X)*k, a.Y + (b.Y-a.Y)*k} }
func (p Input) geometry(count int) Geometry {
	f := p.Footprint
	if p.Mount.Tilt > 0 {
		f = p.site()
	}
	var g Geometry
	if f == nil {
		// Stable origin and ordering across budget tiers.
		g.Boundary = []Vec{{-6, -7}, {6, -7}, {6, 7}, {-6, 7}}
		for i := 0; i < count; i++ {
			x := float64(i%8)*1.25 - 4.94
			y := float64(i/8)*2.5 - 6.14
			g.Panels = append(g.Panels, Panel{{x, y}, {x + 1.134, y}, {x + 1.134, y + 2.278}, {x, y + 2.278}})
		}
		return g
	}
	layout, _ := f.pack(p.Mount)
	origin := f.Vertices[0]
	sx, sy := metresPerDegree(origin.Lat)
	var center Vec
	for _, v := range f.Vertices {
		center.X += math.Remainder(v.Lon-origin.Lon, 360) * sx / float64(len(f.Vertices))
		center.Y += (v.Lat - origin.Lat) * sy / float64(len(f.Vertices))
	}
	local := func(v Vertex) Vec {
		return Vec{math.Remainder(v.Lon-origin.Lon, 360)*sx - center.X, (v.Lat-origin.Lat)*sy - center.Y}
	}
	for _, v := range f.Vertices {
		g.Boundary = append(g.Boundary, local(v))
	}
	width := f.Width
	if layout.Rotated {
		width = f.Length
	}
	for _, row := range layout.Rows {
		a, b, c, d := local(row.Corners[0]), local(row.Corners[1]), local(row.Corners[2]), local(row.Corners[3])
		step := width + f.Gap
		total := float64(row.Count)*step - f.Gap
		for i := 0; i < row.Count && len(g.Panels) < count; i++ {
			u := float64(i) * step / total
			v := u + width/total
			g.Panels = append(g.Panels, Panel{mix(a, b, u), mix(a, b, v), mix(d, c, v), mix(d, c, u)})
		}
		if len(g.Panels) == count {
			break
		}
	}
	return g
}

const samples = 4

type grid [samples * samples]Vec

func grids(panels []Panel) []grid {
	points := make([]grid, len(panels))
	for i, p := range panels {
		for j := range points[i] {
			u, v := (float64(j%samples)+.5)/samples, (float64(j/samples)+.5)/samples
			points[i][j] = mix(mix(p[0], p[1], u), mix(p[3], p[2], u), v)
		}
	}
	return points
}

// Intersect a sunward ray from the panel plane with the box's x/y slabs.
// Height limits the ray segment. Stop at the first blocker to avoid double counting.
func blocked(p Vec, s Sun, boxes []Block) bool { return blockedAt(p, 0, s, boxes) }
func blockedAt(p Vec, z float64, s Sun, boxes []Block) bool {
	for _, b := range boxes {
		if b.Height <= z {
			continue
		}
		lo, hi := 0., (b.Height-z)/s.Up
		if math.Abs(s.East) < 1e-12 {
			if math.Abs(p.X-b.X) > b.Width/2 {
				continue
			}
		} else {
			a, c := (b.X-b.Width/2-p.X)/s.East, (b.X+b.Width/2-p.X)/s.East
			lo = max(lo, min(a, c))
			hi = min(hi, max(a, c))
		}
		if hi < lo {
			continue
		}
		if math.Abs(s.North) < 1e-12 {
			if math.Abs(p.Y-b.Y) > b.Depth/2 {
				continue
			}
		} else {
			a, c := (b.Y-b.Depth/2-p.Y)/s.North, (b.Y+b.Depth/2-p.Y)/s.North
			lo = max(lo, min(a, c))
			hi = min(hi, max(a, c))
		}
		if hi >= lo {
			return true
		}
	}
	return false
}
func shade(g grid, s Sun, boxes []Block) float64 {
	if s.Up <= 0 || len(boxes) == 0 {
		return 0
	}
	hits := 0
	for _, pt := range g {
		if blocked(pt, s, boxes) {
			hits++
		}
	}
	return float64(hits) / float64(len(g))
}

// Prefix sums let every candidate and battery size reuse the same ray tests.
func (p Input) shadows(ctx context.Context, count int) ([][]float64, error) {
	if len(p.Blocks) == 0 {
		return nil, nil
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	points := grids(p.geometry(count).Panels)
	table := make([][]float64, count+1)
	for n := 1; n <= count; n++ {
		table[n] = make([]float64, 8760)
	}
	for i := 0; i < 8760; i++ {
		if i%24 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		sun := sunAt(p.location(), i/24+1, float64(i%24)+.5)
		if sun.Up <= 0 {
			continue
		}
		sum := 0.
		for j, g := range points {
			sum += shade(g, sun, p.Blocks)
			table[j+1][i] = sum / float64(j+1)
		}
	}
	return table, nil
}
func (c *Climate) study(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Params Input
		Panels int
	}
	if !decode(w, r, &req) || !req.Params.valid() || req.Panels < 1 || req.Panels > 40 {
		http.Error(w, "Invalid study", 400)
		return
	}
	p := req.Params
	result := Study{Geometry: p.geometry(req.Panels)}
	if len(result.Panels) != req.Panels {
		http.Error(w, "Panels exceed site capacity", 400)
		return
	}
	ghi := c.forRequest(w, r, p)
	if ghi == nil {
		return
	}
	mount := newRack(result.Geometry, p.Mount)
	result.Rise = mount.rise
	for i := 0; i < 288; i++ {
		frame := Frame{Sun: sunAt(p.location(), p.Day, float64(i)/12)}
		frame.Shade = make([]float64, req.Panels)
		frame.RowMask = make([]uint16, req.Panels)
		frame.BlockMask = make([]uint16, req.Panels)
		if frame.Up > 0 {
			for j := range result.Panels {
				row, block := mount.masks(j, frame.Sun, p.Blocks)
				frame.RowMask[j] = row
				frame.BlockMask[j] = block
				frame.Shade[j] = fraction(row | block)
			}
		}
		result.Frames = append(result.Frames, frame)
	}
	score, err := p.evaluate(r.Context(), req.Panels, ghi, 1)
	if err != nil {
		return
	}
	result.Potential = score.Potential
	result.Loss = score.Loss
	result.MonthlyLoss = score.MonthlyLoss
	result.RowLoss = score.RowLoss
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
