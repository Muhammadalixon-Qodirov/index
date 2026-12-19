package legal

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// syncLock bir vaqtda bitta tekshiruv bajarilishini kafolatlaydi (bir nechta server bo'lsa ham).
const syncLock int64 = 0x4c455855 // "LEXU"

const (
	// recheckDays — yuborilgan hujjat matni shuncha kun ichida bir marta qayta solishtiriladi.
	recheckDays = 7
	// maxFailures — shuncha xatodan keyin manba ishlamayapti deb hisoblanadi.
	maxFailures = 5
	// remindDays — muddatga shuncha kun qolganda eslatma beriladi.
	remindDays = 7
	// unreadDays — yuborilganidan shuncha kun o'tib ham tanishilmagan hujjat eslatiladi.
	unreadDays = 3
)

// SyncSummary — oxirgi tekshiruv natijasi.
type SyncSummary struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Announced  int       `json:"announced"` // lentadagi kuzatiladigan turdagi hujjatlar
	Added      int       `json:"added"`
	Changed    int       `json:"changed"`
	Waiting    int       `json:"waiting"` // matni hali chiqmagan
	Failed     int       `json:"failed"`
	Error      string    `json:"error,omitempty"`
}

// State joriy va oxirgi tekshiruv holati.
func (s *Service) State() (bool, *SyncSummary) { return s.running.Load(), s.last.Load() }

// Sync lex.uz lentasidagi yangi hujjatlarni oladi, matni kutilayotganlarini qayta so'raydi va
// yuborilgan hujjatlar matni o'zgarmaganini tekshiradi. Topshiriqlar hech kimga yuborilmaydi.
func (s *Service) Sync(ctx context.Context, a *Actor) (SyncSummary, error) {
	if !s.running.CompareAndSwap(false, true) {
		return SyncSummary{}, ErrBusy
	}
	defer s.running.Store(false)
	conn, err := s.db.Acquire(ctx)
	if err != nil {
		return SyncSummary{}, err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, syncLock).Scan(&locked); err != nil {
		return SyncSummary{}, err
	}
	if !locked {
		return SyncSummary{}, ErrBusy
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, syncLock)
	}()

	sum := SyncSummary{StartedAt: s.now()}
	err = s.sync(ctx, &sum)
	sum.FinishedAt = s.now()
	if err != nil {
		sum.Error = err.Error()
	}
	s.last.Store(&sum)
	if ctx.Err() != nil {
		return sum, ctx.Err()
	}
	if rerr := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		return record(ctx, tx, a, "document.sync", "legal_document", 0, map[string]any{"announced": sum.Announced,
			"added": sum.Added, "changed": sum.Changed, "waiting": sum.Waiting, "failed": sum.Failed, "error": sum.Error})
	}); rerr != nil {
		return sum, rerr
	}
	s.log.Info("lex.uz tekshirildi", "announced", sum.Announced, "added", sum.Added, "changed", sum.Changed,
		"waiting", sum.Waiting, "failed", sum.Failed)
	return sum, err
}

func (s *Service) sync(ctx context.Context, sum *SyncSummary) error {
	x, err := LoadExtractor(ctx, s.db)
	if err != nil {
		return err
	}
	feed, err := s.client.Feed(ctx)
	if err != nil {
		return err
	}
	sum.Announced = len(feed)
	known := map[int64]bool{}
	rows, err := s.db.Query(ctx, `SELECT lex_id FROM legal.document`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range ids {
		known[id] = true
	}
	var queue []int64
	for _, f := range feed {
		if !known[f.LexID] {
			known[f.LexID] = true
			queue = append(queue, f.LexID)
		}
	}
	rows, err = s.db.Query(ctx, `SELECT lex_id FROM legal.document
		WHERE status = 'no_text' OR (status = 'sent' AND checked_at < $1) ORDER BY adopted DESC`, s.now().AddDate(0, 0, -recheckDays))
	if err != nil {
		return err
	}
	again, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range append(queue, again...) {
		if err := s.client.wait(ctx); err != nil {
			return err
		}
		_, out, text, err := s.fetch(ctx, x, id)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, ErrUnsupported):
			continue
		case err != nil:
			s.log.Warn("lex.uz hujjati", "lex_id", id, "err", err)
			if sum.Failed++; sum.Failed >= maxFailures {
				return fmt.Errorf("%w: juda ko'p xato", ErrUpstream)
			}
			continue
		}
		switch out {
		case Added:
			sum.Added++
		case Changed:
			sum.Changed++
		}
		if !text {
			sum.Waiting++
		}
	}
	return nil
}

