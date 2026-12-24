package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGlobalEstimate(t *testing.T) {
	for _, lat := range []float64{-90, 90} {
		a := estimate(Location{Lat: lat})
		if len(a) != 8760 {
			t.Fatal(len(a))
		}
		if (a[172*24] > 0) != (lat > 0) || (a[355*24] > 0) != (lat < 0) {
			t.Fatal("polar seasons")
		}
	}
	a := estimate(Location{})
	b := estimate(Location{Lon: 90, Offset: 360})
	closeTo(t, a[12], b[12])
	if a[12] < 500 || a[1] != 0 {
		t.Fatal("solar hour")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestArchive(t *testing.T) {
	c := climate(nil)
	calls := 0
	c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Query().Get("models") != "era5" || r.URL.Query().Get("latitude") != "45.00000" {
			t.Error(r.URL)
		}
		samples := make([]float64, 8760)
		samples[0] = 400
		samples[1] = 100
		if calls == 2 {
			samples = samples[:3]
		}
		body, _ := json.Marshal(map[string]any{"hourly": map[string]any{"shortwave_radiation": samples}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	p := Input{Location: &Location{Lat: 45, Offset: 330, Historical: true}}
	a, err := c.resolve(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, a[6], 250)
	p.Location.Offset = -120
	a, err = c.resolve(context.Background(), p)
	if err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	closeTo(t, a[8758], 400)
	p.Location.Lon = 1
	w := httptest.NewRecorder()
	if c.forRequest(w, httptest.NewRequest("GET", "/", nil), p) != nil || w.Code != 502 {
		t.Fatal("invalid series accepted")
	}
}
func TestCoordinateAPI(t *testing.T) {
	mux := routes(&Store{dir: t.TempDir()})
	for _, loc := range []string{`{"Lat":91,"Lon":0,"Offset":0}`, `{"Lat":0,"Lon":181,"Offset":0}`, `{"Lat":0,"Offset":0}`, `{"Lat":0,"Lon":0,"Offset":1}`, `{"Lat":-90,"Lon":-180,"Offset":-720}`} {
		body := `{"Location":` + loc + `,"Load":15,"Profile":"home","Day":1,"Budget":9000}`
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/plan", strings.NewReader(body)))
		if strings.Contains(loc, "-90") {
			if w.Code != 200 {
				t.Fatal(w.Code)
			}
		} else if w.Code != 400 {
			t.Fatal(loc)
		}
	}
}
