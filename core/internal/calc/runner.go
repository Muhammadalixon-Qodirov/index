// Package calc hisob sikllarini (calc.run) boshqaradi: kirishni bazadan o'qiydi, yadroni
// bajaradi, har bir bosqich holatini yozadi va natijalarni o'zgarmas jadvallarga saqlaydi.
package calc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/engine"
)

var (
	// ErrBusy — boshqa sikl bajarilmoqda.
	ErrBusy = errors.New("boshqa hisob sikli bajarilmoqda")
	// ErrBlocked — ochiq kritik validatsiya muammolari bor.
	ErrBlocked = errors.New("ochiq kritik validatsiya muammolari mavjud")
)

// FinishedChannel — sikl muvaffaqiyatli tugaganda uning raqami yuboriladigan PostgreSQL kanali.
// Uni tahlil moduli (analytics, --watch) tinglaydi.
const FinishedChannel = "index_run_finished"

type Runner struct {
	db  *pgxpool.Pool
	log *slog.Logger
	now func() time.Time
}

func NewRunner(db *pgxpool.Pool, log *slog.Logger) *Runner {
	return &Runner{db: db, log: log, now: time.Now}
}

// Request — yangi sikl parametrlari. Bo'sh qiymatlar joriy versiyani bildiradi.
type Request struct {
	Methodology string
	Compass     string
	Actor       *Actor // nil — tizim (CLI)
}

// Create navbatga yangi sikl qo'shadi va uning identifikatorini qaytaradi.
func (r *Runner) Create(ctx context.Context, req Request) (int64, error) {
	var id int64
	var createdBy *int64
	ev := audit.Event{Action: "run.create", ObjectType: "calc.run"}
	if req.Actor != nil {
		createdBy = &req.Actor.UserID
		ev.ActorID, ev.ActorRole, ev.IP = createdBy, req.Actor.Role, req.Actor.IP
	}
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var methodology string
		if err := tx.QueryRow(ctx, `
			INSERT INTO calc.run (methodology, compass, created_by, params)
			SELECT coalesce(nullif($1, ''), (SELECT version FROM ref.methodology_version WHERE is_current)),
			       coalesce(nullif($2, ''), (SELECT version FROM cfg.compass WHERE is_current)),
			       $3, '{}'
			RETURNING id, methodology`, req.Methodology, req.Compass, createdBy).Scan(&id, &methodology); err != nil {
			return err
		}
		ev.ObjectID = fmt.Sprint(id)
		ev.Details = map[string]any{"methodology": methodology}
		// Bosqichlar sikl bilan birga yoziladi: navbat ishchisi chala siklni ko'rmaydi.
		stages := make([][]any, len(engine.Stages))
		for i, s := range engine.Stages {
			stages[i] = []any{id, int16(s.N), s.Name, "pending"}
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"calc", "run_stage"},
			[]string{"run_id", "stage", "name", "status"}, pgx.CopyFromRows(stages)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, ev)
	})
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (pg.Code == "23502" || pg.Code == "23503") {
			return 0, fmt.Errorf("metodologiya yoki kompas versiyasi topilmadi: %w", err)
		}
		return 0, err
	}
	return id, nil
}

