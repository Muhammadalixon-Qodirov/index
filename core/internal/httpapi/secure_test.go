package httpapi_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/httpapi"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/ingest"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/legal"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

const testPassword = "Sinov-Parol-2026!"

type env struct {
	srv    *httptest.Server
	pool   *pgxpool.Pool
	auth   *auth.Service
	runner *calc.Runner
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	if _, err := seed.Load(ctx, pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	signer, err := sign.NewMock(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{pool: pool, auth: auth.NewService(pool, time.Hour), runner: calc.NewRunner(pool, log)}
	api := httpapi.New(httpapi.Options{
		DB: pool, Logger: log, AllowedOrigins: []string{"http://localhost:3000"}, Version: "test",
		Auth: e.auth, Signer: signer, Runner: e.runner,
		Ingest: ingest.NewService(pool, log, ingest.NewSIAT("http://127.0.0.1:1")),
		Legal:  legal.NewService(pool, log, legal.NewClient("http://127.0.0.1:1", 0), signer, nil), SessionTTL: time.Hour, Background: ctx,
	})
	e.srv = httptest.NewServer(api.Handler())
	t.Cleanup(e.srv.Close)
	for _, u := range []auth.NewUser{
		{Login: "admin", FullName: "Admin", Role: auth.Admin},
		{Login: "metodolog", FullName: "Metodolog", Role: auth.Methodologist},
		{Login: "operator", FullName: "Operator", Role: auth.Operator},
		{Login: "tadqiqotchi", FullName: "Tadqiqotchi", Role: auth.Researcher},
	} {
		u.Password = testPassword
		if _, err := e.auth.CreateUser(ctx, u, nil, ""); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// client — cookie saqlaydigan mijoz (brauzer kabi).
type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func (e *env) client(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: e.srv.URL, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, out any) *http.Response {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, raw)
		}
	}
	return res
}

func (c *client) login(login string) {
	c.t.Helper()
	if res := c.do("POST", "/api/v1/auth/login", map[string]string{"login": login, "password": testPassword}, nil); res.StatusCode != 200 {
		c.t.Fatalf("%s kira olmadi: %d", login, res.StatusCode)
	}
}

func TestLoginLockoutAndSession(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	for i := 1; i <= auth.MaxFailedAttempts; i++ {
		res := c.do("POST", "/api/v1/auth/login", map[string]string{"login": "tadqiqotchi", "password": "noto'g'ri-parol-1A"}, nil)
		want := http.StatusUnauthorized
		if i == auth.MaxFailedAttempts {
			want = http.StatusLocked
		}
		if res.StatusCode != want {
			t.Fatalf("%d-urinish: %d, kutilgan %d", i, res.StatusCode, want)
		}
	}
	// Bloklangan hisob to'g'ri parol bilan ham kira olmaydi.
	if res := c.do("POST", "/api/v1/auth/login", map[string]string{"login": "tadqiqotchi", "password": testPassword}, nil); res.StatusCode != http.StatusLocked {
		t.Fatalf("bloklangan hisob: %d", res.StatusCode)
	}

	admin := e.client(t)
	admin.login("admin")
	var users []map[string]any
	admin.do("GET", "/api/v1/admin/users", nil, &users)
	var id float64
	for _, u := range users {
		if u["login"] == "tadqiqotchi" {
			id = u["id"].(float64)
			if u["locked"] != true {
				t.Error("ro'yxatda bloklangan deb ko'rsatilmadi")
			}
		}
	}
	if res := admin.do("PATCH", "/api/v1/admin/users/"+strconv.Itoa(int(id)), map[string]bool{"unlock": true}, nil); res.StatusCode != 204 {
		t.Fatalf("blokdan chiqarish: %d", res.StatusCode)
	}

	c.login("tadqiqotchi")
	var me map[string]any
	if res := c.do("GET", "/api/v1/auth/me", nil, &me); res.StatusCode != 200 || me["role"] != "researcher" {
		t.Fatalf("me: %d %v", res.StatusCode, me)
	}
	c.do("POST", "/api/v1/auth/logout", nil, nil)
	if res := c.do("GET", "/api/v1/auth/me", nil, nil); res.StatusCode != 401 {
		t.Fatalf("chiqishdan keyin me: %d", res.StatusCode)
	}

	// Kuchsiz parol bilan foydalanuvchi yaratib bo'lmaydi.
	res := admin.do("POST", "/api/v1/admin/users", map[string]any{"login": "zaif", "full_name": "Z", "role": "researcher", "password": "qisqa"}, nil)
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("kuchsiz parol: %d", res.StatusCode)
	}
}

