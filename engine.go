package main

import (
	"context"
	"errors"
	"math"
	"runtime"
	"sync"
)

type Appliance struct {
	Label                      string
	Count, Watts, Start, Hours int
}

type Input struct {
	Finance           *Assumptions `json:",omitempty"`
	Mount             Mount
	plane             []float64
	Blocks            []Block `json:",omitempty"`
	shadow            [][]float64
	Footprint         *Footprint  `json:",omitempty"`
	Location          *Location   `json:",omitempty"`
	Devices           []Appliance `json:",omitempty"`
	City, Budget, Day int
	Load              float64
	Profile           string
	Storm             bool
}

func (p Input) valid() bool {
	if (p.Finance != nil && !p.Finance.valid()) || !p.Mount.valid() {
		return false
	}
	if len(p.Blocks) > 8 {
		return false
	}
	for _, b := range p.Blocks {
		if math.Abs(b.X) > 3000 || math.Abs(b.Y) > 3000 || b.Width < .1 || b.Width > 100 || b.Depth < .1 || b.Depth > 100 || b.Height < .1 || b.Height > 150 {
			return false
		}
	}
	if p.Footprint != nil || p.Mount.Tilt > 0 {
		layout, err := p.site().pack(p.Mount)
		if err != nil || layout.Count == 0 {
			return false
		}
	}
	if p.Location != nil && !p.Location.valid() {
		return false
	}
	if len(p.Devices) > 0 {
		if len(p.Devices) > 10 {
			return false
		}
		total := 0
		for _, d := range p.Devices {
			if len([]rune(d.Label)) > 35 || d.Count < 1 || d.Count > 500 || d.Watts < 1 || d.Watts > 20000 || d.Start < 0 || d.Start > 23 || d.Hours < 1 || d.Hours > 24 {
				return false
			}
			total += d.Count * d.Watts * d.Hours
			if total > 60000 {
				return false
			}
		}
		if math.Abs(float64(total)/1000-p.Load) > 1e-8 {
			return false
		}
	}
	return p.City >= 0 && p.City < 5 && p.Day >= 1 && p.Day <= 365 && p.Load >= 1 && p.Load <= 60 && p.Budget >= 3000 && p.Budget <= 30000 && (p.Profile == "school" || p.Profile == "home" || p.Profile == "farm")
}

type System struct{ Panels, Battery, Cost int }
type Point struct{ Solar, Demand, Missing, Charge float64 }
type Result struct {
	System
	Coverage, Generated, Shortfall, Surplus float64
	Hours                                   int
	ShadeLoss                               float64
	Daily                                   [24]Point
	Monthly                                 [12]Point
}

func profile(p Input) (a [24]float64) {
	if len(p.Devices) > 0 {
		for _, d := range p.Devices {
			for i := 0; i < d.Hours; i++ {
				a[(d.Start+i)%24] += float64(d.Count*d.Watts) / 1000
			}
		}
		return
	}
	total := 0.
	for h := range a {
		a[h] = 1
		if p.Profile == "school" && h >= 8 && h < 16 {
			a[h] = 15
		}
		if p.Profile == "farm" && h >= 10 && h < 16 {
			a[h] = 8
		}
		if p.Profile == "home" && ((h >= 6 && h < 9) || (h >= 17 && h < 23)) {
			a[h] = 5
		}
		total += a[h]
	}
	for h := range a {
		a[h] *= p.Load / total
	}
	return
}

var monthEnd = [12]int{31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334, 365}

// Each GHI sample represents the hour ending at its timestamp.
// Treat the weather year as cyclic for the last interval.
func simulate(p Input, s System, ghi []float64, detail bool) Result {
	return runYear(p, s, ghi, detail, nil)
}

func runYear(p Input, s System, ghi []float64, detail bool, hourly []Point) Result {
	return simulateAged(p, s, ghi, detail, hourly, 1, 1)
}

