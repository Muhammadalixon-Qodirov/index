package calc_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/dataset"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

func setup(t *testing.T) (*pgxpool.Pool, *calc.Runner) {
	t.Helper()
	pool := testdb.New(t)
	if _, err := seed.Load(context.Background(), pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	return pool, calc.NewRunner(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestRunReproducesReportInDatabase(t *testing.T) {
	pool, runner := setup(t)
	ctx := context.Background()
	id, err := runner.Run(ctx, calc.Request{Methodology: "1.0"})
	if err != nil {
		t.Fatal(err)
	}

	ref, err := dataset.LoadReference(testdb.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT region, year, value FROM calc.hithi WHERE run_id = $1`, id)
	if err != nil {
		t.Fatal(err)
	}
	ridx := map[int]int{}
	for i, r := range ref.Regions {
		ridx[r] = i
	}
	n := 0
	for rows.Next() {
		var region, year int
		var v float64
		if err := rows.Scan(&region, &year, &v); err != nil {
			t.Fatal(err)
		}
		want := ref.HITHI[ridx[region]][year-2010]
		if math.Abs(v-want) > 1e-9 {
			t.Errorf("HITHI %d/%d: %v, nazorat %v", region, year, v, want)
		}
		n++
	}
	if rows.Err() != nil || n != 14*15 {
		t.Fatalf("HITHI qatorlari %d (%v)", n, rows.Err())
	}

	var iti float64
	if err := pool.QueryRow(ctx, `SELECT value FROM calc.iti WHERE run_id = $1 AND year = 2024`, id).Scan(&iti); err != nil {
		t.Fatal(err)
	}
	if math.Abs(iti-ref.ITI[14]) > 0.1 {
		t.Errorf("ITI 2024: %v, nazorat %v", iti, ref.ITI[14])
	}

	var status, hash string
	var done, mixes, sumBad int
	if err := pool.QueryRow(ctx, `
		SELECT r.status, r.input_hash,
			(SELECT count(*) FROM calc.run_stage s WHERE s.run_id = r.id AND s.status = 'done'),
			(SELECT count(*) FROM calc.strategy_mix m WHERE m.run_id = r.id),
			(SELECT count(*) FROM (SELECT 1 FROM calc.strategy_mix m WHERE m.run_id = r.id
				GROUP BY region, direction HAVING abs(sum(share) - 1) > 1e-9) x)
		FROM calc.run r WHERE r.id = $1`, id).Scan(&status, &hash, &done, &mixes, &sumBad); err != nil {
		t.Fatal(err)
	}
	if status != "succeeded" || len(hash) != 64 || done != 10 || mixes != 14*12*4 || sumBad != 0 {
		t.Errorf("sikl: status=%s hash=%q bosqichlar=%d aralashmalar=%d noto'g'ri yig'indi=%d",
			status, hash, done, mixes, sumBad)
	}

	// Bir xil kirish — bir xil xesh.
	id2, err := runner.Run(ctx, calc.Request{Methodology: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	var hash2 string
	if err := pool.QueryRow(ctx, `SELECT input_hash FROM calc.run WHERE id = $1`, id2).Scan(&hash2); err != nil {
		t.Fatal(err)
	}
	if hash2 != hash {
		t.Error("takroriy sikl xeshi farq qiladi")
	}
}

func TestFullPanelExcludesHeavilyImputedIndicators(t *testing.T) {
	pool, runner := setup(t)
	ctx := context.Background()
	id, err := runner.Run(ctx, calc.Request{Methodology: "1.1"})
	if err != nil {
		t.Fatal(err)
	}
	var excluded, badReason int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE NOT included),
		       count(*) FILTER (WHERE NOT included AND (reason IS NULL OR imputed_share <= 0.10))
		FROM calc.indicator_goalpost WHERE run_id = $1`, id).Scan(&excluded, &badReason); err != nil {
		t.Fatal(err)
	}
	if excluded == 0 || badReason != 0 {
		t.Errorf("chiqarilgan %d, sababsiz/noto'g'ri %d", excluded, badReason)
	}
}

// 1.2 da mutlaq sonlar 10 000 aholiga keltiriladi, nisbatlar va 1.1 natijasi o'zgarmaydi.
func TestPerCapitaMethodology(t *testing.T) {
	pool, runner := setup(t)
	ctx := context.Background()
	ids := map[string]int64{}
	for _, m := range []string{"1.1", "1.2"} {
		id, err := runner.Run(ctx, calc.Request{Methodology: m})
		if err != nil {
			t.Fatal(err)
		}
		ids[m] = id
	}
	var absolute, ratios, wrong int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE i.absolute), count(*) FILTER (WHERE NOT i.absolute),
		       count(*) FILTER (WHERE abs(b.value - CASE WHEN i.absolute THEN a.value / p.value * 10 ELSE a.value END)
		                        > 1e-9 * greatest(abs(a.value), 1))
		FROM calc.indicator_score a
		JOIN calc.indicator_score b ON b.run_id = $2 AND (b.indicator, b.region, b.year) = (a.indicator, a.region, a.year)
		JOIN ref.indicator i ON i.code = a.indicator
		JOIN obs.observation p ON p.indicator = 'UJ-002' AND (p.region, p.year) = (a.region, a.year)
		WHERE a.run_id = $1 AND NOT a.imputed`, ids["1.1"], ids["1.2"]).Scan(&absolute, &ratios, &wrong); err != nil {
		t.Fatal(err)
	}
	if absolute == 0 || ratios == 0 || wrong != 0 {
		t.Errorf("mutlaq %d, nisbat %d, noto'g'ri %d katak", absolute, ratios, wrong)
	}
}

func TestCriticalIssueBlocksRun(t *testing.T) {
	pool, runner := setup(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO obs.validation_issue (rule, severity, message) VALUES ('VR-TEST', 'critical', 'sinov')`); err != nil {
		t.Fatal(err)
	}
	id, err := runner.Run(ctx, calc.Request{})
	if !errors.Is(err, calc.ErrBlocked) {
		t.Fatalf("kutilgan ErrBlocked, olindi %v", err)
	}
	var status string
	var failedStage, skipped int
	if err := pool.QueryRow(ctx, `
		SELECT r.status,
			(SELECT stage FROM calc.run_stage WHERE run_id = r.id AND status = 'failed'),
			(SELECT count(*) FROM calc.run_stage WHERE run_id = r.id AND status = 'skipped')
		FROM calc.run r WHERE r.id = $1`, id).Scan(&status, &failedStage, &skipped); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || failedStage != 1 || skipped != 9 {
		t.Errorf("status=%s failed_stage=%d skipped=%d", status, failedStage, skipped)
	}
}

func TestOnlyOneRunAtATime(t *testing.T) {
	pool, runner := setup(t)
	ctx := context.Background()
	a, err := runner.Create(ctx, calc.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE calc.run SET status = 'running' WHERE id = $1`, a); err != nil {
		t.Fatal(err)
	}
	b, err := runner.Create(ctx, calc.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Execute(ctx, b); !errors.Is(err, calc.ErrBusy) {
		t.Fatalf("kutilgan ErrBusy, olindi %v", err)
	}
}

func TestRunAnnouncesItselfToAnalytics(t *testing.T) {
	pool, runner := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "LISTEN "+calc.FinishedChannel); err != nil {
		t.Fatal(err)
	}
	id, err := runner.Run(ctx, calc.Request{Methodology: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	note, err := conn.Conn().WaitForNotification(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if note.Payload != strconv.FormatInt(id, 10) {
		t.Errorf("xabar %q, kutilgan %d", note.Payload, id)
	}
}
