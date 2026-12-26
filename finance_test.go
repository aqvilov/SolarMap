package main

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"testing"
)

func TestFinanceKnownFlows(t *testing.T) {
	// Exactly one kWh generated and consumed each day at noon.
	ghi := make([]float64, 8760)
	for i := 13; i < len(ghi); i += 24 {
		ghi[i] = 1000 / .44
	}
	p := Input{Load: 1, Devices: []Appliance{{"pump", 1, 1000, 12, 1}}}
	a := Assumptions{BaseCost: 850, PanelCost: 150, Tariff: 1, Discount: 10, MaintenancePct: 1, BatteryLife: 25, InverterLife: 25}
	f, err := projectCash(context.Background(), p, System{Panels: 1, Cost: 1000}, ghi, a)
	if err != nil {
		t.Fatal(err)
	}
	annuity := (1 - math.Pow(1.1, -25)) / .1
	closeTo(t, f.NPV, 355*annuity-1000)
	closeTo(t, *f.ROI, 787.5)
	closeTo(t, *f.LCOE, (1000+10*annuity)/(365*annuity))
	closeTo(t, *f.DeliveredCost, *f.LCOE)
	closeTo(t, *f.Payback, 1000./355)
	closeTo(t, *f.DiscountedPayback, 3+(1000-355*(1-math.Pow(1.1, -3))/.1)*math.Pow(1.1, 4)/355)
	closeTo(t, f.Years[0].Net, -1000)
}

func TestFinanceAging(t *testing.T) {
	p := Input{Load: 20, Profile: "home"}
	a := defaultsFinance()
	a.BatteryFade = 10
	a.PanelFade = 1
	a.CostGrowth = 0
	f, err := projectCash(context.Background(), p, System{10, 5, 5500}, estimate(p.location()), a)
	if err != nil {
		t.Fatal(err)
	}
	y := f.Years
	closeTo(t, y[25].Generated, y[1].Generated*math.Pow(.99, 24))
	closeTo(t, y[2].Tariff, .255)
	closeTo(t, y[10].UsableKWh, 4.5*math.Pow(.9, 9))
	closeTo(t, y[11].UsableKWh, 4.5)
	if y[11].Delivered <= y[10].Delivered {
		t.Fatal("replacement did not restore storage")
	}
	for i, row := range y[1:] {
		if (row.BatteryCost == 1500) != (i == 10 || i == 20) || (row.InverterCost == 800) != (i == 15) {
			t.Fatal(row)
		}
		closeTo(t, row.Net, row.Savings-55-row.BatteryCost-row.InverterCost)
	}
	if *f.DeliveredCost <= *f.LCOE {
		t.Fatal("losses ignored")
	}
}

