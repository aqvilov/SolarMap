package main

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"time"
)

func exportCSV(weather *Climate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Params   Input
			Selected int
		}
		if !decode(w, r, &req) || !req.Params.valid() || req.Selected < 0 || req.Selected > 2 {
			http.Error(w, "Invalid plan", 400)
			return
		}
		p := req.Params
		ghi := weather.forRequest(w, r, p)
		if ghi == nil {
			return
		}
		plans, err := plan(r.Context(), p, ghi)
		if err != nil {
			return
		}
		p.shadow, err = p.shadows(r.Context(), plans[req.Selected].Panels)
		if err != nil {
			return
		}
		hours := make([]Point, 8760)
		runYear(p, plans[req.Selected].System, ghi, false, hours)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=solarmap-2023.csv")
		c := csv.NewWriter(w)
		defer c.Flush()
		c.Write([]string{"hour_start_local", "solar_kWh", "demand_kWh", "missing_kWh", "battery_end_kWh", "shade_loss_kWh"})
		start := time.Date(2023, 1, 1, 0, 0, 0, 0, time.FixedZone("local", p.offset()*60))
		f := func(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
		for i, h := range hours {
			if c.Write([]string{start.Add(time.Duration(i) * time.Hour).Format(time.RFC3339), f(h.Solar), f(h.Demand), f(h.Missing), f(h.Charge), f(generation(p, ghi, i, plans[req.Selected].Panels) - h.Solar)}) != nil {
				return
			}
		}
	}
}