func TestRoleBasedAccess(t *testing.T) {
	e := newEnv(t)
	anon := e.client(t)
	researcher, operator, admin := e.client(t), e.client(t), e.client(t)
	researcher.login("tadqiqotchi")
	operator.login("operator")
	admin.login("admin")

	cases := []struct {
		c      *client
		method string
		path   string
		body   any
		want   int
	}{
		{anon, "POST", "/api/v1/runs", map[string]string{}, 401},
		{researcher, "POST", "/api/v1/runs", map[string]string{}, 403},
		{operator, "POST", "/api/v1/runs/1/publish", map[string]string{"password": testPassword}, 403},
		{admin, "POST", "/api/v1/runs/1/publish", map[string]string{"password": testPassword}, 403}, // vakolatlar ajratilgan
		{operator, "GET", "/api/v1/admin/users", nil, 403},
		{anon, "GET", "/api/v1/admin/audit", nil, 401},
		{researcher, "GET", "/api/v1/admin/audit", nil, 403},
		{operator, "POST", "/api/v1/runs", map[string]string{"methodology": "1.0"}, 202},
	}
	for _, c := range cases {
		if res := c.c.do(c.method, c.path, c.body, nil); res.StatusCode != c.want {
			t.Errorf("%s %s: %d, kutilgan %d", c.method, c.path, res.StatusCode, c.want)
		}
	}
}

func TestCSRFProtection(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	c.login("operator")

	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/runs", strings.NewReader("methodology=1.0"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, _ := c.http.Do(req)
	res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("forma bilan so'rov: %d", res.StatusCode)
	}

	req, _ = http.NewRequest("POST", e.srv.URL+"/api/v1/runs", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	res, _ = c.http.Do(req)
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("begona Origin: %d", res.StatusCode)
	}
}

