package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/httpapi"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv, _ := newServerWithDB(t)
	return srv
}

func newServerWithDB(t *testing.T) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t)
	if _, err := seed.Load(context.Background(), pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	api := httpapi.New(httpapi.Options{
		DB:             pool,
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		AllowedOrigins: []string{"http://localhost:3000"},
		Version:        "test",
	})
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	return srv, pool
}

func TestRunEndpoints(t *testing.T) {
	srv, pool := newServerWithDB(t)
	runner := calc.NewRunner(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	id, err := runner.Run(context.Background(), calc.Request{Methodology: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	// Anonim foydalanuvchi e'lon qilinmagan siklni ko'rmaydi.
	var list []map[string]any
	get(t, srv, "/api/v1/runs?methodology=1.0", &list)
	if len(list) != 0 {
		t.Fatalf("anonim e'lon qilinmagan siklni ko'rdi: %v", list)
	}
	if r := get(t, srv, "/api/v1/runs/"+strconv.FormatInt(id, 10), nil); r.StatusCode != 404 {
		t.Fatalf("anonim e'lon qilinmagan sikl tafsiloti: %d", r.StatusCode)
	}
	if _, err := pool.Exec(context.Background(),
		`UPDATE calc.run SET status = 'published', published_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	res := get(t, srv, "/api/v1/runs?methodology=1.0", &list)
	if len(list) != 1 || list[0]["status"] != "published" {
		t.Fatalf("runs: %v", list)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("runs Cache-Control: %q", cc)
	}
	var run struct {
		ID     int64            `json:"id"`
		Stages []map[string]any `json:"stages"`
	}
	get(t, srv, "/api/v1/runs/"+strconv.FormatInt(id, 10), &run)
	if run.ID != id || len(run.Stages) != 10 {
		t.Fatalf("run: %+v", run)
	}
	if r := get(t, srv, "/api/v1/runs/999999", nil); r.StatusCode != 404 {
		t.Errorf("mavjud bo'lmagan sikl: %d", r.StatusCode)
	}
}

func get(t *testing.T, srv *httptest.Server, path string, out any) *http.Response {
	t.Helper()
	res, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	return res
}

func TestReferenceEndpoints(t *testing.T) {
	srv := newServer(t)

	var regions []map[string]any
	if res := get(t, srv, "/api/v1/regions", &regions); res.StatusCode != 200 || len(regions) != 14 {
		t.Fatalf("regions: %d, %d ta", res.StatusCode, len(regions))
	}

	var inds []map[string]any
	get(t, srv, "/api/v1/indicators?direction=AS&status=active", &inds)
	if len(inds) == 0 {
		t.Fatal("AS yo'nalishida faol indikator yo'q")
	}
	for _, i := range inds {
		if i["direction"] != "AS" || i["status"] != "active" {
			t.Fatalf("filtr ishlamadi: %v", i)
		}
	}

	var full, base []map[string]any
	get(t, srv, "/api/v1/indicators/UJ-002/observations?region=1703", &full)
	get(t, srv, "/api/v1/indicators/UJ-002/observations?region=1703&scope=baseline", &base)
	if len(full) == 0 || len(base) != 0 {
		t.Errorf("UJ-002/Andijon: to'liq %d (>0 kutilgan), baseline %d (0 kutilgan)", len(full), len(base))
	}

	var geo struct {
		Type     string `json:"type"`
		Features []any  `json:"features"`
	}
	res := get(t, srv, "/api/v1/geo/regions", &geo)
	if geo.Type != "FeatureCollection" || len(geo.Features) != 14 {
		t.Errorf("geojson: %s, %d obyekt", geo.Type, len(geo.Features))
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/geo+json" {
		t.Errorf("geojson content-type: %s", ct)
	}
}

func TestProblemResponses(t *testing.T) {
	srv := newServer(t)
	cases := []struct {
		path   string
		status int
	}{
		{"/api/v1/indicators/XX", 400},
		{"/api/v1/indicators/ZZ-999", 404},
		{"/api/v1/indicators/ZZ-999/observations", 404},
		{"/api/v1/indicators?status=nope", 400},
		{"/api/v1/regions/abc", 400},
		{"/api/v1/regions/9999", 404},
		{"/api/v1/nowhere", 404},
	}
	for _, c := range cases {
		var p httpapi.Problem
		res := get(t, srv, c.path, &p)
		if res.StatusCode != c.status || p.Status != c.status {
			t.Errorf("%s: status %d/%d, kutilgan %d", c.path, res.StatusCode, p.Status, c.status)
		}
		if ct := res.Header.Get("Content-Type"); ct != "application/problem+json" {
			t.Errorf("%s: content-type %s", c.path, ct)
		}
		if p.Type == "" || p.Title == "" {
			t.Errorf("%s: type/title bo'sh", c.path)
		}
	}
}

func TestCORSPreflight(t *testing.T) {
	srv := newServer(t)
	req, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/v1/regions", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Errorf("preflight: %d %q", res.StatusCode, res.Header.Get("Access-Control-Allow-Origin"))
	}

	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/api/v1/regions", nil)
	req.Header.Set("Origin", "https://evil.example")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("ruxsat etilmagan origin uchun CORS sarlavhasi qaytdi")
	}
}