func simulateAged(p Input, s System, ghi []float64, detail bool, hourly []Point, pvFactor, storageFactor float64) Result {
	r := Result{System: s}
	load := profile(p)
	capacity := float64(s.Battery) * .9 * storageFactor
	charge := 0.
	month := 0
	for i := 0; i < 8760; i++ {
		h := i % 24
		day := i / 24
		pv := generation(p, ghi, i, s.Panels) * pvFactor
		if p.shadow != nil {
			loss := pv * p.shadow[s.Panels][i]
			r.ShadeLoss += loss
			pv -= loss
		}
		demand := load[h]
		net := pv - demand
		missing := 0.
		if net >= 0 {
			stored := math.Min(capacity-charge, net*.95)
			charge += stored
			r.Surplus += math.Max(0, net-stored/.95)
		} else {
			used := math.Min(charge, -net/.95)
			charge -= used
			missing = math.Max(0, -net-used*.95)
			if missing > 1e-8 {
				r.Hours++
			}
		}
		r.Generated += pv
		r.Shortfall += missing
		if hourly != nil {
			hourly[i] = Point{pv, demand, missing, charge}
		}
		if detail {
			if day == monthEnd[month] {
				month++
			}
			m := &r.Monthly[month]
			m.Solar += pv
			m.Demand += demand
			m.Missing += missing
			if day == p.Day-1 {
				r.Daily[h] = Point{pv, demand, missing, charge}
			}
		}
	}
	r.Coverage = 100 * (1 - r.Shortfall/(365*p.Load))
	return r
}

// Bound CPU use across all concurrent HTTP requests.
var slots = make(chan struct{}, min(runtime.GOMAXPROCS(0), 8))

func plan(ctx context.Context, p Input, ghi []float64) (out [3]Result, err error) {
	return p.size(ctx, ghi)
}

// Keep the prepared irradiance and shade arrays for follow-up simulations.
func (p *Input) size(ctx context.Context, ghi []float64) (out [3]Result, err error) {
	var candidates []System
	limit := 40
	if p.Footprint != nil || p.Mount.Tilt > 0 {
		layout, e := p.site().pack(p.Mount)
		if e != nil {
			return out, e
		}
		limit = min(limit, layout.Count)
		if limit == 0 {
			return out, errors.New("no panels fit")
		}
	}
	err = p.prepare(ctx, limit, ghi)
	if err != nil {
		return out, err
	}
	for n := min(2, limit); n <= limit; n++ {
		for b := 0; b <= 60; b += 5 {
			cost := 1000 + n*300 + b*300
			if cost > p.Budget {
				break
			}
			candidates = append(candidates, System{n, b, cost})
		}
	}
	// Evaluate each system once. Reduce in catalog order for deterministic ties.
	loss := make([]float64, len(candidates))
	var wg sync.WaitGroup
	workers := min(cap(slots), len(candidates))
	for k := 0; k < workers; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			for i := k; i < len(candidates) && ctx.Err() == nil; i += workers {
				loss[i] = simulate(*p, candidates[i], ghi, false).Shortfall
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	for j, percent := range []int{60, 80, 100} {
		best := 0
		for i, s := range candidates {
			if s.Cost*100 > p.Budget*percent {
				continue
			}
			if loss[i] < loss[best]-1e-7 || math.Abs(loss[i]-loss[best]) < 1e-7 && s.Cost < candidates[best].Cost {
				best = i
			}
		}
		out[j] = simulate(*p, candidates[best], ghi, true)
	}
	return out, nil
}

func generation(p Input, ghi []float64, i, panels int) float64 {
	pv := ghi[(i+1)%8760] * .001 * .8 * .55 * float64(panels)
	if p.plane != nil {
		pv = p.plane[i] * float64(panels)
	}
	if p.Storm && (i/24-p.Day+366)%365 < 3 {
		pv *= .2
	}
	return pv
}