func waitRun(t *testing.T, c *client, id float64) {
	t.Helper()
	for i := 0; i < 100; i++ {
		var run map[string]any
		c.do("GET", "/api/v1/runs/"+strconv.Itoa(int(id)), nil, &run)
		switch run["status"] {
		case "succeeded":
			return
		case "failed":
			t.Fatalf("sikl muvaffaqiyatsiz: %v", run["error"])
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("sikl tugamadi")
}

func TestPublishFlowResultsAndExports(t *testing.T) {
	e := newEnv(t)
	anon, meth := e.client(t), e.client(t)
	meth.login("metodolog")

	var created map[string]any
	if res := meth.do("POST", "/api/v1/runs", map[string]string{"methodology": "1.0"}, &created); res.StatusCode != 202 {
		t.Fatalf("sikl yaratish: %d", res.StatusCode)
	}
	id := created["id"].(float64)
	waitRun(t, meth, id)
	path := "/api/v1/runs/" + strconv.Itoa(int(id))

	// E'londan oldin: ochiq qismda natija yo'q, ichki rol norasmiy natijani ko'radi.
	var p map[string]any
	if res := anon.do("GET", "/api/v1/results/overview", nil, &p); res.StatusCode != 404 || p["type"] != "/problems/results-not-published" {
		t.Fatalf("e'londan oldin ochiq natija: %d %v", res.StatusCode, p["type"])
	}
	var internal struct {
		Run  struct{ Official bool } `json:"run"`
		Data map[string]any          `json:"data"`
	}
	if res := meth.do("GET", "/api/v1/results/overview", nil, &internal); res.StatusCode != 200 || internal.Run.Official {
		t.Fatalf("ichki ko'rinish: %d official=%v", res.StatusCode, internal.Run.Official)
	}
	var runs []any
	anon.do("GET", "/api/v1/runs", nil, &runs)
	if len(runs) != 0 {
		t.Errorf("anonim e'lon qilinmagan sikllarni ko'rmoqda: %d", len(runs))
	}

	if res := meth.do("POST", path+"/publish", map[string]string{"password": "noto'g'ri"}, nil); res.StatusCode != 422 {
		t.Fatalf("noto'g'ri imzo paroli: %d", res.StatusCode)
	}
	if res := meth.do("POST", path+"/publish", map[string]string{"password": testPassword}, nil); res.StatusCode != 200 {
		t.Fatalf("e'lon: %d", res.StatusCode)
	}
	if res := meth.do("POST", path+"/publish", map[string]string{"password": testPassword}, nil); res.StatusCode != 409 {
		t.Errorf("qayta e'lon: %d", res.StatusCode)
	}

	var overview struct {
		Run  struct{ Official bool } `json:"run"`
		Data struct {
			Year    int                     `json:"year"`
			ITI     struct{ Value float64 } `json:"iti"`
			Regions []map[string]any        `json:"regions"`
		} `json:"data"`
	}
	if res := anon.do("GET", "/api/v1/results/overview", nil, &overview); res.StatusCode != 200 {
		t.Fatalf("overview: %d", res.StatusCode)
	}
	if !overview.Run.Official || overview.Data.Year != 2024 || len(overview.Data.Regions) != 14 {
		t.Fatalf("overview: %+v", overview)
	}
	if v := overview.Data.ITI.Value; v < 69.7 || v > 69.9 {
		t.Errorf("ITI 2024 = %v", v)
	}
	if overview.Data.Regions[0]["soato"].(float64) != 1726 {
		t.Errorf("1-o'rin Toshkent shahri bo'lishi kerak: %v", overview.Data.Regions[0])
	}

	var sig map[string]any
	if res := anon.do("GET", path+"/signature", nil, &sig); res.StatusCode != 200 || sig["valid"] != true || sig["provider"] != "eimzo-mock" {
		t.Errorf("imzo: %d %v", res.StatusCode, sig)
	}

	for _, ep := range []string{"/api/v1/results/hithi", "/api/v1/results/directions?year=2015", "/api/v1/results/regions/1733",
		"/api/v1/results/iti", "/api/v1/results/convergence", "/api/v1/results/strategy?region=1724",
		"/api/v1/results/indicators/TI-002"} {
		var out struct {
			Data any `json:"data"`
		}
		if res := anon.do("GET", ep, nil, &out); res.StatusCode != 200 || out.Data == nil {
			t.Errorf("%s: %d data=%v", ep, res.StatusCode, out.Data != nil)
		}
	}
	if res := anon.do("GET", "/api/v1/results/overview?year=1999", nil, nil); res.StatusCode != 400 {
		t.Errorf("davrdan tashqari yil: %d", res.StatusCode)
	}

	var geo struct {
		Features []struct {
			Properties map[string]any `json:"properties"`
		} `json:"features"`
	}
	anon.do("GET", "/api/v1/geo/hithi?year=2024", nil, &geo)
	if len(geo.Features) != 14 || geo.Features[0].Properties["hithi"] == nil {
		t.Errorf("geo/hithi: %d obyekt", len(geo.Features))
	}

	// Eksport: CSV (BOM + sarlavha), JSON, XLSX (ZIP).
	res, _ := http.Get(e.srv.URL + "/api/v1/export/hithi?format=csv&year=2024")
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	recs, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte("\xEF\xBB\xBF")))).ReadAll()
	if err != nil || len(recs) != 15 || recs[0][0] != "soato" || res.Header.Get("X-License") == "" {
		t.Errorf("CSV: %v, %d qator, %v", err, len(recs), recs[:1])
	}
	var js struct {
		Rows []map[string]any `json:"rows"`
	}
	anon.do("GET", "/api/v1/export/strategy?format=json", nil, &js)
	if len(js.Rows) != 14*12 {
		t.Errorf("strategy JSON: %d qator", len(js.Rows))
	}
	res, _ = http.Get(e.srv.URL + "/api/v1/export/iti?format=xlsx")
	body, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if _, err := zip.NewReader(bytes.NewReader(body), int64(len(body))); err != nil {
		t.Errorf("XLSX ZIP emas: %v", err)
	}
	if res := anon.do("GET", "/api/v1/export/nomalum", nil, nil); res.StatusCode != 404 {
		t.Errorf("noma'lum to'plam: %d", res.StatusCode)
	}
}

