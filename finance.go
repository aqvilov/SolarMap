package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
)

const horizon = 25

// USD at year-one prices, annual rates in percentage points.
type Assumptions struct {
	BaseCost, PanelCost, StorageCost           float64
	Tariff, TariffGrowth, Discount, CostGrowth float64
	MaintenancePct, PanelFade, BatteryFade     float64
	BatteryLife, InverterLife                  int
	BatteryPerKWh, InverterCost                float64
}

func defaultsFinance() Assumptions {
	return Assumptions{BaseCost: 1000, PanelCost: 300, StorageCost: 300,
		Tariff: .25, TariffGrowth: 2, Discount: 7, CostGrowth: 2, MaintenancePct: 1,
		PanelFade: .5, BatteryFade: 2, BatteryLife: 10, InverterLife: 15, BatteryPerKWh: 300, InverterCost: 800}
}

func (a Assumptions) valid() bool {
	return a.BaseCost >= 0 && a.BaseCost <= 100000 && a.PanelCost >= 0 && a.PanelCost <= 10000 &&
		a.BaseCost+a.PanelCost >= 1 && a.StorageCost >= 0 && a.StorageCost <= 10000 &&
		a.Tariff >= 0 && a.Tariff <= 100 && a.TariffGrowth >= -20 && a.TariffGrowth <= 30 &&
		a.Discount >= 0 && a.Discount <= 50 && a.CostGrowth >= -20 && a.CostGrowth <= 30 &&
		a.MaintenancePct >= 0 && a.MaintenancePct <= 100 &&
		a.PanelFade >= 0 && a.PanelFade <= 100 && a.BatteryFade >= 0 && a.BatteryFade <= 100 &&
		a.BatteryLife >= 1 && a.BatteryLife <= horizon && a.InverterLife >= 1 && a.InverterLife <= horizon &&
		a.BatteryPerKWh >= 0 && a.BatteryPerKWh <= 10000 && a.InverterCost >= 0 && a.InverterCost <= 100000
}

type CashFlow struct {
	Year                                              int
	PanelPct, UsableKWh, Generated, Delivered, Tariff float64
	Savings, Maintenance, BatteryCost, InverterCost   float64
	Net, Discounted, Balance, PresentBalance          float64
}

type Forecast struct {
	Panels, Battery                                 int
	Cost                                            float64
	ROI, NPV                                        float64
	Payback, DiscountedPayback, LCOE, DeliveredCost *float64
	Years                                           [horizon + 1]CashFlow
}

// First crossing with linear interpolation. Later replacements can lower the balance again.
func crossing(previous, flow float64, year int) *float64 {
	if previous < 0 && previous+flow >= 0 {
		years := float64(year-1) - previous/flow
		return &years
	}
	return nil
}

func projectCash(ctx context.Context, p Input, s System, ghi []float64, a Assumptions) (Forecast, error) {
	capital := a.BaseCost + float64(s.Panels)*a.PanelCost + float64(s.Battery)*a.StorageCost
	f := Forecast{Panels: s.Panels, Battery: s.Battery, Cost: capital}
	f.Years[0] = CashFlow{Net: -capital, Discounted: -capital, Balance: -capital, PresentBalance: -capital}
	costs, generated, delivered := capital, 0., 0.
	for y := 1; y <= horizon; y++ {
		if err := ctx.Err(); err != nil {
			return Forecast{}, err
		}
		age := y - 1
		batteryAge := age % a.BatteryLife
		pv := math.Pow(1-a.PanelFade/100, float64(age))
		storage := math.Pow(1-a.BatteryFade/100, float64(batteryAge))
		r := simulateAged(p, s, ghi, false, nil, pv, storage)
		row := &f.Years[y]
		row.Year = y
		row.PanelPct = 100 * pv
		row.UsableKWh = float64(s.Battery) * .9 * storage
		row.Generated = r.Generated
		row.Delivered = max(0, min(r.Generated, p.Load*365-r.Shortfall))
		row.Tariff = a.Tariff * math.Pow(1+a.TariffGrowth/100, float64(age))
		row.Savings = row.Delivered * row.Tariff
		growth := math.Pow(1+a.CostGrowth/100, float64(age))
		row.Maintenance = capital * a.MaintenancePct / 100 * growth
		if age > 0 && batteryAge == 0 {
			row.BatteryCost = float64(s.Battery) * a.BatteryPerKWh * growth
		}
		if age > 0 && age%a.InverterLife == 0 {
			row.InverterCost = a.InverterCost * growth
		}
		expenses := row.Maintenance + row.BatteryCost + row.InverterCost
		discount := math.Pow(1+a.Discount/100, -float64(y))
		costs += expenses * discount
		generated += row.Generated * discount
		delivered += row.Delivered * discount
		row.Net = row.Savings - expenses
		row.Discounted = row.Net * discount
		prev := f.Years[age]
		row.Balance = prev.Balance + row.Net
		row.PresentBalance = prev.PresentBalance + row.Discounted
		if f.Payback == nil {
			f.Payback = crossing(prev.Balance, row.Net, y)
		}
		if f.DiscountedPayback == nil {
			f.DiscountedPayback = crossing(prev.PresentBalance, row.Discounted, y)
		}
	}
	f.ROI = 100 * f.Years[horizon].Balance / capital
	f.NPV = f.Years[horizon].PresentBalance
	if generated > 0 {
		v := costs / generated
		f.LCOE = &v
	}
	if delivered > 0 {
		v := costs / delivered
		f.DeliveredCost = &v
	}
	return f, nil
}

func (c *Climate) finance(w http.ResponseWriter, r *http.Request) {
	var p Input
	if !decode(w, r, &p) || !p.valid() {
		http.Error(w, "Invalid project or finance assumptions", 400)
		return
	}
	ghi := c.forRequest(w, r, p)
	if ghi == nil {
		return
	}
	ctx := r.Context()
	plans, err := p.size(ctx, ghi)
	if err != nil {
		http.Error(w, "Cannot size system", 400)
		return
	}
	report := struct {
		Assumptions Assumptions
		Systems     [3]Forecast
	}{Assumptions: defaultsFinance()}
	if p.Finance != nil {
		report.Assumptions = *p.Finance
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return
	}
	for i, plan := range plans {
		report.Systems[i], err = projectCash(ctx, p, plan.System, ghi, report.Assumptions)
		if err != nil {
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(report)
}
