package calc

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/engine"
)

type methodology struct {
	Version           string
	Scope             string
	FirstYear         int
	LastYear          int
	Epsilon           float64
	MaxImputedShare   float64
	ApprovedGoalposts bool
	PerCapita         bool
}

// loadInput hisob kirishini bitta REPEATABLE READ tranzaksiyasida o'qiydi — sikl davomida
// boshqa foydalanuvchi kiritgan o'zgarishlar kirishga aralashmaydi.
func loadInput(ctx context.Context, tx pgx.Tx, methodologyVersion, compassVersion string) (*engine.Input, error) {
	var m methodology
	err := tx.QueryRow(ctx, `
		SELECT version, panel_scope::text, first_year, last_year, epsilon, max_imputed_share, use_approved_goalposts, per_capita
		FROM ref.methodology_version WHERE version = $1`, methodologyVersion).
		Scan(&m.Version, &m.Scope, &m.FirstYear, &m.LastYear, &m.Epsilon, &m.MaxImputedShare, &m.ApprovedGoalposts, &m.PerCapita)
	if err != nil {
		return nil, fmt.Errorf("metodologiya %s: %w", methodologyVersion, err)
	}
	in := &engine.Input{
		Methodology:     m.Version,
		Epsilon:         m.Epsilon,
		MaxImputedShare: m.MaxImputedShare,
		ITI:             engine.DefaultITI(),
	}
	for y := m.FirstYear; y <= m.LastYear; y++ {
		in.Years = append(in.Years, y)
	}

	regionIdx := map[int]int{}
	rows, err := tx.Query(ctx, `SELECT soato, population_thousand::float8 FROM ref.region ORDER BY sort`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var soato int
		var pop *float64
		if err := rows.Scan(&soato, &pop); err != nil {
			return nil, err
		}
		if pop == nil {
			return nil, fmt.Errorf("hudud %d: aholi soni kiritilmagan (Williamson indeksi uchun zarur)", soato)
		}
		regionIdx[soato] = len(in.Regions)
		in.Regions = append(in.Regions, soato)
		in.Population = append(in.Population, *pop)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx, `SELECT code FROM ref.direction ORDER BY sort`)
	if err != nil {
		return nil, err
	}
	if in.Directions, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}

	pos := map[string]int{}
	rows, err = tx.Query(ctx, `
		SELECT i.code, i.direction, i.orientation::text, i.optimum
		FROM ref.indicator i JOIN ref.direction d ON d.code = i.direction
		LEFT JOIN ref.methodology_change c ON c.indicator = i.code AND c.methodology = $1
		WHERE c.change = 'added' OR i.status = 'active' AND c.change IS NULL
		ORDER BY d.sort, i.ordinal`, m.Version)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var code, dir, orient string
		var opt *float64
		if err := rows.Scan(&code, &dir, &orient, &opt); err != nil {
			return nil, err
		}
		ind := engine.Indicator{Code: code, Direction: dir, Orientation: engine.Orientation(orient[0]), Optimum: math.NaN()}
		if opt != nil {
			ind.Optimum = *opt
		}
		ind.Values = make([][]float64, len(in.Regions))
		for r := range ind.Values {
			ind.Values[r] = make([]float64, len(in.Years))
			for y := range ind.Values[r] {
				ind.Values[r][y] = math.NaN()
			}
		}
		pos[code] = len(in.Indicators)
		in.Indicators = append(in.Indicators, ind)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx, `
		SELECT indicator, region, year,
		       CASE WHEN $3 = 'baseline' THEN coalesce(baseline_value, value) ELSE value END
		FROM obs.observation
		WHERE year BETWEEN $1 AND $2 AND ($3 = 'full' OR in_baseline)`,
		m.FirstYear, m.LastYear, m.Scope)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var code string
		var region, year int
		var v float64
		if err := rows.Scan(&code, &region, &year, &v); err != nil {
			return nil, err
		}
		k, ok := pos[code]
		if !ok {
			continue // faol bo'lmagan indikator
		}
		in.Indicators[k].Values[regionIdx[region]][year-m.FirstYear] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if m.Scope == "full" {
		engine.BlankUnreported(in)
	}
	if m.PerCapita {
		if err := scalePerCapita(ctx, tx, in, m); err != nil {
			return nil, err
		}
	}

	if m.ApprovedGoalposts {
		in.Goalposts = map[string]engine.Goalpost{}
		rows, err = tx.Query(ctx, `
			SELECT indicator, p5, p95 FROM cfg.goalpost WHERE methodology = $1 AND status = 'approved'`, m.Version)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var code string
			var g engine.Goalpost
			if err := rows.Scan(&code, &g.P5, &g.P95); err != nil {
				return nil, err
			}
			in.Goalposts[code] = g
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	in.Compass, err = loadCompass(ctx, tx, compassVersion)
	return in, err
}

