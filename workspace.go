package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	_ "github.com/lib/pq"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

type Project struct {
	Name     string
	People   int
	Selected int
	Params   Input
}
type Workspace struct {
	Revision int64
	Projects []Project
}

func (s Workspace) valid() bool {
	if s.Revision < 0 || len(s.Projects) > 30 || s.Projects == nil {
		return false
	}
	for _, p := range s.Projects {
		if !p.Params.valid() || p.Selected < 0 || p.Selected > 2 || p.People < 1 || p.People > 100000 || strings.TrimSpace(p.Name) == "" || len([]rune(p.Name)) > 80 {
			return false
		}
	}
	return true
}

type Store struct {
	mu  sync.Mutex
	dir string
	db  *sql.DB
}

func openStore(dir, dsn string) (*Store, error) {
	s := &Store{dir: dir}
	if dsn == "" {
		return s, os.MkdirAll(dir, 0700)
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS solar_workspaces (id text PRIMARY KEY, data jsonb NOT NULL)")
	if err != nil {
		db.Close()
		return nil, err
	}
	s.db = db
	return s, nil
}

func (s *Store) load(ctx context.Context, key string) (Workspace, error) {
	var raw []byte
	var err error
	if s.db != nil {
		err = s.db.QueryRowContext(ctx, "SELECT data FROM solar_workspaces WHERE id=$1", key).Scan(&raw)
	} else {
		raw, err = os.ReadFile(filepath.Join(s.dir, key+".json"))
	}
	w := Workspace{Projects: []Project{}}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, sql.ErrNoRows) {
		return w, nil
	}
	if err != nil {
		return w, err
	}
	err = json.Unmarshal(raw, &w)
	return w, err
}

var conflict = errors.New("workspace changed")

func (s *Store) save(ctx context.Context, key string, w Workspace) error {
	rev := w.Revision
	w.Revision++
	raw, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if s.db != nil {
		var result sql.Result
		if rev == 0 {
			result, err = s.db.ExecContext(ctx, "INSERT INTO solar_workspaces VALUES ($1,$2) ON CONFLICT DO NOTHING", key, string(raw))
		} else {
			result, err = s.db.ExecContext(ctx, "UPDATE solar_workspaces SET data=$2 WHERE id=$1 AND (data->>'Revision')::bigint=$3", key, string(raw), rev)
		}
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err == nil && n == 0 {
			return conflict
		}
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.load(ctx, key)
	if err != nil {
		return err
	}
	if rev != current.Revision {
		return conflict
	}
	f, err := os.CreateTemp(s.dir, "workspace-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(s.dir, key+".json"))
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 262144))
	d.DisallowUnknownFields()
	return d.Decode(target) == nil && d.Decode(new(any)) == io.EOF
}

var validKey = regexp.MustCompile("^[a-f0-9]{64}$")

func (s *Store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	key := r.Header.Get("X-Workspace")
	if !validKey.MatchString(key) {
		http.Error(w, "Missing workspace key", 401)
		return
	}
	var data Workspace
	var err error
	switch r.Method {
	case "GET":
		data, err = s.load(r.Context(), key)
	case "PUT":
		if !decode(w, r, &data) || !data.valid() {
			http.Error(w, "Invalid workspace", 400)
			return
		}
		err = s.save(r.Context(), key, data)
		data.Revision++
	default:
		http.Error(w, "Method not allowed", 405)
		return
	}
	if errors.Is(err, conflict) {
		http.Error(w, "Reload before editing", 409)
		return
	}
	if err != nil {
		http.Error(w, "Storage unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}
