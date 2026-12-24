package main

import (
	"context"
	"encoding/json"
	"math"
	"math/bits"
	"net/http"
	"sort"
)

const degree = math.Pi / 180

type Mount struct{ Tilt, Azimuth, RowGap float64 }

func (m Mount) valid() bool {
	return m.Tilt >= 0 && m.Tilt <= 70 && m.Azimuth >= 0 && m.Azimuth <= 360 && m.RowGap >= 0 && m.RowGap <= 5
}
func (p Input) site() *Footprint {
	if p.Footprint != nil {
		return p.Footprint
	}
	sx, sy := metresPerDegree(0)
	return &Footprint{Width: 1.134, Length: 2.278, Gap: .02, Margin: .3, Vertices: []Vertex{{-7 / sy, -6 / sx}, {-7 / sy, 6 / sx}, {7 / sy, 6 / sx}, {7 / sy, -6 / sx}}}
}

type neighbor struct{ along, across float64 }
type rack struct {
	points                                     []grid
	front                                      [][]neighbor
	sin, cos, east, north, rise, width, length float64
}

func newRack(g Geometry, m Mount) rack {
	r := rack{points: grids(g.Panels), front: make([][]neighbor, len(g.Panels))}
	r.sin, r.cos = math.Sincos(m.Tilt * degree)
	r.east, r.north = math.Sincos(m.Azimuth * degree)
	if m.Tilt == 0 || len(g.Panels) == 0 {
		return r
	}
	p := g.Panels[0]
	r.width = math.Hypot(p[1].X-p[0].X, p[1].Y-p[0].Y)
	r.length = math.Hypot(p[3].X-p[0].X, p[3].Y-p[0].Y) / r.cos
	r.rise = r.length * r.sin
	// Packing starts at the sun-facing edge. Only earlier rows can cast
	// a shadow on the front face, so smaller arrays reuse the same prefixes.
	for i, panel := range g.Panels {
		for _, other := range g.Panels[:i] {
			x, y := other[0].X-panel[0].X, other[0].Y-panel[0].Y
			d := x*r.east + y*r.north
			if d > 1e-5 {
				r.front[i] = append(r.front[i], neighbor{d, -x*r.north + y*r.east})
			}
		}
	}
	return r
}
func (r rack) incidence(s Sun) float64 { return r.cos*s.Up + r.sin*(s.East*r.east+s.North*r.north) }

// Isotropic sky, albedo 0.2. Taper the assumed horizontal beam fraction
// near the horizon to avoid unstable division by small solar elevations.
func (r rack) irradiance(s Sun, ghi float64) (total, beamShare float64) {
	if r.sin == 0 {
		return ghi, 0
	}
	horizontal := .7 * min(1, max(0, s.Up)/.15)
	beam := horizontal * max(0, r.incidence(s)) / max(.000001, s.Up)
	sky := (1 - horizontal) * (1 + r.cos) / 2
	ground := .2 * (1 - r.cos) / 2
	factor := beam + sky + ground
	return ghi * factor, beam / factor
}
func fraction(mask uint16) float64 { return float64(bits.OnesCount16(mask)) / 16 }

// Parallel modules: project the upstream rectangle onto the receiving
// panel along the beam. The projection is a translation in panel coordinates.
func (r rack) masks(i int, s Sun, boxes []Block) (rows, obstacles uint16) {
	if s.Up <= 0 {
		return
	}
	for k, pt := range r.points[i] {
		if len(boxes) == 0 {
			break
		}
		z := r.rise * (float64(k/4) + .5) / 4
		if blockedAt(pt, z, s, boxes) {
			obstacles |= 1 << k
		}
	}
	dot := r.incidence(s)
	if dot <= 0 || r.sin == 0 {
		return
	}
	sideways := -s.East*r.north + s.North*r.east
	for _, n := range r.front[i] {
		offset := n.along * s.Up / dot
		if offset >= r.length {
			continue
		}
		dx := n.across - n.along*r.sin*sideways/dot
		if math.Abs(dx) >= r.width {
			continue
		}
		var row uint16
		for x := 0; x < 4; x++ {
			if math.Abs((float64(x)-1.5)*r.width/4-dx) <= r.width/2 {
				row |= 1 << x
			}
		}
		for y := 0; y < 4 && offset+(float64(y)+.5)*r.length/4 < r.length; y++ {
			rows |= row << (4 * y)
		}
	}
	return
}

