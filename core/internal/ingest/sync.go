package ingest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/quality"
)

const (
	siatSource = "siat"
	// syncLock bir vaqtda faqat bitta yuklash bajarilishini kafolatlaydi (bir nechta server bo'lsa ham).
	syncLock int64 = 0x53494154 // "SIAT"
	// maxFailures — ketma-ket shuncha xatodan keyin manba ishlamayapti deb hisoblanadi.
	maxFailures = 5
)

// Evidence — SIAT to'plami bilan bazadagi qiymatlarni solishtirish: operator bog'lanishni
// shu dalil asosida tasdiqlaydi.
type Evidence struct {
	Dataset   int     `json:"dataset"`
	Name      string  `json:"name"`
	Unit      string  `json:"unit"`
	Period    string  `json:"period"`
	Modified  string  `json:"modified"`
	Compared  int     `json:"compared"`
	Same      int     `json:"same"`
	New       int     `json:"new"`
	MaxShift  float64 `json:"max_shift"`  // eng katta nisbiy farq
	MeanShift float64 `json:"mean_shift"` // o'rtacha nisbiy farq
	Districts int     `json:"districts"`
}

func compare(d *Dataset, cur map[quality.Key]quality.Stored, sc quality.Scope) Evidence {
	e := Evidence{Dataset: d.ID, Name: d.Name, Unit: d.Unit, Period: d.Period, Modified: d.Modified, Districts: d.Districts}
	sum := 0.0
	for _, r := range d.Rows {
		region, err := strconv.Atoi(r.Region)
		v, ok := quality.ParseNumber(r.Value)
		if err != nil || !ok || !slices.Contains(sc.Regions, region) {
			continue
		}
		old, exists := cur[quality.Key{Region: region, Year: r.Year}]
		if !exists {
			e.New++
			continue
		}
		e.Compared++
		shift := quality.Shift(old.Value, v)
		if shift < 1e-9 {
			e.Same++
			continue
		}
		sum += shift
		e.MaxShift = math.Max(e.MaxShift, shift)
	}
	if e.Compared > 0 {
		e.MeanShift = sum / float64(e.Compared)
	}
	return e
}