func TestAuditChainDetectsTampering(t *testing.T) {
	e := newEnv(t)
	admin := e.client(t)
	admin.login("admin")
	admin.do("POST", "/api/v1/auth/login", map[string]string{"login": "operator", "password": "xato"}, nil)

	var v struct {
		Checked int  `json:"checked"`
		Valid   bool `json:"valid"`
	}
	admin.do("GET", "/api/v1/admin/audit/verify", nil, &v)
	if !v.Valid || v.Checked < 5 {
		t.Fatalf("zanjir: %+v", v)
	}

	// Triggerni chetlab o'tib (superuser) yozuvni o'zgartiramiz — zanjir buni aniqlashi kerak.
	ctx := context.Background()
	for _, q := range []string{
		`ALTER TABLE audit.event DISABLE TRIGGER event_immutable`,
		`UPDATE audit.event SET details = '{"soxta": true}' WHERE id = 2`,
		`ALTER TABLE audit.event ENABLE TRIGGER event_immutable`,
	} {
		if _, err := e.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var broken struct {
		Valid    bool   `json:"valid"`
		BrokenAt *int64 `json:"broken_at"`
	}
	admin.do("GET", "/api/v1/admin/audit/verify", nil, &broken)
	if broken.Valid || broken.BrokenAt == nil || *broken.BrokenAt != 2 {
		t.Fatalf("o'zgartirish aniqlanmadi: %+v", broken)
	}
}

func TestAPIKeys(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	c.login("tadqiqotchi")
	var k struct {
		ID  float64 `json:"id"`
		Key string  `json:"key"`
	}
	if res := c.do("POST", "/api/v1/me/api-keys", map[string]string{"name": "notebook"}, &k); res.StatusCode != 201 || !strings.HasPrefix(k.Key, "ixk_") {
		t.Fatalf("kalit: %d %q", res.StatusCode, k.Key)
	}
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/v1/auth/me", nil)
	req.Header.Set("X-API-Key", k.Key)
	res, _ := http.DefaultClient.Do(req)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("kalit bilan me: %d", res.StatusCode)
	}
	c.do("DELETE", "/api/v1/me/api-keys/"+strconv.Itoa(int(k.ID)), nil, nil)
	res, _ = http.DefaultClient.Do(req)
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatalf("bekor qilingan kalit: %d", res.StatusCode)
	}
}

func TestAgencyUserNeedsOrg(t *testing.T) {
	e := newEnv(t)
	admin := e.client(t)
	admin.login("admin")
	user := map[string]any{"login": "idora", "full_name": "Idora", "role": "agency", "password": testPassword}
	if res := admin.do("POST", "/api/v1/admin/users", user, nil); res.StatusCode != 422 {
		t.Fatalf("tashkilotsiz idoraviy foydalanuvchi: %d", res.StatusCode)
	}
	var org struct{ ID int64 }
	body := map[string]any{"name": "Sinov idorasi", "kind": "agency"}
	if res := admin.do("POST", "/api/v1/admin/orgs", body, &org); res.StatusCode != 201 || org.ID == 0 {
		t.Fatalf("tashkilot yaratish: %d %+v", res.StatusCode, org)
	}
	if res := admin.do("POST", "/api/v1/admin/orgs", body, nil); res.StatusCode != 409 {
		t.Errorf("takroriy tashkilot: %d", res.StatusCode)
	}
	if res := admin.do("POST", "/api/v1/admin/orgs", map[string]any{"name": "X", "kind": "bank"}, nil); res.StatusCode != 422 {
		t.Errorf("noma'lum tur: %d", res.StatusCode)
	}
	user["org_id"] = org.ID
	if res := admin.do("POST", "/api/v1/admin/users", user, nil); res.StatusCode != 201 {
		t.Fatalf("idoraviy foydalanuvchi: %d", res.StatusCode)
	}
	var orgs []map[string]any
	admin.do("GET", "/api/v1/admin/orgs", nil, &orgs)
	if len(orgs) != 1 || orgs[0]["users"] != float64(1) {
		t.Errorf("tashkilotlar: %v", orgs)
	}
	agency := e.client(t)
	agency.login("idora")
	if res := agency.do("GET", "/api/v1/admin/orgs", nil, nil); res.StatusCode != 403 {
		t.Errorf("idora ma'muriy qismga kirdi: %d", res.StatusCode)
	}
}

