package ask

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoRun — rasmiy natija hali e'lon qilinmagan.
var ErrNoRun = errors.New("rasmiy natija e'lon qilinmagan")

type names [3]string // uz, ru, en

// Run — javob asoslangan rasmiy hisob sikli.
type Run struct {
	ID          int64     `json:"id"`
	Methodology string    `json:"methodology"`
	PublishedAt time.Time `json:"published_at"`
	FirstYear   int       `json:"first_year"`
	LastYear    int       `json:"last_year"`
}

type place struct {
	code int
	slug string
	name names
}

type point struct {
	value   float64
	rank    int
	cluster string
}

type itiPoint struct {
	value float64
	level string
}

// facts — bitta rasmiy siklning natijalari. Sikl o'zgarmaydi, shuning uchun xotirada saqlanadi.
type facts struct {
	run        Run
	regions    []place
	directions []entryName
	hithi      map[int]map[int]point              // hudud → yil
	scores     map[string]map[int]map[int]float64 // yo'nalish → hudud → yil
	iti        map[int]itiPoint
	sigma      float64
	trend      map[int]string
	tiers      map[string]names
	indicators int
}

type entryName struct {
	code string
	name names
}

func loadFacts(ctx context.Context, db *pgxpool.Pool, run Run) (*facts, error) {
	f := &facts{run: run, hithi: map[int]map[int]point{}, scores: map[string]map[int]map[int]float64{}, iti: map[int]itiPoint{},
		trend: map[int]string{}, tiers: map[string]names{}}
	var err error
	each := func(scan func(pgx.Rows) error, sql string, args ...any) {
		if err != nil {
			return
		}
		var rows pgx.Rows
		if rows, err = db.Query(ctx, sql, args...); err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			if err = scan(rows); err != nil {
				return
			}
		}
		err = rows.Err()
	}
	each(func(r pgx.Rows) error {
		var p place
		if err := r.Scan(&p.code, &p.slug, &p.name[0], &p.name[1], &p.name[2]); err != nil {
			return err
		}
		f.regions = append(f.regions, p)
		return nil
	}, `SELECT soato, slug, name_uz, name_ru, name_en FROM ref.region ORDER BY sort`)
	each(func(r pgx.Rows) error {
		var d entryName
		if err := r.Scan(&d.code, &d.name[0], &d.name[1], &d.name[2]); err != nil {
			return err
		}
		f.directions = append(f.directions, d)
		return nil
	}, `SELECT code, name_uz, name_ru, name_en FROM ref.direction ORDER BY sort`)
	each(func(r pgx.Rows) error {
		var region, year int
		var p point
		if err := r.Scan(&region, &year, &p.value, &p.rank, &p.cluster); err != nil {
			return err
		}
		if f.hithi[region] == nil {
			f.hithi[region] = map[int]point{}
		}
		f.hithi[region][year] = p
		return nil
	}, `SELECT region, year, value, rank, coalesce(cluster, '') FROM calc.hithi WHERE run_id = $1`, run.ID)
	each(func(r pgx.Rows) error {
		var dir string
		var region, year int
		var v float64
		if err := r.Scan(&dir, &region, &year, &v); err != nil {
			return err
		}
		if f.scores[dir] == nil {
			f.scores[dir] = map[int]map[int]float64{}
		}
		if f.scores[dir][region] == nil {
			f.scores[dir][region] = map[int]float64{}
		}
		f.scores[dir][region][year] = v
		return nil
	}, `SELECT direction, region, year, score FROM calc.direction_score WHERE run_id = $1 AND score IS NOT NULL`, run.ID)
	each(func(r pgx.Rows) error {
		var year int
		var p itiPoint
		if err := r.Scan(&year, &p.value, &p.level); err != nil {
			return err
		}
		f.iti[year] = p
		return nil
	}, `SELECT year, value, level FROM calc.iti WHERE run_id = $1`, run.ID)
	each(func(r pgx.Rows) error { return r.Scan(&f.sigma) },
		`SELECT coalesce(sigma_trend, 0) FROM calc.convergence WHERE run_id = $1 AND scope = 'HITHI' AND kind = 'sigma'`, run.ID)
	each(func(r pgx.Rows) error {
		var region int
		var t string
		if err := r.Scan(&region, &t); err != nil {
			return err
		}
		f.trend[region] = t
		return nil
	}, `SELECT region, coalesce(trend, '') FROM calc.region_state WHERE run_id = $1`, run.ID)
	each(func(r pgx.Rows) error {
		var code string
		var n names
		if err := r.Scan(&code, &n[0], &n[1], &n[2]); err != nil {
			return err
		}
		f.tiers[code] = n
		return nil
	}, `SELECT code, name_uz, name_ru, name_en FROM cfg.cluster WHERE compass = (SELECT compass FROM calc.run WHERE id = $1)`, run.ID)
	each(func(r pgx.Rows) error { return r.Scan(&f.indicators) },
		`SELECT count(DISTINCT indicator) FROM calc.indicator_score WHERE run_id = $1`, run.ID)
	if err != nil {
		return nil, fmt.Errorf("rasmiy natijani o'qish: %w", err)
	}
	return f, nil
}

