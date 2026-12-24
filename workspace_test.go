package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const sample = `{"Revision":0,"Projects":[{"Name":"School","People":50,"Selected":1,"Params":{"City":0,"Load":22,"Budget":12000,"Profile":"school","Day":1}}]}`

func TestWorkspace(t *testing.T) { checkStore(t, "") }
func TestPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL")
	}
	checkStore(t, dsn)
}
func checkStore(t *testing.T, dsn string) {
	dir := t.TempDir()
	s, err := openStore(dir, dsn)
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("%064x", time.Now().UnixNano())
	if s.db != nil {
		defer s.db.Close()
		defer s.db.Exec("delete from solar_workspaces where id=$1", key)
	}
	request := func(method, body, id string) int {
		r := httptest.NewRequest(method, "/", strings.NewReader(body))
		r.Header.Set("X-Workspace", id)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	if request("GET", "", "../") != 401 || request("GET", "", key) != 200 || request("PUT", "{}", key) != 400 || request("POST", "", key) != 405 {
		t.Fatal("validation")
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- request("PUT", sample, key) }()
	}
	wg.Wait()
	a, b := <-codes, <-codes
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatal(a, b)
	}
	reopened, err := openStore(dir, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.db != nil {
		defer reopened.db.Close()
	}
	data, err := reopened.load(context.Background(), key)
	if err != nil || data.Revision != 1 || len(data.Projects) != 1 {
		t.Fatal(data, err)
	}
	if request("PUT", `{"Revision":1,"Projects":[]}`, key) != 200 {
		t.Fatal("delete")
	}
}