func TestQualityEndpoints(t *testing.T) {
	e := newEnv(t)
	anon, op, met := e.client(t), e.client(t), e.client(t)
	op.login("operator")
	met.login("metodolog")

	if res := anon.do("GET", "/api/v1/quality/summary", nil, nil); res.StatusCode != 401 {
		t.Errorf("anonim sifat paneli: %d", res.StatusCode)
	}
	if res := met.do("POST", "/api/v1/quality/scan", map[string]any{}, nil); res.StatusCode != 403 {
		t.Errorf("metodolog skanerladi: %d", res.StatusCode)
	}
	var rules []map[string]any
	anon.do("GET", "/api/v1/quality/rules", nil, &rules)
	if len(rules) < 12 {
		t.Errorf("TT kamida 12 qoida talab qiladi: %d", len(rules))
	}
	if res := op.do("POST", "/api/v1/quality/scan", map[string]any{}, nil); res.StatusCode != 200 {
		t.Fatalf("skanerlash: %d", res.StatusCode)
	}

	var form struct{ Rows []struct{ Region int } }
	op.do("GET", "/api/v1/ingest/manual/TI-001/2025", nil, &form)
	if len(form.Rows) != 14 {
		t.Fatalf("jadval: %d hudud", len(form.Rows))
	}
	values := []map[string]any{}
	for _, r := range form.Rows {
		values = append(values, map[string]any{"region": r.Region, "value": -1})
	}
	body := map[string]any{"indicator": "TI-001", "year": 2025, "source": "mehnat", "values": values,
		"document": map[string]any{"title": "Xat", "number": "1", "date": "2026-01-01"}}
	if res := op.do("POST", "/api/v1/ingest/manual", body, nil); res.StatusCode != 422 {
		t.Errorf("manfiy jadval: %d", res.StatusCode)
	}
	body["quarantine"] = true
	if res := op.do("POST", "/api/v1/ingest/manual", body, nil); res.StatusCode != 201 {
		t.Fatalf("karantin: %d", res.StatusCode)
	}
	var sum struct {
		Blocked    bool
		Open       map[string]int
		Directions []any
	}
	met.do("GET", "/api/v1/quality/summary", nil, &sum)
	if !sum.Blocked || sum.Open["critical"] != 14 || len(sum.Directions) != 12 {
		t.Errorf("panel: %+v", sum)
	}
	var issues struct {
		Total int
		Items []struct{ ID int64 }
	}
	met.do("GET", "/api/v1/quality/issues?severity=critical&limit=5", nil, &issues)
	if issues.Total != 14 || len(issues.Items) != 5 {
		t.Fatalf("muammolar: %d/%d", len(issues.Items), issues.Total)
	}
	path := "/api/v1/quality/issues/" + strconv.FormatInt(issues.Items[0].ID, 10) + "/resolve"
	act := map[string]any{"action": "reject", "comment": "noto'g'ri kiritilgan"}
	if res := met.do("POST", path, act, nil); res.StatusCode != 403 {
		t.Errorf("metodolog yopdi: %d", res.StatusCode)
	}
	if res := op.do("POST", path, act, nil); res.StatusCode != 204 {
		t.Errorf("operator yopishi: %d", res.StatusCode)
	}
	if res := op.do("POST", path, act, nil); res.StatusCode != 409 {
		t.Errorf("ikkinchi marta yopish: %d", res.StatusCode)
	}
	var log, bindings []map[string]any
	met.do("GET", "/api/v1/ingest?indicator=TI-001", nil, &log)
	met.do("GET", "/api/v1/ingest/siat/bindings", nil, &bindings)
	if len(log) != 1 || log[0]["user"] != "Operator" || len(bindings) != 186 {
		t.Errorf("jurnal %v, bog'lanishlar %d", log, len(bindings))
	}
}
