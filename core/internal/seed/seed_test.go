package seed_test

import (
	"context"
	"testing"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

func TestLoadPackage(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	first, err := seed.Load(ctx, pool, testdb.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	want := seed.Stats{Regions: 14, Directions: 12, Indicators: 186, Sources: 15,
		Observations: 40487, Goalposts: 164, CompassCells: 48, Bindings: 171,
		Districts: 206, DistrictValues: 43279, Absolute: 96,
		Executors: 69, Documents: 31, Headlines: 10, Changes: 26}
	if first != want {
		t.Fatalf("yuklandi %+v, kutilgan %+v", first, want)
	}

	// Qo'lda kiritilgan qiymat qayta yuklashda saqlanib qolishi kerak.
	if _, err := pool.Exec(ctx, `
		UPDATE obs.observation SET value = 1, origin = 'manual', doc_ref = 'test-1'
		WHERE indicator = 'TI-001' AND region = 1703 AND year = 2024`); err != nil {
		t.Fatal(err)
	}
	second, err := seed.Load(ctx, pool, testdb.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	if second.Observations != want.Observations-1 {
		t.Errorf("qayta yuklashda %d kuzatuv yozildi, kutilgan %d", second.Observations, want.Observations-1)
	}
	var v float64
	var origin string
	if err := pool.QueryRow(ctx, `
		SELECT value, origin FROM obs.observation WHERE indicator = 'TI-001' AND region = 1703 AND year = 2024`,
	).Scan(&v, &origin); err != nil {
		t.Fatal(err)
	}
	if v != 1 || origin != "manual" {
		t.Errorf("qo'lda kiritilgan qiymat yo'qoldi: %v %s", v, origin)
	}

	checks := []struct {
		name string
		sql  string
		want int
	}{
		{"hisobotga kirgan kuzatuvlar", `SELECT count(*) FROM obs.observation WHERE in_baseline`, 24535},
		{"U-tipli indikatorlarda optimum", `SELECT count(*) FROM ref.indicator WHERE orientation = 'U' AND optimum IS NULL`, 0},
		{"chegarasiz hudud", `SELECT count(*) FROM ref.region WHERE geometry IS NULL`, 0},
		{"joriy metodologiya", `SELECT count(*) FROM ref.methodology_version WHERE is_current`, 1},
		{"nomi noma'lum faol indikatorlar", `SELECT count(*) FROM ref.indicator WHERE status = 'active' AND name_uz LIKE '%aniqlanmagan%'`, 0},
		{"tarjimasiz yoki SIAT to'plamisiz faol indikatorlar", `SELECT count(*) FROM ref.indicator i
			LEFT JOIN ref.siat_binding b ON b.indicator = i.code
			WHERE i.status = 'active' AND (i.name_ru IS NULL OR i.name_en IS NULL OR b.dataset IS NULL)`, 0},
		{"operatorsiz tasdiqlangan bog'lanishlar", `SELECT count(*) FROM ref.siat_binding WHERE status = 'confirmed'`, 0},
		{"tumansiz hududlar", `SELECT count(*) FROM ref.region r WHERE NOT EXISTS (SELECT 1 FROM ref.district d WHERE d.region = r.soato)`, 0},
		{"oxirgi yil belgilari yo'q tumanlar", `SELECT count(*) FROM ref.district d WHERE NOT EXISTS (
			SELECT 1 FROM obs.district_context c WHERE c.district = d.code AND c.year = 2025 AND c.density IS NOT NULL)`, 0},
		{"tasdiqlangan chegaralar", `SELECT count(*) FROM cfg.goalpost WHERE status = 'approved'`, 164},
	}
	for _, c := range checks {
		var n int
		if err := pool.QueryRow(ctx, c.sql).Scan(&n); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if n != c.want {
			t.Errorf("%s: %d, kutilgan %d", c.name, n, c.want)
		}
	}

	// D-B-N-I bazaviy ulushlari har bir yo'nalish bo'yicha 1 ga teng.
	var bad int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM (SELECT direction FROM cfg.dbni_base GROUP BY direction
		HAVING abs(sum(share) - 1) > 1e-9) x`).Scan(&bad); err != nil {
		t.Fatal(err)
	}
	if bad != 0 {
		t.Errorf("%d yo'nalishda ulushlar yig'indisi 1 emas", bad)
	}
}

func TestGoalpostRequiresTwoPeople(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	if _, err := seed.Load(ctx, pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO cfg.goalpost (methodology, indicator, p5, p95, proposed_by, decided_by, status)
		VALUES ('1.0', 'TI-001', 1, 2, 7, 7, 'approved')`)
	if err == nil {
		t.Fatal("taklif qilgan va tasdiqlagan bir kishi bo'lishi mumkin emas")
	}
}