func TestFinanceNoSun(t *testing.T) {
	p := Input{Load: 12, Profile: "home"}
	f, err := projectCash(context.Background(), p, System{Panels: 2, Cost: 1600}, make([]float64, 8760), defaultsFinance())
	if err != nil || f.LCOE != nil || f.DeliveredCost != nil || f.Payback != nil || f.DiscountedPayback != nil || f.Years[11].BatteryCost != 0 {
		t.Fatal(err, f.Years[11])
	}
	closeTo(t, f.Years[16].InverterCost, 800*math.Pow(1.02, 15))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := projectCash(ctx, p, System{}, nil, defaultsFinance()); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestFinanceAPI(t *testing.T) {
	h := routes(nil)
	p := Input{Profile: "school", Day: 166, Load: 22, Budget: 12000, Storm: true, Mount: Mount{Tilt: 30, RowGap: .2}, Blocks: []Block{{1, 7, 3, 1, 6}}}
	post := func(path string, status int, out any) {
		body, _ := json.Marshal(p)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", path, bytes.NewReader(body)))
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var plans [3]Result
	var report struct {
		Systems     [3]Forecast
		Assumptions Assumptions
	}
	post("/api/plan", 200, &plans)
	post("/api/v1/finance", 200, &report)
	if report.Assumptions != defaultsFinance() {
		t.Fatal(report.Assumptions)
	}
	for i, f := range report.Systems {
		if f.Panels != plans[i].Panels || f.Battery != plans[i].Battery || f.Cost != float64(plans[i].Cost) {
			t.Fatal(i)
		}
		closeTo(t, f.Years[1].Generated, plans[i].Generated)
		closeTo(t, f.Years[1].Delivered, 365*p.Load-plans[i].Shortfall)
	}
	p.Finance = &report.Assumptions
	p.Finance.PanelCost = 200
	post("/api/v1/finance", 200, &report)
	for i, f := range report.Systems {
		closeTo(t, f.Years[0].Net, -float64(plans[i].Cost-100*f.Panels))
	}
	p.Finance.BatteryLife = 0
	post("/api/v1/finance", 400, nil)
	p.Finance.BatteryLife = 10
	p.Finance.PanelFade = 101
	post("/api/v1/finance", 400, nil)
}

func TestFundingSchedule(t *testing.T) {
	a := Assumptions{GrantPct: 20, GrantAmount: 100, PurchaseTaxPct: 10, LoanPct: 75, LoanYears: 2}
	f := Forecast{Cost: 1000}
	f.fund(a)
	start := f.Years[0]
	closeTo(t, start.Grant, 300)
	closeTo(t, start.PurchaseTax, 100)
	closeTo(t, start.LoanDraw, 600)
	closeTo(t, start.Net, -200)
	closeTo(t, f.MonthlyPayment, 25)
	closeTo(t, f.Years[1].Debt, 300)
	closeTo(t, f.Years[2].Principal, 300)
	closeTo(t, f.Years[3].Payment, 0)

	a.LoanRate = 12
	f = Forecast{Cost: 1000}
	f.fund(a)
	payment := 600 * .01 / (1 - math.Pow(1.01, -24))
	closeTo(t, f.MonthlyPayment, payment)
	closeTo(t, f.Years[1].Payment, 12*payment)
	closeTo(t, f.Years[1].Debt, payment*(1-math.Pow(1.01, -12))/.01)
	closeTo(t, f.Years[2].Debt, 0)
	closeTo(t, f.Years[1].Principal+f.Years[2].Principal, 600)
	closeTo(t, f.TotalInterest, 24*payment-600)
}

func TestExportAfterStorageAndTax(t *testing.T) {
	// Produce 3 kWh at noon, consume 1 and store 0.9 in the initially empty battery.
	p := Input{Load: 1, Devices: []Appliance{{"pump", 1, 1000, 12, 1}}}
	ghi := make([]float64, 8760)
	ghi[13] = 3000 / .44
	a := Assumptions{BaseCost: 1000, BatteryLife: 25, InverterLife: 25, ExportPct: 50, ExportTariff: 2, ExportGrowth: 10, ExportTaxPct: 25, PurchaseTaxPct: 10, GrantAmount: 100, LoanPct: 50, LoanYears: 1, Tariff: 1}
	run := func() Forecast {
		f, err := projectCash(context.Background(), p, System{Panels: 1, Battery: 1}, ghi, a)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := run()
	r := f.Years[1]
	excess := 2 - .9/.95
	closeTo(t, r.Surplus, excess)
	closeTo(t, r.Exported, excess/2)
	used := 1 + .9*.95 // Stored energy supplies the following day.
	closeTo(t, r.Savings, used)
	closeTo(t, r.Revenue, excess)
	closeTo(t, r.ExportTax, excess*.25)
	closeTo(t, r.Net, used+excess*.75-500)
	closeTo(t, f.Years[2].Revenue, excess*1.1)
	closeTo(t, f.TotalExported, 25*excess/2)
	closeTo(t, f.TotalTax, 100+.25*f.TotalRevenue)
	closeTo(t, f.NPV, -1000+25*used+.75*f.TotalRevenue)
	closeTo(t, *f.ROI, 100*f.NPV/500)
	closeTo(t, *f.LCOE, 1000./75)
	a.GrantAmount = 2000
	a.PurchaseTaxPct = 0
	f = run()
	closeTo(t, f.Years[0].Grant, 1000)
	if f.Equity != 0 || f.ROI != nil || f.Payback != nil || f.DiscountedPayback != nil || f.MonthlyPayment != 0 {
		t.Fatal("zero-equity metrics")
	}
	a.GrantAmount = 0
	a.LoanPct = 100
	f = run()
	if f.ROI != nil || f.Payback != nil || f.Years[1].Payment == 0 {
		t.Fatal("fully financed system")
	}
}

func TestFinanceBounds(t *testing.T) {
	a := defaultsFinance()
	if !a.valid() {
		t.Fatal("legacy project")
	}
	for _, change := range []func(*Assumptions){
		func(a *Assumptions) { a.LoanPct = 1 },
		func(a *Assumptions) { a.LoanYears = 26 },
		func(a *Assumptions) { a.LoanRate = -1 },
		func(a *Assumptions) { a.PurchaseTaxPct = 101 },
		func(a *Assumptions) { a.ExportTaxPct = -1 },
		func(a *Assumptions) { a.ExportPct = 101 },
		func(a *Assumptions) { a.ExportTariff = -1 },
		func(a *Assumptions) { a.GrantAmount = -1 },
		func(a *Assumptions) { a.GrantPct = 101 },
	} {
		b := a
		change(&b)
		if b.valid() {
			t.Fatal(b)
		}
	}
}