// Propose indikatorga SIAT to'plamini taklif qiladi: to'plam yuklab olinadi, bazadagi
// qiymatlar bilan solishtiriladi va dalil saqlanadi. Oldingi tasdiq bekor bo'ladi.
// dataset = 0 — mavjud taklifni qayta tekshirish.
func (s *Service) Propose(ctx context.Context, code string, dataset int, actor *Actor) (Evidence, error) {
	if _, err := indicator(ctx, s.db, code); err != nil {
		return Evidence{}, err
	}
	if dataset == 0 {
		err := s.db.QueryRow(ctx, `SELECT dataset FROM ref.siat_binding WHERE indicator = $1`, code).Scan(&dataset)
		if errors.Is(err, pgx.ErrNoRows) {
			return Evidence{}, fmt.Errorf("%w: %s uchun SIAT to'plami ko'rsatilmagan", ErrNotFound, code)
		}
		if err != nil {
			return Evidence{}, err
		}
	}
	d, err := s.siat.Fetch(ctx, dataset, "")
	if err != nil {
		return Evidence{}, err
	}
	sc, err := scope(ctx, s.db)
	if err != nil {
		return Evidence{}, err
	}
	cur, err := current(ctx, s.db, code)
	if err != nil {
		return Evidence{}, err
	}
	ev := compare(d, cur, sc)
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ref.siat_binding AS b (indicator, dataset, evidence, checked_at) VALUES ($1, $2, $3, now())
			ON CONFLICT (indicator) DO UPDATE SET evidence = EXCLUDED.evidence, checked_at = now(), dataset = EXCLUDED.dataset,
				status       = CASE WHEN b.dataset = EXCLUDED.dataset THEN b.status ELSE 'proposed' END,
				confirmed_by = CASE WHEN b.dataset = EXCLUDED.dataset THEN b.confirmed_by END,
				confirmed_at = CASE WHEN b.dataset = EXCLUDED.dataset THEN b.confirmed_at END,
				etag         = CASE WHEN b.dataset = EXCLUDED.dataset THEN b.etag END`, code, dataset, ev); err != nil {
			return err
		}
		return audit.Record(ctx, tx, event(actor, "siat.check", "indicator", code, map[string]any{
			"dataset": dataset, "compared": ev.Compared, "same": ev.Same}))
	})
	return ev, err
}

// Confirm bog'lanishni tasdiqlaydi. dataset operator ko'rgan to'plam raqami: orada boshqa
// operator uni almashtirgan bo'lsa, tasdiq qabul qilinmaydi.
func (s *Service) Confirm(ctx context.Context, code string, dataset int, actor *Actor) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var cur int
		var status string
		var checked bool
		err := tx.QueryRow(ctx, `
			SELECT dataset, status, evidence IS NOT NULL FROM ref.siat_binding WHERE indicator = $1 FOR UPDATE`, code).
			Scan(&cur, &status, &checked)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("%w: %s uchun bog'lanish yo'q", ErrNotFound, code)
		case err != nil:
			return err
		case cur != dataset:
			return fmt.Errorf("%w: taklif qilingan to'plam %d, tasdiqlanayotgani %d", ErrConflict, cur, dataset)
		case !checked:
			return fmt.Errorf("%w: avval to'plam bazadagi qiymatlar bilan solishtirilishi kerak", ErrConflict)
		case status == "confirmed":
			return fmt.Errorf("%w: bog'lanish allaqachon tasdiqlangan", ErrConflict)
		}
		if _, err := tx.Exec(ctx, `UPDATE ref.siat_binding SET status = 'confirmed', confirmed_by = $2, confirmed_at = now()
			WHERE indicator = $1`, code, actor.id()); err != nil {
			return err
		}
		return audit.Record(ctx, tx, event(actor, "siat.confirm", "indicator", code, map[string]any{"dataset": dataset}))
	})
}

// Summary — bitta sinxronlash natijasi.
type Summary struct {
	StartedAt   time.Time         `json:"started_at"`
	FinishedAt  time.Time         `json:"finished_at"`
	Checked     int               `json:"checked"`
	NotModified int               `json:"not_modified"`
	Loaded      int               `json:"loaded"`
	Failed      int               `json:"failed"`
	Aborted     bool              `json:"aborted"` // manba javob bermagani uchun to'xtatilgan
	Totals      quality.Counts    `json:"totals"`
	Findings    int               `json:"findings"`
	Errors      map[string]string `json:"errors,omitempty"`
}

// State — sinxronlash holati (interfeys uchun).
func (s *Service) State() (running bool, last *Summary) {
	return s.running.Load(), s.last.Load()
}

// SyncOptions — qaysi indikatorlar (bo'sh — hammasi) va manba yangilanmagan bo'lsa ham yuklash.
type SyncOptions struct {
	Indicators []string
	Force      bool
}

// Sync tasdiqlangan bog'lanishlar bo'yicha SIAT dan yuklaydi. Manba yangilanmagan bo'lsa
// (ETag), to'plam qayta yuklanmaydi. Bitta to'plamdagi xato qolganlarini to'xtatmaydi;
// bazadagi oxirgi qiymatlar o'zgarishsiz qoladi.
func (s *Service) Sync(ctx context.Context, opt SyncOptions, actor *Actor) (Summary, error) {
	sum := Summary{StartedAt: s.now(), Errors: map[string]string{}}
	if !s.running.CompareAndSwap(false, true) {
		return sum, ErrBusy
	}
	defer s.running.Store(false)
	conn, err := s.db.Acquire(ctx)
	if err != nil {
		return sum, err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, syncLock).Scan(&locked); err != nil {
		return sum, err
	}
	if !locked {
		return sum, ErrBusy
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, syncLock)
	}()

	rows, err := conn.Query(ctx, `
		SELECT indicator, dataset, CASE WHEN $2 THEN '' ELSE coalesce(etag, '') END FROM ref.siat_binding
		WHERE status = 'confirmed' AND (cardinality($1::text[]) = 0 OR indicator = ANY($1)) ORDER BY indicator`,
		append([]string{}, opt.Indicators...), opt.Force)
	if err != nil {
		return sum, err
	}
	type job struct {
		Code    string
		Dataset int
		ETag    string
	}
	jobs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[job])
	if err != nil {
		return sum, err
	}

	failures := 0
	for i, j := range jobs {
		if i > 0 {
			select {
			case <-ctx.Done():
				return sum, ctx.Err()
			case <-time.After(s.pause):
			}
		}
		sum.Checked++
		started := s.now()
		d, err := s.siat.Fetch(ctx, j.Dataset, j.ETag)
		var p quality.Plan
		if err == nil {
			failures = 0 // manba javob berdi
			if d != nil {
				p, err = s.load(ctx, j.Code, d, started, actor)
			}
		} else {
			failures++
		}
		switch {
		case err != nil:
			if ctx.Err() != nil {
				return sum, ctx.Err()
			}
			sum.Failed++
			sum.Errors[j.Code] = err.Error()
			s.recordFailure(ctx, j.Code, j.Dataset, started, actor, err)
		case d == nil:
			sum.NotModified++
			if _, err := s.db.Exec(ctx, `UPDATE ref.siat_binding SET checked_at = now() WHERE indicator = $1`, j.Code); err != nil {
				return sum, err
			}
		default:
			sum.Loaded++
			sum.Findings += len(p.Findings)
			addCounts(&sum.Totals, p.Counts)
		}
		if failures >= maxFailures {
			sum.Aborted = true
			break
		}
	}
	sum.FinishedAt = s.now()
	s.last.Store(&sum)
	s.log.Info("SIAT sinxronlash", "checked", sum.Checked, "loaded", sum.Loaded, "not_modified", sum.NotModified,
		"failed", sum.Failed, "updated", sum.Totals.Updated, "inserted", sum.Totals.Inserted, "findings", sum.Findings)
	return sum, audit.RecordStandalone(ctx, s.db, event(actor, "ingest.siat", "source", siatSource, map[string]any{
		"checked": sum.Checked, "loaded": sum.Loaded, "failed": sum.Failed,
		"inserted": sum.Totals.Inserted, "updated": sum.Totals.Updated, "quarantined": sum.Totals.Quarantined}))
}

func (s *Service) load(ctx context.Context, code string, d *Dataset, started time.Time, actor *Actor) (quality.Plan, error) {
	var p quality.Plan
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockIndicator(ctx, tx, code); err != nil {
			return err
		}
		ind, err := indicator(ctx, tx, code)
		if err != nil {
			return err
		}
		sc, err := scope(ctx, tx)
		if err != nil {
			return err
		}
		cur, err := current(ctx, tx, code)
		if err != nil {
			return err
		}
		p = quality.PlanBatch(ind, cur, quality.Batch{Rows: d.Rows, National: d.National, MaxYear: started.Year()}, sc)
		id, err := s.apply(ctx, tx, source{code: siatSource, kind: "api", dataset: strconv.Itoa(d.ID), actor: actor, started: started}, code, p)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO obs.raw_payload (ingest_id, dataset, sha256, body) VALUES ($1, $2, $3, $4)`,
			id, strconv.Itoa(d.ID), d.SHA256, d.body); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE ref.siat_binding SET etag = nullif($3, ''), checked_at = now(), loaded_at = now()
			WHERE indicator = $1 AND dataset = $2 AND status = 'confirmed'`, code, d.ID, d.ETag)
		if err == nil && tag.RowsAffected() == 0 {
			err = fmt.Errorf("%w: bog'lanish yuklash paytida o'zgartirildi", ErrConflict)
		}
		return err
	})
	return p, err
}

func (s *Service) recordFailure(ctx context.Context, code string, dataset int, started time.Time, actor *Actor, cause error) {
	if _, err := s.db.Exec(ctx, `
		INSERT INTO obs.ingest (source_code, kind, status, message, created_by, started_at, finished_at, indicator, dataset)
		VALUES ($1, 'api', 'failed', $2, $3, $4, clock_timestamp(), $5, $6)`,
		siatSource, cause.Error(), actor.id(), started, code, strconv.Itoa(dataset)); err != nil {
		s.log.Error("yuklash jurnali", "indicator", code, "err", err)
	}
}

func addCounts(t *quality.Counts, c quality.Counts) {
	t.Read += c.Read
	t.Inserted += c.Inserted
	t.Updated += c.Updated
	t.Unchanged += c.Unchanged
	t.Protected += c.Protected
	t.Rejected += c.Rejected
	t.Quarantined += c.Quarantined
}

// Schedule sinxronlashni belgilangan oraliqda takrorlaydi (ctx tugaguncha).
func (s *Service) Schedule(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.Sync(ctx, SyncOptions{}, nil); err != nil && ctx.Err() == nil {
				s.log.Error("rejali sinxronlash", "err", err)
			}
		}
	}
}