// Execute siklni bajaradi. Xato bo'lsa sikl 'failed' holatiga o'tadi va xato qaytariladi.
// Boshqa sikl bajarilayotgan bo'lsa, ErrBusy qaytadi va sikl navbatda qoladi (Work uni oladi).
func (r *Runner) Execute(ctx context.Context, runID int64) (err error) {
	unlock, err := r.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	var methodology, compass string
	tag, err := r.db.Exec(ctx, `
		UPDATE calc.run SET status = 'running', started_at = now() WHERE id = $1 AND status = 'queued'`, runID)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return ErrBusy
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("sikl %d navbatda emas", runID)
	}
	if err := r.db.QueryRow(ctx, `SELECT methodology, compass FROM calc.run WHERE id = $1`, runID).
		Scan(&methodology, &compass); err != nil {
		return err
	}

	current := 1
	defer func() {
		if err == nil {
			return
		}
		bg := context.WithoutCancel(ctx)
		_, _ = r.db.Exec(bg, `UPDATE calc.run_stage SET status = 'failed', message = $3, finished_at = now()
			WHERE run_id = $1 AND stage = $2`, runID, current, err.Error())
		_, _ = r.db.Exec(bg, `UPDATE calc.run_stage SET status = 'skipped' WHERE run_id = $1 AND stage > $2`, runID, current)
		_, _ = r.db.Exec(bg, `UPDATE calc.run SET status = 'failed', error = $2, finished_at = now() WHERE id = $1`,
			runID, err.Error())
		r.log.Error("hisob sikli muvaffaqiyatsiz", "run", runID, "stage", current, "err", err)
	}()

	if err := r.stage(ctx, runID, 1, "running", nil); err != nil {
		return err
	}
	var critical int
	if err := r.db.QueryRow(ctx, `
		SELECT count(*) FROM obs.validation_issue WHERE severity = 'critical' AND resolved_at IS NULL`).
		Scan(&critical); err != nil {
		return err
	}
	if critical > 0 {
		return fmt.Errorf("%w: %d ta", ErrBlocked, critical)
	}

	var in *engine.Input
	err = pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error {
			var e error
			in, e = loadInput(ctx, tx, methodology, compass)
			return e
		})
	if err != nil {
		return err
	}

	start := r.now()
	var stageErr error
	res, err := engine.Run(in, func(stage int, metrics map[string]any) {
		if stageErr != nil {
			return
		}
		if stageErr = r.stage(ctx, runID, stage, "done", metrics); stageErr != nil {
			return
		}
		current = stage + 1
		if stage < len(engine.Stages) {
			stageErr = r.stage(ctx, runID, stage+1, "running", nil)
		}
	})
	if err == nil {
		err = stageErr
	}
	if err != nil {
		return err
	}
	computeTook := r.now().Sub(start)

	current = len(engine.Stages)
	summary := summarize(in, res, computeTook)
	if err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := writeResults(ctx, tx, runID, in, res); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE calc.run SET status = 'succeeded', input_hash = $2, summary = $3, finished_at = now()
			WHERE id = $1`, runID, res.InputHash, summary)
		if err != nil {
			return err
		}
		// Tahlil moduli shu xabarni kutadi; u tranzaksiya yakunlangandagina yetib boradi.
		_, err = tx.Exec(ctx, `SELECT pg_notify($1, $2)`, FinishedChannel, strconv.FormatInt(runID, 10))
		return err
	}); err != nil {
		return fmt.Errorf("natijalarni yozish: %w", err)
	}
	r.log.Info("hisob sikli yakunlandi", "run", runID, "methodology", methodology,
		"compute", computeTook.Round(time.Microsecond), "hash", res.InputHash[:12])
	return nil
}

// Run — Create va Execute ni ketma-ket bajaradi.
func (r *Runner) Run(ctx context.Context, req Request) (int64, error) {
	id, err := r.Create(ctx, req)
	if err != nil {
		return 0, err
	}
	return id, r.Execute(ctx, id)
}

func (r *Runner) stage(ctx context.Context, runID int64, n int, status string, metrics map[string]any) error {
	var m []byte
	if metrics != nil {
		var err error
		if m, err = json.Marshal(sanitize(metrics)); err != nil {
			return err
		}
	}
	var sql string
	if status == "running" {
		sql = `UPDATE calc.run_stage SET status = $3, started_at = now() WHERE run_id = $1 AND stage = $2`
		_, err := r.db.Exec(ctx, sql, runID, n, status)
		return err
	}
	sql = `UPDATE calc.run_stage SET status = $3, metrics = coalesce($4, metrics), finished_at = now(),
		started_at = coalesce(started_at, now()) WHERE run_id = $1 AND stage = $2`
	_, err := r.db.Exec(ctx, sql, runID, n, status, m)
	return err
}

func summarize(in *engine.Input, res *engine.Result, took time.Duration) []byte {
	ny := len(in.Years)
	included := 0
	for _, ir := range res.Indicators {
		if ir.Included {
			included++
		}
	}
	last := res.ITI[len(res.ITI)-1]
	clusters := map[string]int{}
	for _, s := range res.States {
		clusters[s.Cluster]++
	}
	var lo, hi float64 = math.Inf(1), math.Inf(-1)
	for r := range res.HITHI {
		v := res.HITHI[r][ny-1]
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	b, _ := json.Marshal(sanitize(map[string]any{
		"years":          []int{in.Years[0], in.Years[ny-1]},
		"indicators":     map[string]int{"total": len(res.Indicators), "included": included},
		"iti":            map[string]any{"year": last.Year, "value": last.Value, "level": last.Level},
		"hithi_range":    []float64{lo, hi},
		"clusters":       clusters,
		"compute_millis": float64(took.Microseconds()) / 1000,
	}))
	return b
}

// sanitize JSON ga yozib bo'lmaydigan NaN/Inf ni null ga almashtiradi.
func sanitize(v any) any {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		return x
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = sanitize(e)
		}
		return out
	case []float64:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = sanitize(e)
		}
		return out
	}
	return v
}

func nullable(v float64) any {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return v
}

func writeResults(ctx context.Context, tx pgx.Tx, runID int64, in *engine.Input, res *engine.Result) error {
	copyRows := func(table string, cols []string, rows [][]any) error {
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"calc", table}, cols, pgx.CopyFromRows(rows))
		if err != nil {
			return fmt.Errorf("calc.%s: %w", table, err)
		}
		return nil
	}

	var gp, scores [][]any
	for _, ir := range res.Indicators {
		var reason any
		if ir.Reason != "" {
			reason = ir.Reason
		}
		var p5, p95 any
		if ir.Included {
			p5, p95 = ir.Goalpost.P5, ir.Goalpost.P95
		}
		gp = append(gp, []any{runID, ir.Code, p5, p95, ir.ImputedShare, ir.Included, reason})
		for r, soato := range in.Regions {
			for y, year := range in.Years {
				v := ir.Filled[r][y]
				if math.IsNaN(v) && math.IsNaN(ir.Scores[r][y]) {
					continue
				}
				scores = append(scores, []any{runID, ir.Code, int32(soato), int16(year), nullable(v), ir.Imputed[r][y], nullable(ir.Scores[r][y])})
			}
		}
	}
	if err := copyRows("indicator_goalpost", []string{"run_id", "indicator", "p5", "p95", "imputed_share", "included", "reason"}, gp); err != nil {
		return err
	}
	if err := copyRows("indicator_score", []string{"run_id", "indicator", "region", "year", "value", "imputed", "score"}, scores); err != nil {
		return err
	}

	var ds [][]any
	for _, d := range in.Directions {
		for r, soato := range in.Regions {
			for y, year := range in.Years {
				if s := res.Direction[d][r][y]; !math.IsNaN(s) {
					ds = append(ds, []any{runID, d, int32(soato), int16(year), s})
				}
			}
		}
	}
	if err := copyRows("direction_score", []string{"run_id", "direction", "region", "year", "score"}, ds); err != nil {
		return err
	}

	var hithi [][]any
	for r, soato := range in.Regions {
		for y, year := range in.Years {
			if v := res.HITHI[r][y]; !math.IsNaN(v) {
				hithi = append(hithi, []any{runID, int32(soato), int16(year), v, int16(res.Rank[r][y]), res.Cluster[r][y]})
			}
		}
	}
	if err := copyRows("hithi", []string{"run_id", "region", "year", "value", "rank", "cluster"}, hithi); err != nil {
		return err
	}

	var states [][]any
	for _, s := range res.States {
		var reason any
		if s.OverrideReason != "" {
			reason = s.OverrideReason
		}
		states = append(states, []any{runID, int32(s.Region), s.Cluster, s.Trend, s.ComputedTrend, nullable(s.Growth), reason})
	}
	if err := copyRows("region_state", []string{"run_id", "region", "cluster", "trend", "computed_trend", "growth_rate", "override_reason"}, states); err != nil {
		return err
	}

	var iti [][]any
	for _, it := range res.ITI {
		iti = append(iti, []any{runID, int16(it.Year), it.Gini, it.Theil, it.CV, it.Williamson,
			it.GiniN, it.TheilN, it.CVN, it.WilliamsonN, it.Value, it.Level})
	}
	if err := copyRows("iti", []string{"run_id", "year", "gini", "theil", "cv", "williamson",
		"gini_n", "theil_n", "cv_n", "williamson_n", "value", "level"}, iti); err != nil {
		return err
	}

	var conv [][]any
	for _, c := range res.Convergence {
		sigma := make([]map[string]any, len(c.Sigma))
		for i, p := range c.Sigma {
			sigma[i] = map[string]any{"year": p.Year, "mean": p.Mean, "sd": p.SD, "cv": nullable(p.CV)}
		}
		sj, _ := json.Marshal(map[string]any{"points": sigma, "trend": nullable(c.SigmaTrend)})
		bj, _ := json.Marshal(map[string]any{
			"beta": nullable(c.Beta.Beta), "intercept": nullable(c.Beta.Intercept), "r2": nullable(c.Beta.R2),
			"lambda": nullable(c.Beta.Lambda), "half_life": nullable(c.Beta.HalfLife), "n": c.Beta.N,
		})
		conv = append(conv,
			[]any{runID, c.Scope, "sigma", sj, nullable(c.SigmaTrend)},
			[]any{runID, c.Scope, "beta", bj, nil})
	}
	if err := copyRows("convergence", []string{"run_id", "scope", "kind", "result", "sigma_trend"}, conv); err != nil {
		return err
	}

	instruments := []string{"D", "B", "N", "I"}
	var mix [][]any
	for _, m := range res.Strategy {
		for k, ins := range instruments {
			mix = append(mix, []any{runID, int32(m.Region), m.Direction, ins, m.Shares[k]})
		}
	}
	return copyRows("strategy_mix", []string{"run_id", "region", "direction", "instrument", "share"}, mix)
}
