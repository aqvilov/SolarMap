package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllocation(t *testing.T) {
	options := []Option{{System: System{Cost: 6000}, People: 90}, {System: System{Cost: 5000}, People: 70}, {System: System{Cost: 4900}, People: 70}}
	for _, tc := range []struct{ budget, cost, people int }{{4800, 0, 0}, {5000, 4900, 70}, {10099, 9900, 140}, {20000, 15900, 230}} {
		a := allocate(options, tc.budget)
		if a.Cost != tc.cost || a.People != tc.people {
			t.Fatal(a)
		}
	}
}
func TestImpact(t *testing.T) {
	mux := routes(&Store{dir: t.TempDir()})
	call := func(method, path, data string, status int) Allocation {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(data))
		r.Header.Set("X-Workspace", strings.Repeat("a", 64))
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
		var a Allocation
		if status == 200 && path == "impact" {
			if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}
	call("PUT", "workspace", sample, 200)
	call("POST", "impact", "{}", 400)
	call("POST", "impact", `{"Budget":12000,"Minimum":95}`, 409)
	a := call("POST", "impact", `{"Budget":12000,"Minimum":95,"Revision":1}`, 200)
	if a.People != 50 || a.Cost != 7000 || len(a.Funded) != 1 {
		t.Fatal(a)
	}
	if call("POST", "impact", `{"Budget":12000,"Minimum":100,"Revision":1}`, 200).People != 0 {
		t.Fatal("unreachable floor")
	}
}
