// Package ingest ma'lumotni bazaga kiritadi: SIAT yuklovchisi, operatorning qo'lda kiritishi,
// validatsiya muammolarini yuritish va karantin. Har bir qiymat yozilishidan oldin
// quality qoidalaridan o'tadi.
package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/quality"
)

var (
	ErrNotFound = errors.New("topilmadi")
	ErrInvalid  = errors.New("ma'lumot yaroqsiz")
	ErrConflict = errors.New("joriy holatda bajarib bo'lmaydi")
	ErrBusy     = errors.New("yuklash allaqachon bajarilmoqda")
)

// Actor — amalni bajargan foydalanuvchi (nil — tizim).
type Actor struct {
	UserID int64
	Role   string
	IP     string
}

func event(a *Actor, action, otype, oid string, details map[string]any) audit.Event {
	e := audit.Event{Action: action, ObjectType: otype, ObjectID: oid, Details: details}
	if a != nil {
		e.ActorID, e.ActorRole, e.IP = &a.UserID, a.Role, a.IP
	}
	return e
}

func (a *Actor) id() *int64 {
	if a == nil {
		return nil
	}
	return &a.UserID
}

type Service struct {
	db      *pgxpool.Pool
	log     *slog.Logger
	siat    *SIAT
	now     func() time.Time
	pause   time.Duration // so'rovlar orasidagi tanaffus: manbani ortiqcha yuklamaslik uchun
	running atomic.Bool
	last    atomic.Pointer[Summary]
}

func NewService(db *pgxpool.Pool, log *slog.Logger, siat *SIAT) *Service {
	return &Service{db: db, log: log, siat: siat, now: time.Now, pause: 200 * time.Millisecond}
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// scope joriy metodologiyaning tahlil davri va hududlar ro'yxati.
func scope(ctx context.Context, q querier) (quality.Scope, error) {
	var sc quality.Scope
	err := q.QueryRow(ctx, `
		SELECT first_year, last_year, (SELECT array_agg(soato ORDER BY soato) FROM ref.region)
		FROM ref.methodology_version WHERE is_current`).Scan(&sc.FirstYear, &sc.LastYear, &sc.Regions)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errors.New("joriy metodologiya tanlanmagan")
	}
	return sc, err
}

func indicator(ctx context.Context, q querier, code string) (quality.Indicator, error) {
	ind := quality.Indicator{Code: code}
	err := q.QueryRow(ctx, `SELECT name_uz, coalesce(unit_uz, '') FROM ref.indicator WHERE code = $1`, code).
		Scan(&ind.Name, &ind.Unit)
	if errors.Is(err, pgx.ErrNoRows) {
		err = fmt.Errorf("%w: indikator %s", ErrNotFound, code)
	}
	return ind, err
}

func current(ctx context.Context, q querier, code string) (map[quality.Key]quality.Stored, error) {
	rows, err := q.Query(ctx, `SELECT region, year, value, origin = 'manual' FROM obs.observation WHERE indicator = $1`, code)
	if err != nil {
		return nil, err
	}
	out := map[quality.Key]quality.Stored{}
	for rows.Next() {
		var k quality.Key
		var s quality.Stored
		if err := rows.Scan(&k.Region, &k.Year, &s.Value, &s.Manual); err != nil {
			return nil, err
		}
		out[k] = s
	}
	return out, rows.Err()
}