// populationIndicator — yillik doimiy aholi soni, ming kishi.
const populationIndicator = "UJ-002"

// scalePerCapita mutlaq sonlarni shu yilgi aholining har 10 000 kishisiga keltiradi. Bu vinzorizatsiya
// va P5/P95 dan oldin bajariladi. Aholi soni noma'lum katak bo'sh qoladi va umumiy qoida bilan to'ldiriladi.
func scalePerCapita(ctx context.Context, tx pgx.Tx, in *engine.Input, m methodology) error {
	rows, err := tx.Query(ctx, `SELECT code FROM ref.indicator WHERE absolute`)
	if err != nil {
		return err
	}
	codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var population [][]float64
	for _, ind := range in.Indicators {
		if ind.Code == populationIndicator {
			population = make([][]float64, len(ind.Values))
			for r := range ind.Values {
				population[r] = slices.Clone(ind.Values[r]) // UJ-002 ning o'zi ham bo'linadi
			}
		}
	}
	if population == nil {
		return fmt.Errorf("metodologiya %s: %s indikatori faol emas, aholi soni olinmadi", m.Version, populationIndicator)
	}
	for _, ind := range in.Indicators {
		if !slices.Contains(codes, ind.Code) {
			continue
		}
		for r, row := range ind.Values {
			for y := range row {
				if p := population[r][y]; p > 0 {
					row[y] = row[y] / p * 10
				} else {
					row[y] = math.NaN()
				}
			}
		}
	}
	return nil
}

func loadCompass(ctx context.Context, tx pgx.Tx, version string) (engine.Compass, error) {
	c := engine.Compass{
		Base: map[string]engine.Vec4{}, Kappa: map[string]engine.Vec4{}, Tau: map[string]engine.Vec4{},
		TrendOverrides: map[int]engine.TrendOverride{},
	}
	if err := tx.QueryRow(ctx, `SELECT ref_year, trend_threshold FROM cfg.compass WHERE version = $1`, version).
		Scan(&c.RefYear, &c.TrendThreshold); err != nil {
		return c, fmt.Errorf("kompas %s: %w", version, err)
	}
	idx := map[string]int{"D": 0, "B": 1, "N": 2, "I": 3}
	fill := func(sql string, into map[string]engine.Vec4) error {
		rows, err := tx.Query(ctx, sql, version)
		if err != nil {
			return err
		}
		for rows.Next() {
			var key, ins string
			var v float64
			if err := rows.Scan(&key, &ins, &v); err != nil {
				return err
			}
			vec := into[key]
			vec[idx[ins]] = v
			into[key] = vec
		}
		return rows.Err()
	}
	if err := fill(`SELECT direction, instrument::text, share::float8 FROM cfg.dbni_base WHERE compass = $1`, c.Base); err != nil {
		return c, err
	}
	if err := fill(`SELECT cluster, instrument::text, kappa::float8 FROM cfg.cluster_coef WHERE compass = $1`, c.Kappa); err != nil {
		return c, err
	}
	if err := fill(`SELECT trend, instrument::text, tau::float8 FROM cfg.trend_coef WHERE compass = $1`, c.Tau); err != nil {
		return c, err
	}

	rows, err := tx.Query(ctx, `SELECT code, min_hithi FROM cfg.cluster WHERE compass = $1 ORDER BY sort`, version)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var code string
		var min *float64
		if err := rows.Scan(&code, &min); err != nil {
			return c, err
		}
		cl := engine.Cluster{Code: code, Min: math.NaN()}
		if min != nil {
			cl.Min = *min
		}
		c.Clusters = append(c.Clusters, cl)
	}
	if err := rows.Err(); err != nil {
		return c, err
	}

	rows, err = tx.Query(ctx, `SELECT region, trend, reason FROM cfg.trend_override WHERE compass = $1`, version)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var region int
		var o engine.TrendOverride
		if err := rows.Scan(&region, &o.Trend, &o.Reason); err != nil {
			return c, err
		}
		c.TrendOverrides[region] = o
	}
	return c, rows.Err()
}
