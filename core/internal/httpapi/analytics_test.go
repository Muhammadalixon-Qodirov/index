package httpapi_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
)

// analysed e'lon qilingan sikl va unga bog'langan kichik tahlil yaratadi.
func analysed(t *testing.T) (*env, int64) {
	t.Helper()
	e := newEnv(t)
	ctx := context.Background()
	id, err := e.runner.Run(ctx, calc.Request{Methodology: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	region := 1703
	if _, err := e.auth.CreateUser(ctx, auth.NewUser{Login: "hudud", FullName: "Hudud", Role: auth.Regional,
		Region: &region, Password: testPassword}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, fmt.Sprintf(`
		UPDATE calc.run SET status = 'published', published_at = now() WHERE id = %d;
		INSERT INTO ml.job (run_id, version, data_hash, started_at) VALUES
			(%[1]d, '1.0.0', repeat('a', 64), now()), (NULL, '1.0.0', repeat('b', 64), now());
		INSERT INTO ml.forecast VALUES (1, 'HITHI', 1703, 2025, 1, 50, 48, 52, 46, 54, 'drift'), (1, 'ITI', NULL, 2025, 1, 70, 68, 72, 66, 74, 'naive');
		INSERT INTO ml.backtest VALUES (1, 'HITHI', 'drift', 1, 'test', 56, 1.2, 1.5, 0.08, 0.9, 0.96, true);
		INSERT INTO ml.sensitivity VALUES (1, 'arithmetic', 0.99, 0.95, 1, '{"regions": []}');
		INSERT INTO ml.cluster_profile VALUES (1, 1703, 'K2', '{"borderline": false}');
		INSERT INTO ml.anomaly VALUES (1, 'TI-001', NULL, 2020, 'break', 10, 1, 0.5, 2, 12), (1, 'TI-001', 1703, 2021, 'spike', 10, 1, 0.5, 2, 9);
		INSERT INTO ml.risk_zone VALUES (1, 1703, 'TI', 'high', 20, -1, 0.4, '["low", "falling", "dispersed"]', '[{"indicator": "TI-001"}]');
		INSERT INTO ml.district_peer VALUES (2, 1703202, 1703203, 1, 0.3);
		INSERT INTO ml.district_gap VALUES (2, 1703202, 'DOCTORS', 2025, 10, 20, 0.5, 0, 180, 'behind'), (2, 1703203, 'DOCTORS', 2025, 20, 20, 1, 0.5, NULL, 'typical')`, id)); err != nil {
		t.Fatal(err)
	}
	return e, id
}

func TestAnalyticsAccess(t *testing.T) {
	e, _ := analysed(t)
	anon, researcher, regional, operator := e.client(t), e.client(t), e.client(t), e.client(t)
	researcher.login("tadqiqotchi")
	regional.login("hudud")
	operator.login("operator")
	for path, want := range map[string][4]int{ // anonim, tadqiqotchi, hududiy, operator
		"/api/v1/analytics/sensitivity":         {200, 200, 200, 200},
		"/api/v1/analytics/clusters":            {200, 200, 200, 200},
		"/api/v1/analytics/forecast":            {401, 403, 200, 200},
		"/api/v1/analytics/risk-zones":          {401, 403, 200, 200},
		"/api/v1/analytics/anomalies":           {401, 403, 403, 200},
		"/api/v1/districts/gaps?metric=DOCTORS": {401, 403, 200, 200},
		"/api/v1/districts/1703202/gaps":        {401, 403, 200, 200},
		"/api/v1/districts/1703202":             {200, 200, 200, 200},
	} {
		for i, c := range []*client{anon, researcher, regional, operator} {
			res := c.do("GET", path, nil, nil)
			if res.StatusCode != want[i] {
				t.Errorf("%s [%d]: %d, kutilgan %d", path, i, res.StatusCode, want[i])
			}
			if cc := res.Header.Get("Cache-Control"); want[0] == 401 && res.StatusCode == 200 && cc != "private, no-store" {
				t.Errorf("%s yopiq javob keshlanadi: %q", path, cc)
			}
		}
	}
	if res := anon.do("POST", "/api/v1/scenario", map[string]any{}, nil); res.StatusCode != 401 {
		t.Errorf("anonim ssenariy: %d", res.StatusCode)
	}
}

func TestAnalyticsResponses(t *testing.T) {
	e, _ := analysed(t)
	c := e.client(t)
	c.login("operator")

	var fc struct {
		Note string
		Data struct {
			Series  []struct{ Points []map[string]any }
			Quality []map[string]any
		}
	}
	c.do("GET", "/api/v1/analytics/forecast?target=HITHI&region=1703", nil, &fc)
	if len(fc.Data.Series) != 1 || len(fc.Data.Quality) != 1 || !strings.Contains(fc.Note, "rasmiy statistika emas") {
		t.Errorf("prognoz: %+v", fc)
	}
	var risk struct {
		Note string
		Data []map[string]any
	}
	c.do("GET", "/api/v1/analytics/risk-zones", nil, &risk)
	if len(risk.Data) != 1 || risk.Data[0]["leading_instrument"] == nil || risk.Data[0]["evidence"] == nil ||
		!strings.Contains(risk.Note, "siyosiy qarorni almashtirmaydi") {
		t.Errorf("xavf zonalari: %+v", risk)
	}
	var an struct {
		Data struct {
			Total int
			Items []map[string]any
		}
	}
	c.do("GET", "/api/v1/analytics/anomalies?kind=break", nil, &an)
	if an.Data.Total != 1 || an.Data.Items[0]["soato"] != nil {
		t.Errorf("anomaliyalar: %+v", an)
	}
	var gaps struct{ Data []map[string]any }
	c.do("GET", "/api/v1/districts/gaps?metric=DOCTORS&region=1703", nil, &gaps)
	if len(gaps.Data) != 2 || gaps.Data[0]["shortage"] != 180.0 || gaps.Data[0]["reliable"] != true {
		t.Errorf("yetishmovchilik: %+v", gaps)
	}
	var list, pair []map[string]any
	c.do("GET", "/api/v1/districts?region=1726", nil, &list)
	c.do("GET", "/api/v1/districts/compare?codes=1703203,1703202", nil, &pair)
	if len(list) != 12 || len(pair) != 2 || pair[0]["code"] != 1703203.0 || pair[0]["metrics"] == nil {
		t.Errorf("tumanlar: %d ta, solishtiruv %d ta", len(list), len(pair))
	}
	var vals struct {
		Year   int
		Values []map[string]any
	}
	c.do("GET", "/api/v1/districts/values?metric=DOCTORS&region=1726", nil, &vals)
	if vals.Year != 2025 || len(vals.Values) != 12 {
		t.Errorf("tuman qiymatlari: %d-yil, %d ta", vals.Year, len(vals.Values))
	}
	// Tahlil qilinmagan sikl uchun bo'sh natija emas, tushunarli xato.
	id, err := e.runner.Run(context.Background(), calc.Request{Methodology: "1.1"})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{
		fmt.Sprintf("/api/v1/analytics/forecast?run=%d", id): 404,
		"/api/v1/analytics/forecast?target=x":                400,
		"/api/v1/analytics/risk-zones?level=x":               400,
		"/api/v1/districts/gaps":                             400,
		"/api/v1/districts/gaps?metric=DOCTORS&status=x":     400,
		"/api/v1/districts/compare?codes=1703202":            400,
		"/api/v1/districts/compare?codes=1703202,1":          404,
		"/api/v1/districts/values":                           400,
		"/api/v1/districts/values?metric=NOPE":               404,
		"/api/v1/districts/abc":                              400,
		"/api/v1/districts/1":                                404,
		"/api/v1/districts/1/gaps":                           404,
	} {
		if res := c.do("GET", path, nil, nil); res.StatusCode != want {
			t.Errorf("%s: %d, kutilgan %d", path, res.StatusCode, want)
		}
	}
}

func TestScenarioEndpoint(t *testing.T) {
	e, _ := analysed(t)
	c := e.client(t)
	c.login("hudud") // faqat e'lon qilingan siklni ko'radigan rol
	req := map[string]any{"indicators": []any{map[string]any{"indicator": "AS-029", "region": 1724, "percent": 50}}}
	var out struct {
		Official bool
		Label    string
		Regions  []struct {
			SOATO          int
			Base, Scenario struct {
				HITHI float64
				Mix   map[string]float64
			}
		}
	}
	res := c.do("POST", "/api/v1/scenario", req, &out)
	if res.StatusCode != 200 || out.Official || !strings.Contains(out.Label, "RASMIY NATIJA EMAS") || len(out.Regions) != 14 ||
		res.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("ssenariy: %d %+v", res.StatusCode, out)
	}
	for _, x := range out.Regions {
		if changed := x.Scenario.HITHI != x.Base.HITHI; changed != (x.SOATO == 1724) {
			t.Errorf("%d: asos %v, ssenariy %v", x.SOATO, x.Base.HITHI, x.Scenario.HITHI)
		}
		if sum := x.Base.Mix["D"] + x.Base.Mix["B"] + x.Base.Mix["N"] + x.Base.Mix["I"]; sum < 0.999999 || sum > 1.000001 {
			t.Errorf("%d: aralashma yig'indisi %v", x.SOATO, sum)
		}
	}

	raw := func(format string) []byte {
		body := strings.NewReader(`{"trend_threshold": 0.5}`)
		r, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/scenario?format="+format, body)
		r.Header.Set("Content-Type", "application/json")
		resp, err := c.http.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if !strings.Contains(resp.Header.Get("Content-Disposition"), "rasmiy-emas") {
			t.Errorf("%s fayl nomi: %s", format, resp.Header.Get("Content-Disposition"))
		}
		b, _ := io.ReadAll(resp.Body)
		return b
	}
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw("csv"), []byte("\xEF\xBB\xBF")))).ReadAll()
	if err != nil || len(rows) != 15 {
		t.Fatalf("csv: %d qator, %v", len(rows), err)
	}
	for _, row := range rows[1:] {
		if !strings.Contains(row[0], "RASMIY NATIJA EMAS") {
			t.Errorf("belgisiz qator: %v", row)
		}
	}
	x := raw("xlsx")
	if _, err := zip.NewReader(bytes.NewReader(x), int64(len(x))); err != nil {
		t.Errorf("xlsx: %v", err)
	}
	for _, bad := range []string{`{"indicators": [{"indicator": "ZZ-001", "percent": 5}]}`, `{"base": {"TI": [1, 1, 0, 0]}}`} {
		r, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/scenario", strings.NewReader(bad))
		r.Header.Set("Content-Type", "application/json")
		resp, err := c.http.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 422 {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
}