// lockIndicator bitta indikatorga bir vaqtda ikki yozuv tushishining oldini oladi.
func lockIndicator(ctx context.Context, tx pgx.Tx, code string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('obs:' || $1))`, code)
	return err
}

// origin — qiymatlar qayerdan kelgani.
type origin struct {
	Origin    string `json:"origin"` // source | manual
	IngestID  int64  `json:"ingest_id"`
	DocRef    string `json:"doc_ref,omitempty"`
	EnteredBy *int64 `json:"entered_by,omitempty"`
}

// pendingCells — karantindagi qiymatlar: operator qabul qilsa, aynan shular yoziladi.
type pendingCells struct {
	origin
	Cells []quality.Cell `json:"cells"`
}

func writeCells(ctx context.Context, tx pgx.Tx, code string, o origin, cells []quality.Cell) error {
	if len(cells) == 0 {
		return nil
	}
	regions, years, values := make([]int32, len(cells)), make([]int16, len(cells)), make([]float64, len(cells))
	for i, c := range cells {
		regions[i], years[i], values[i] = int32(c.Region), int16(c.Year), c.Value
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO obs.observation AS o (indicator, region, year, value, origin, ingest_id, doc_ref, entered_by)
		SELECT $1, u.region, u.year, u.value, $5::obs.origin, $6, nullif($7, ''), $8
		FROM unnest($2::int[], $3::smallint[], $4::float8[]) AS u(region, year, value)
		ON CONFLICT (indicator, region, year) DO UPDATE SET
			baseline_value = CASE WHEN o.in_baseline THEN coalesce(o.baseline_value, o.value) END,
			value = EXCLUDED.value, origin = EXCLUDED.origin, ingest_id = EXCLUDED.ingest_id,
			doc_ref = EXCLUDED.doc_ref, entered_by = EXCLUDED.entered_by, updated_at = now()`,
		code, regions, years, values, o.Origin, o.IngestID, o.DocRef, o.EnteredBy)
	return err
}

// saveFinding muammoni yozadi. Ilgari ko'rilgan (shu jumladan yopilgan) muammo qayta ochilmaydi.
func saveFinding(ctx context.Context, tx pgx.Tx, f quality.Finding, o *origin) (isNew bool, err error) {
	details := f.Details
	if details == nil {
		details = map[string]any{}
	}
	if _, ok := details["cells"]; !ok && len(f.Cells) > 0 {
		details["cells"] = f.Cells
	}
	var pending any
	var ingestID *int64
	if o != nil {
		ingestID = &o.IngestID
		if len(f.Pending) > 0 {
			pending = pendingCells{*o, f.Pending}
		}
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO obs.validation_issue (rule, severity, indicator, region, year, message, details, fingerprint, ingest_id, pending)
		VALUES ($1, $2::obs.severity, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (fingerprint) DO UPDATE SET last_seen_at = now()
		RETURNING xmax = 0`,
		f.Rule, string(f.Severity), f.Indicator, f.Region, f.Year, f.Message, details, f.Fingerprint, ingestID, pending).
		Scan(&isNew)
	return isNew, err
}

// source — yozilayotgan to'plamning kelib chiqishi.
type source struct {
	code     string // ref.data_source
	kind     string // api | manual
	dataset  string
	document *Document
	actor    *Actor
	started  time.Time
}

// apply tayyor rejani bazaga yozadi: yuklash jurnali, qiymatlar va topilmalar bitta tranzaksiyada.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, src source, code string, p quality.Plan) (int64, error) {
	years := map[int]bool{}
	for _, c := range p.Write {
		years[c.Year] = true
	}
	list := make([]int, 0, len(years))
	for y := 1990; y <= 2100; y++ {
		if years[y] {
			list = append(list, y)
		}
	}
	stats, err := json.Marshal(struct {
		quality.Counts
		Years    []int `json:"years"`
		Findings int   `json:"findings"`
	}{p.Counts, list, len(p.Findings)})
	if err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO obs.ingest (source_code, kind, status, rows_read, rows_written, created_by, started_at, finished_at,
			indicator, dataset, document, stats)
		VALUES ($1, $2, 'succeeded', $3, $4, $5, $6, clock_timestamp(), $7, nullif($8, ''), $9, $10) RETURNING id`,
		src.code, src.kind, p.Counts.Read, len(p.Write), src.actor.id(), src.started, code, src.dataset, src.document, stats).
		Scan(&id); err != nil {
		return 0, err
	}
	o := origin{Origin: "source", IngestID: id}
	if src.kind == "manual" {
		o.Origin, o.DocRef, o.EnteredBy = "manual", src.document.Ref(), src.actor.id()
	}
	if err := writeCells(ctx, tx, code, o, p.Write); err != nil {
		return 0, err
	}
	for _, f := range p.Findings {
		if _, err := saveFinding(ctx, tx, f, &o); err != nil {
			return 0, err
		}
	}
	return id, nil
}
