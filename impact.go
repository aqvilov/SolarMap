package main

import (
	"encoding/json"
	"net/http"
)

type Option struct {
	System
	Index, People, Tier int
	Coverage            float64
}
type Allocation struct {
	Cost, People int
	Funded       []Option
}

// Each project contributes at most one option. Among systems meeting the
// coverage floor, a more expensive option cannot increase the site's reach.
func allocate(options []Option, budget int) Allocation {
	type state struct {
		people, cost int
		mask         uint32
	}
	// Every catalog price is a multiple of $100.
	dp := make([]state, budget/100+1)
	for i, o := range options {
		for j := len(dp) - 1; j >= o.Cost/100; j-- {
			next := dp[j-o.Cost/100]
			next.people += o.People
			next.cost += o.Cost
			next.mask |= 1 << i
			if next.people > dp[j].people || next.people == dp[j].people && next.cost < dp[j].cost {
				dp[j] = next
			}
		}
	}
	best := dp[len(dp)-1]
	result := Allocation{best.cost, best.people, []Option{}}
	for i, o := range options {
		if best.mask&(1<<i) != 0 {
			result.Funded = append(result.Funded, o)
		}
	}
	return result
}

func (s *Store) impact(weather *Climate) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Budget, Minimum int
			Revision        int64
		}
		key := r.Header.Get("X-Workspace")
		if !validKey.MatchString(key) {
			http.Error(w, "Missing workspace key", 401)
			return
		}
		if !decode(w, r, &req) || req.Budget < 1 || req.Budget > 900000 || req.Minimum < 1 || req.Minimum > 100 {
			http.Error(w, "Invalid budget or coverage", 400)
			return
		}
		data, err := s.load(r.Context(), key)
		if err != nil {
			http.Error(w, "Storage unavailable", 500)
			return
		}
		if data.Revision != req.Revision {
			http.Error(w, "Reload workspace", 409)
			return
		}
		var options []Option
		for i, p := range data.Projects {
			ghi := weather.forRequest(w, r, p.Params)
			if ghi == nil {
				return
			}
			systems, err := plan(r.Context(), p.Params, ghi)
			if err != nil {
				return
			}
			for tier, system := range systems {
				if system.Coverage >= float64(req.Minimum) {
					options = append(options, Option{system.System, i, p.People, tier, system.Coverage})
					break
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(allocate(options, req.Budget))
	}
}