func (f *facts) region(code int) place {
	i := slices.IndexFunc(f.regions, func(p place) bool { return p.code == code })
	if i < 0 {
		return place{}
	}
	return f.regions[i]
}

func (f *facts) direction(code string) (names, bool) {
	i := slices.IndexFunc(f.directions, func(d entryName) bool { return d.code == code })
	if i < 0 {
		return names{}, false
	}
	return f.directions[i].name, true
}

type ranked struct {
	code  int
	value float64
}

// order qiymatlarni kamayish tartibida qaytaradi.
func order(values map[int]float64) []ranked {
	out := make([]ranked, 0, len(values))
	for c, v := range values {
		out = append(out, ranked{c, v})
	}
	slices.SortFunc(out, func(a, b ranked) int {
		if a.value != b.value {
			if a.value > b.value {
				return -1
			}
			return 1
		}
		return a.code - b.code
	})
	return out
}

func position(list []ranked, code int) int {
	return slices.IndexFunc(list, func(r ranked) bool { return r.code == code }) + 1
}

func mean(values map[int]float64) float64 {
	s := 0.0
	for _, v := range values {
		s += v
	}
	return s / math.Max(1, float64(len(values)))
}

func (f *facts) hithiAt(year int) map[int]float64 {
	out := map[int]float64{}
	for r, s := range f.hithi {
		if p, ok := s[year]; ok {
			out[r] = p.value
		}
	}
	return out
}

func (f *facts) scoresAt(dir string, year int) map[int]float64 {
	out := map[int]float64{}
	for r, s := range f.scores[dir] {
		if v, ok := s[year]; ok {
			out[r] = v
		}
	}
	return out
}

// flat — hududlar farqlanmaydigan yoki deyarli faqat bitta hududda ma'lumot bor yo'nalish.
func flat(values map[int]float64) bool {
	list := order(values)
	return len(list) < 3 || list[len(list)/4].value-list[len(list)-1].value < 0.05
}

// series — ko'rsatkichning asl qiymatlari: yil → hudud → qiymat.
type series struct {
	code    string
	name    names
	unit    string
	orient  string
	dataset int
	total   bool // mutlaq son: aholisi ko'p hudud tabiiy ravishda yuqori turadi
	values  map[int]map[int]float64
}

func (s *series) lastYear(upTo int) int {
	last := 0
	for y := range s.values {
		if y > last && (upTo == 0 || y <= upTo) {
			last = y
		}
	}
	return last
}

// period — ma'lumot bor yillar oralig'i.
func (s *series) period() string {
	first, last := 0, s.lastYear(0)
	for y := range s.values {
		if first == 0 || y < first {
			first = y
		}
	}
	if first == last {
		return strconv.Itoa(last)
	}
	return fmt.Sprintf("%d–%d", first, last)
}

func loadSeries(ctx context.Context, db *pgxpool.Pool, code string) (*series, error) {
	s := &series{code: code, values: map[int]map[int]float64{}}
	err := db.QueryRow(ctx, `
		SELECT i.name_uz, coalesce(i.name_ru, i.name_uz), coalesce(i.name_en, i.name_uz),
			coalesce(nullif(b.evidence->>'unit', ''), i.unit_uz, ''), i.orientation::text, coalesce(b.dataset, 0), i.absolute
		FROM ref.indicator i LEFT JOIN ref.siat_binding b ON b.indicator = i.code WHERE i.code = $1`, code).
		Scan(&s.name[0], &s.name[1], &s.name[2], &s.unit, &s.orient, &s.dataset, &s.total)
	if err != nil {
		return nil, err
	}
	return s, scanSeries(ctx, db, s.values, `SELECT year, region, value FROM obs.observation WHERE indicator = $1 AND value IS NOT NULL`, code)
}

func scanSeries(ctx context.Context, db *pgxpool.Pool, into map[int]map[int]float64, sql string, args ...any) error {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var year, code int
		var v float64
		if err := rows.Scan(&year, &code, &v); err != nil {
			return err
		}
		if into[year] == nil {
			into[year] = map[int]float64{}
		}
		into[year][code] = v
	}
	return rows.Err()
}
