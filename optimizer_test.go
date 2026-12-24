package main

import (
	"context"
	"reflect"
	"testing"
)

func TestParallelOptimization(t *testing.T) {
	p := Input{Profile: "farm", Load: 20, Day: 12, Budget: 8000}
	s := make([]float64, 8760)
	for i := range s {
		if i%24 > 8 && i%24 < 17 {
			s[i] = 600
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	a, err := plan(ctx, p, s)
	b, _ := plan(ctx, p, s)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("unstable results")
	}
	for j, r := range a {
		limit := p.Budget * (60 + 20*j) / 100
		for n := 2; n <= 40; n++ {
			for b := 0; b <= 60; b += 5 {
				if 1000+n*300+b*300 <= limit && simulate(p, System{n, b, 0}, s, false).Shortfall < r.Shortfall-1e-7 {
					t.Fatal("suboptimal", j)
				}
			}
		}
	}
	cancel()
	if _, err := plan(ctx, p, s); err != context.Canceled {
		t.Fatal(err)
	}
}
func BenchmarkPlan(b *testing.B) {
	p := Input{Profile: "school", Load: 22, Day: 1, Budget: 12000}
	s := make([]float64, 8760)
	for i := range s {
		s[i] = float64(i%13) * 60
	}
	for i := 0; i < b.N; i++ {
		plan(context.Background(), p, s)
	}
}
