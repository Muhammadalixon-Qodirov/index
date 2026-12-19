package httpapi_test

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"testing"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

func TestGoalpostNeedsTwoPeople(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.auth.CreateUser(ctx, auth.NewUser{Login: "metodolog2", FullName: "Ikkinchi metodolog",
		Role: auth.Methodologist, Password: testPassword}, nil, ""); err != nil {
		t.Fatal(err)
	}
	first, second, operator := e.client(t), e.client(t), e.client(t)
	first.login("metodolog")
	second.login("metodolog2")
	operator.login("operator")

	want := func(res *http.Response, code int, what string) {
		t.Helper()
		if res.StatusCode != code {
			t.Fatalf("%s: %d, kutilgan %d", what, res.StatusCode, code)
		}
	}
	current := func() (p5, p95 float64) {
		t.Helper()
		if err := e.pool.QueryRow(ctx, `SELECT p5, p95 FROM cfg.goalpost
			WHERE methodology = '1.0' AND indicator = 'TI-001' AND status = 'approved'`).Scan(&p5, &p95); err != nil {
			t.Fatal(err)
		}
		return
	}
	proposal := map[string]any{"methodology": "1.0", "indicator": "TI-001", "p5": 10, "p95": 20, "rationale": "Yangi manba bo'yicha qayta hisob"}
	with := func(key string, v any) map[string]any {
		m := map[string]any{}
		for k, x := range proposal {
			m[k] = x
		}
		m[key] = v
		return m
	}
	want(operator.do("POST", "/api/v1/goalposts", proposal, nil), http.StatusForbidden, "operator taklif qila olmaydi")
	want(first.do("POST", "/api/v1/goalposts", with("p95", 5), nil), http.StatusUnprocessableEntity, "P95 < P5")
	want(first.do("POST", "/api/v1/goalposts", with("rationale", "qisqa"), nil), http.StatusUnprocessableEntity, "asossiz")
	want(first.do("POST", "/api/v1/goalposts", with("methodology", "1.1"), nil), http.StatusUnprocessableEntity, "panel metodologiyasi")

	old, _ := current()
	var made struct{ ID int64 }
	want(first.do("POST", "/api/v1/goalposts", proposal, &made), http.StatusCreated, "taklif")
	want(second.do("POST", "/api/v1/goalposts", proposal, nil), http.StatusConflict, "ikkinchi ochiq taklif")
	if p5, _ := current(); p5 != old {
		t.Fatal("taklif tasdiqlanmasdan amaldagi qiymatni o'zgartirdi")
	}

	path := fmt.Sprintf("/api/v1/goalposts/%d/", made.ID)
	want(first.do("POST", path+"approve", nil, nil), http.StatusForbidden, "o'z taklifini tasdiqlash")
	want(first.do("POST", path+"reject", map[string]any{"note": "fikrimdan qaytdim"}, nil), http.StatusForbidden, "o'z taklifini rad etish")
	want(second.do("POST", path+"reject", map[string]any{}, nil), http.StatusUnprocessableEntity, "sababsiz rad etish")
	want(second.do("POST", path+"approve", nil, nil), http.StatusNoContent, "tasdiqlash")
	want(second.do("POST", path+"approve", nil, nil), http.StatusConflict, "qayta tasdiqlash")
	if p5, p95 := current(); p5 != 10 || p95 != 20 {
		t.Fatalf("amaldagi chegara: %v–%v", p5, p95)
	}
	// Ma'lumot paketini qayta yuklash inson tasdiqlagan qiymatni bekor qilmaydi.
	if _, err := seed.Load(ctx, e.pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	if p5, p95 := current(); p5 != 10 || p95 != 20 {
		t.Fatalf("qayta yuklashdan keyin: %v–%v", p5, p95)
	}
	var events int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM audit.event WHERE action IN ('goalpost.propose', 'goalpost.approved')`).
		Scan(&events); err != nil || events != 2 {
		t.Fatalf("audit: %d, %v", events, err)
	}
}

// Interfeys ko'rsatadigan oraliq qadamlar saqlangan ulushlarni aynan qayta hosil qilishi kerak.
func TestCompassExplainsStoredShares(t *testing.T) {
	e, _ := analysed(t)
	c := e.client(t)
	if res := c.do("GET", "/api/v1/analytics/compass", nil, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonim: %d", res.StatusCode)
	}
	c.login("operator")
	type vec map[string]float64
	var compass struct{ Base, Kappa, Tau map[string]vec }
	if res := c.do("GET", "/api/v1/analytics/compass", nil, &compass); res.StatusCode != http.StatusOK {
		t.Fatalf("kompas: %d", res.StatusCode)
	}
	var strategy struct {
		Data []struct {
			Cluster, Trend string
			Mix            map[string]vec
		}
	}
	c.do("GET", "/api/v1/results/strategy", nil, &strategy)
	if len(strategy.Data) != 14 || len(compass.Base) != 12 {
		t.Fatalf("hududlar: %d, yo'nalishlar: %d", len(strategy.Data), len(compass.Base))
	}
	for _, r := range strategy.Data {
		for d, mix := range r.Mix {
			var z float64
			for k, b := range compass.Base[d] {
				z += b * compass.Kappa[r.Cluster][k] * compass.Tau[r.Trend][k]
			}
			for k, b := range compass.Base[d] {
				if got := b * compass.Kappa[r.Cluster][k] * compass.Tau[r.Trend][k] / z; math.Abs(got-mix[k]) > 1e-12 {
					t.Fatalf("%s %s/%s: %v, saqlangan %v", r.Cluster, d, k, got, mix[k])
				}
			}
		}
	}
}
