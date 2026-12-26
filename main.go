package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"
)

//go:embed web solar.json
var files embed.FS

func routes(store *Store) http.Handler {
	raw, err := files.ReadFile("solar.json")
	if err != nil {
		panic(err)
	}
	var sites [][]float64
	if err = json.Unmarshal(raw, &sites); err != nil {
		panic(err)
	}
	if len(sites) != 5 {
		panic("missing sites")
	}
	for _, s := range sites {
		if len(s) != 8760 {
			panic("missing hourly data")
		}
	}
	mux := http.NewServeMux()
	weather := climate(sites)
	mux.HandleFunc("POST /api/v1/finance", weather.finance)
	mux.HandleFunc("POST /api/v1/study", weather.study)
	mux.HandleFunc("POST /api/v1/orientation", weather.optimize)
	mux.HandleFunc("POST /api/v1/layout", measureHandler)
	mux.HandleFunc("POST /api/v1/impact", store.impact(weather))
	mux.HandleFunc("POST /api/v1/hourly.csv", exportCSV(weather))
	mux.Handle("GET /api/v1/workspace", store)
	mux.Handle("PUT /api/v1/workspace", store)
	dir, _ := fs.Sub(files, "web")
	mux.Handle("GET /", http.FileServer(http.FS(dir)))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	mux.HandleFunc("POST /api/plan", func(w http.ResponseWriter, r *http.Request) {
		var p Input
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		d.DisallowUnknownFields()
		if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || !p.valid() {
			http.Error(w, "Invalid project parameters", 400)
			return
		}
		ghi := weather.forRequest(w, r, p)
		if ghi == nil {
			return
		}
		result, err := plan(r.Context(), p, ghi)
		if err != nil {
			return
		}
		if p.Footprint != nil {
			layout, _ := p.site().pack(p.Mount)
			w.Header().Set("X-Site-Layout", fmt.Sprintf("%.1f m2 | %d panels fit | %.2f kWp", layout.Area, layout.Count, layout.KWp))
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	})
	return mux
}
func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = ".solarmap"
	}
	store, err := openStore(dir, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	srv := http.Server{Addr: addr, Handler: routes(store), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	log.Print("SolarMap http://", addr)
	log.Fatal(srv.ListenAndServe())
}