type Score struct {
	Mount                         Mount
	Net, Potential, Loss, RowLoss float64
	MonthlyLoss                   [12]float64
}

func (p *Input) prepare(ctx context.Context, count int, ghi []float64) error {
	if p.Mount.Tilt == 0 {
		var err error
		p.shadow, err = p.shadows(ctx, count)
		return err
	}
	p.plane = make([]float64, 8760)
	p.shadow = make([][]float64, count+1)
	for i := 1; i <= count; i++ {
		p.shadow[i] = make([]float64, 8760)
	}
	_, err := p.evaluate(ctx, count, ghi, 1)
	return err
}

// When called by prepare, also populate the per-panel-count simulation cache.
func (p Input) evaluate(ctx context.Context, count int, ghi []float64, stride int) (Score, error) {
	score := Score{Mount: p.Mount}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return score, ctx.Err()
	}
	g := p.geometry(count)
	if len(g.Panels) < count {
		return score, nil
	}
	r := newRack(g, p.Mount)
	month := 0
	for day := 0; day < 365; day += stride {
		if ctx.Err() != nil {
			return score, ctx.Err()
		}
		for day >= monthEnd[month] {
			month++
		}
		for h := 0; h < 24; h++ {
			i := day*24 + h
			if ghi[(i+1)%8760] == 0 {
				continue
			}
			s := sunAt(p.location(), day+1, float64(h)+.5)
			total, beam := r.irradiance(s, ghi[(i+1)%8760])
			unit := total * .001 * .8 * .55
			if p.plane != nil {
				p.plane[i] = unit
			}
			if p.Storm && (day-p.Day+366)%365 < 3 {
				unit *= .2
			}
			sum := 0.
			for j := range g.Panels {
				rows, blocks := r.masks(j, s, p.Blocks)
				mutual := fraction(rows&^blocks) * beam
				sum += fraction(blocks) + mutual
				score.RowLoss += unit * mutual
				if p.plane != nil {
					p.shadow[j+1][i] = sum / float64(j+1)
				}
			}
			score.Potential += unit * float64(count)
			score.Loss += unit * sum
			score.MonthlyLoss[month] += unit * sum
		}
	}
	score.Net = score.Potential - score.Loss
	return score, nil
}

func (c *Climate) optimize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Params Input
		Panels int
	}
	if !decode(w, r, &req) || !req.Params.valid() || req.Panels < 1 || req.Panels > 40 {
		http.Error(w, "Invalid orientation request", 400)
		return
	}
	p := req.Params
	if len(p.geometry(req.Panels).Panels) < req.Panels {
		http.Error(w, "Array does not fit", 400)
		return
	}
	ghi := c.forRequest(w, r, p)
	if ghi == nil {
		return
	}
	current, err := p.evaluate(r.Context(), req.Panels, ghi, 1)
	if err != nil {
		return
	}
	best := current
	var shortlist []Score
	// Include axes aligned with the traced site's first edge.
	f := p.site()
	a, b := f.Vertices[0], f.Vertices[1]
	sx, sy := metresPerDegree(a.Lat)
	axis := math.Mod(360-math.Atan2((b.Lat-a.Lat)*sy, math.Remainder(b.Lon-a.Lon, 360)*sx)/degree, 90)
	for az := 0; az < 360; az += 45 {
		angles := []float64{float64(az)}
		if az%90 == 0 && axis > .01 && axis < 89.99 {
			angles = append(angles, float64(az)+axis)
		}
		for _, angle := range angles {
			for tilt := 10; tilt <= 60; tilt += 10 {
				p.Mount.Tilt = float64(tilt)
				p.Mount.Azimuth = angle
				candidate, err := p.evaluate(r.Context(), req.Panels, ghi, 14)
				if err != nil {
					return
				}
				if candidate.Potential > 0 {
					shortlist = append(shortlist, candidate)
				}
			}
		}
	}
	sort.SliceStable(shortlist, func(i, j int) bool { return shortlist[i].Net > shortlist[j].Net })
	for _, s := range append(shortlist[:min(4, len(shortlist))], Score{}) {
		p.Mount = s.Mount
		full, err := p.evaluate(r.Context(), req.Panels, ghi, 1)
		if err != nil {
			return
		}
		if full.Net > best.Net+1e-7 {
			best = full
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Current, Best Score
		Candidates    int
	}{current, best, len(shortlist)})
}