func (s *Service) fetch(ctx context.Context, x *Extractor, lexID int64) (id int64, out Outcome, text bool, err error) {
	d, err := s.client.Document(ctx, lexID)
	if err != nil {
		return 0, "", false, err
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		id, out, err = Save(ctx, tx, x, d)
		return err
	})
	return id, out, len(d.Paragraphs) > 0, err
}

var lexLinkRe = regexp.MustCompile(`^(?:https?://)?(?:www\.)?lex\.uz/(?:[a-z]{2}/)?docs/(-?\d{1,12})(?:[#?].*)?$`)

// Add hujjatni lex.uz havolasi bo'yicha qo'shadi (lentadan chiqib ketgan eski hujjatlar uchun).
func (s *Service) Add(ctx context.Context, link string, a *Actor) (int64, Outcome, error) {
	m := lexLinkRe.FindStringSubmatch(strings.TrimSpace(link))
	if m == nil {
		return 0, "", fmt.Errorf("%w: lex.uz havolasi kutilgan, masalan https://lex.uz/uz/docs/-8263817", ErrInvalid)
	}
	lexID, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("%w: hujjat raqami", ErrInvalid)
	}
	x, err := LoadExtractor(ctx, s.db)
	if err != nil {
		return 0, "", err
	}
	id, out, _, err := s.fetch(ctx, x, lexID)
	if err != nil {
		return 0, "", err
	}
	return id, out, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		return record(ctx, tx, a, "document.add", "legal_document", id, map[string]any{"lex_id": lexID, "outcome": string(out)})
	})
}

// Remind eslatmalarni ochadi: muddati yaqin topshiriq (faqat o'z idorasi ijrochi bo'lganlarga) va
// yuborilganiga bir necha kun bo'lib ham tanishilmagan hujjat. Har biri bir marta eslatiladi.
func (s *Service) Remind(ctx context.Context) (int, error) {
	now := s.now()
	today := now.Format(time.DateOnly)
	due, err := s.db.Exec(ctx, `
		INSERT INTO legal.notice (user_id, document, task, kind, revision, created_at)
		SELECT u.user_id, u.document, u.task, 'due', d.revision, $3
		FROM legal.user_task u JOIN legal.task t ON t.id = u.task JOIN legal.document d ON d.id = u.document
		WHERE u.own AND t.deadline BETWEEN $1::date AND $1::date + $2::int
		ON CONFLICT DO NOTHING`, today, remindDays, now)
	if err != nil {
		return 0, err
	}
	unread, err := s.db.Exec(ctx, `
		INSERT INTO legal.notice (user_id, document, kind, revision, created_at)
		SELECT DISTINCT u.user_id, u.document, 'unread', d.revision, $2::timestamptz
		FROM legal.user_task u JOIN legal.document d ON d.id = u.document
		WHERE d.decided_at < $1 AND NOT EXISTS (SELECT 1 FROM legal.receipt r WHERE r.document = d.id
			AND r.user_id = u.user_id AND r.revision = d.revision AND r.acked_at IS NOT NULL)
		ON CONFLICT DO NOTHING`, now.AddDate(0, 0, -unreadDays), now)
	if err != nil {
		return 0, err
	}
	return int(due.RowsAffected() + unread.RowsAffected()), nil
}

// Schedule kunlik ishlarni bajaradi: eslatmalar va pochta har soatda, lex.uz tekshiruvi har every da
// (0 — o'chirilgan).
func (s *Service) Schedule(ctx context.Context, every time.Duration) {
	routine := func() {
		if n, err := s.Remind(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("eslatmalar", "err", err)
		} else if n > 0 {
			s.log.Info("eslatmalar ochildi", "count", n)
		}
		if _, err := s.Deliver(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("xabarnoma pochtasi", "err", err)
		}
	}
	routine()
	hourly := time.NewTicker(time.Hour)
	defer hourly.Stop()
	var sync <-chan time.Time
	if every > 0 {
		t := time.NewTicker(every)
		defer t.Stop()
		sync = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-hourly.C:
			routine()
		case <-sync:
			if _, err := s.Sync(ctx, nil); err != nil && ctx.Err() == nil {
				s.log.Error("lex.uz tekshiruvi", "err", err)
			}
		}
	}
}
