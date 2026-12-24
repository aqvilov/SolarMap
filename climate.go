package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Location uses a fixed local offset in minutes, including fractional time zones.
type Location struct {
	Lat, Lon   float64
	Offset     int
	Historical bool
}

// Reject missing coordinates rather than silently selecting the Gulf of Guinea.
func (l *Location) UnmarshalJSON(raw []byte) error {
	var data struct {
		Lat, Lon   *float64
		Offset     *int
		Historical bool
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return err
	}
	if data.Lat == nil || data.Lon == nil || data.Offset == nil {
		return errors.New("incomplete location")
	}
	*l = Location{*data.Lat, *data.Lon, *data.Offset, data.Historical}
	return nil
}
func (l Location) valid() bool {
	return l.Lat >= -90 && l.Lat <= 90 && l.Lon >= -180 && l.Lon <= 180 && l.Offset >= -720 && l.Offset <= 840 && l.Offset%15 == 0
}
func (p Input) offset() int {
	if p.Location != nil {
		return p.Location.Offset
	}
	return 120
}

// Approximate horizontal irradiance at local hour midpoints using solar
// declination, equation of time and an assumed uniform atmospheric transmission.
// Like the archived series, samples are indexed by the end of each interval.
func estimate(l Location) []float64 {
	year := make([]float64, 8760)
	const rad = math.Pi / 180
	lat := l.Lat * rad
	for day := 1; day <= 365; day++ {
		b := 2 * math.Pi * float64(day-81) / 365
		delta := 23.45 * rad * math.Sin(b)
		equation := 9.87*math.Sin(2*b) - 7.53*math.Cos(b) - 1.5*math.Sin(b)
		flux := 1361 * (1 + .033*math.Cos(2*math.Pi*float64(day)/365))
		for h := 0; h < 24; h++ {
			angle := (float64(h) + .5 - 12 + (4*l.Lon+equation-float64(l.Offset))/60) * 15 * rad
			elevation := math.Sin(lat)*math.Sin(delta) + math.Cos(lat)*math.Cos(delta)*math.Cos(angle)
			year[((day-1)*24+h+1)%8760] = flux * .55 * math.Max(0, elevation)
		}
	}
	return year
}

type Climate struct {
	sites  [][]float64
	client *http.Client
	mu     sync.Mutex
	cache  map[string][]float64
	slots  chan struct{}
}

func climate(sites [][]float64) *Climate {
	return &Climate{sites: sites, client: &http.Client{Timeout: 14 * time.Second}, cache: make(map[string][]float64), slots: make(chan struct{}, 3)}
}
func (c *Climate) resolve(ctx context.Context, p Input) ([]float64, error) {
	if p.Location == nil {
		return c.sites[p.City], nil
	}
	l := *p.Location
	if !l.Historical {
		return estimate(l), nil
	}
	// Cache UTC years independently of user time zone.
	q := url.Values{"latitude": {strconv.FormatFloat(l.Lat, 'f', 5, 64)}, "longitude": {strconv.FormatFloat(l.Lon, 'f', 5, 64)},
		"start_date": {"2023-01-01"}, "end_date": {"2023-12-31"}, "models": {"era5"}, "hourly": {"shortwave_radiation"}, "timezone": {"GMT"}, "cell_selection": {"nearest"}}
	key := q.Encode()
	c.mu.Lock()
	raw := c.cache[key]
	c.mu.Unlock()
	if raw == nil {
		select {
		case c.slots <- struct{}{}:
			defer func() { <-c.slots }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		data, err := c.fetch(ctx, key)
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		if len(c.cache) >= 128 {
			for k := range c.cache {
				delete(c.cache, k)
				break
			}
		}
		c.cache[key] = data
		c.mu.Unlock()
		raw = data
	}
	local := make([]float64, len(raw))
	for i := range local {
		minute := (i+8760)*60 - l.Offset
		j := minute / 60
		fraction := float64(minute%60) / 60
		local[i] = raw[j%8760]*(1-fraction) + raw[(j+1)%8760]*fraction
	}
	return local, nil
}
func (c *Climate) fetch(ctx context.Context, key string) ([]float64, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://archive-api.open-meteo.com/v1/archive?"+key, nil)
	if err != nil {
		return nil, err
	}
	response, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("archive status %d", response.StatusCode)
	}
	var payload struct {
		Hourly struct {
			Radiation []*float64 `json:"shortwave_radiation"`
		}
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	if len(payload.Hourly.Radiation) != 8760 {
		return nil, errors.New("incomplete archive year")
	}
	data := make([]float64, 8760)
	for i, v := range payload.Hourly.Radiation {
		if v == nil || *v < 0 || *v > 1600 {
			return nil, errors.New("invalid archive sample")
		}
		data[i] = *v
	}
	return data, nil
}
func (c *Climate) forRequest(w http.ResponseWriter, r *http.Request, p Input) []float64 {
	data, err := c.resolve(r.Context(), p)
	if err != nil {
		http.Error(w, "ERA5 unavailable. Retry or select the offline estimate.", http.StatusBadGateway)
		return nil
	}
	return data
}
