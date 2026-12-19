package legal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
)

var (
	ErrNotFound = errors.New("topilmadi")
	ErrStatus   = errors.New("hujjatning joriy holatida bajarib bo'lmaydi")
	ErrInvalid  = errors.New("ma'lumot yaroqsiz")
	ErrBusy     = errors.New("lex.uz tekshiruvi allaqachon bajarilmoqda")
)

// Actor — amalni bajargan foydalanuvchi (nil — tizim).
type Actor struct {
	UserID   int64
	FullName string
	Role     string
	IP       string
}

func (a *Actor) id() *int64 {
	if a == nil {
		return nil
	}
	return &a.UserID
}

func record(ctx context.Context, tx pgx.Tx, a *Actor, action, otype string, oid int64, details map[string]any) error {
	e := audit.Event{Action: action, ObjectType: otype, ObjectID: strconv.FormatInt(oid, 10), Details: details}
	if a != nil {
		e.ActorID, e.ActorRole, e.IP = &a.UserID, a.Role, a.IP
	}
	return audit.Record(ctx, tx, e)
}

// Service — hujjatlarni olish, tekshirish, yuborish va nazorat qilish.
type Service struct {
	db      *pgxpool.Pool
	log     *slog.Logger
	client  *Client
	signer  sign.Signer
	mailer  Mailer // nil — elektron pochta sozlanmagan
	now     func() time.Time
	running atomic.Bool
	last    atomic.Pointer[SyncSummary]
}

func NewService(db *pgxpool.Pool, log *slog.Logger, client *Client, signer sign.Signer, mailer Mailer) *Service {
	return &Service{db: db, log: log, client: client, signer: signer, mailer: mailer, now: time.Now}
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// LoadExtractor ajratgichni bazadagi reyestrlardan yasaydi.
func LoadExtractor(ctx context.Context, q querier) (*Extractor, error) {
	var r Registry
	rows, err := q.Query(ctx, `SELECT code, name_uz, aliases FROM legal.executor WHERE region IS NULL AND code <> $1 ORDER BY sort`, AllKhokimiyats)
	if err != nil {
		return nil, err
	}
	if r.Executors, err = pgx.CollectRows(rows, pgx.RowToStructByPos[RegistryExecutor]); err != nil {
		return nil, err
	}
	for _, t := range []struct {
		sql string
		dst *[]RegistryRegion
	}{
		{`SELECT soato, name_uz FROM ref.region ORDER BY sort`, &r.Regions},
		{`SELECT region, name_uz FROM ref.district ORDER BY code`, &r.Districts},
	} {
		if rows, err = q.Query(ctx, t.sql); err != nil {
			return nil, err
		}
		if *t.dst, err = pgx.CollectRows(rows, pgx.RowToStructByPos[RegistryRegion]); err != nil {
			return nil, err
		}
	}
	if rows, err = q.Query(ctx, `SELECT k.direction, k.words FROM legal.direction_keyword k
		JOIN ref.direction d ON d.code = k.direction ORDER BY d.sort`); err != nil {
		return nil, err
	}
	if r.Directions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[RegistryDirection]); err != nil {
		return nil, err
	}
	if len(r.Executors) == 0 {
		return nil, errors.New("ijrochilar reyestri bo'sh: avval boshlang'ich paketni yuklang")
	}
	return NewExtractor(r), nil
}

// Outcome — hujjatni bazaga yozish natijasi.
type Outcome string

const (
	Added     Outcome = "added"
	Changed   Outcome = "changed"
	Unchanged Outcome = "unchanged"
)

// Save hujjatni yozadi va topshiriqlarini ajratadi. Matni o'zgargan hujjat qayta tekshiruvga
// qaytadi: tahrir raqami oshadi va oldingi «tanishdim» belgilari yangi tahrirga tegishli bo'lmaydi.
// «Aloqasi yo'q» deb belgilangan hujjat matni o'zgarsa ham shunday qoladi.
func Save(ctx context.Context, tx pgx.Tx, x *Extractor, d *Document) (int64, Outcome, error) {
	var id int64
	var status string
	var hash *string
	err := tx.QueryRow(ctx, `SELECT id, status::text, content_hash FROM legal.document WHERE lex_id = $1 FOR UPDATE`, d.LexID).
		Scan(&id, &status, &hash)
	isNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !isNew {
		return 0, "", err
	}
	if len(d.Paragraphs) == 0 {
		if !isNew {
			_, err = tx.Exec(ctx, `UPDATE legal.document SET checked_at = now() WHERE id = $1`, id)
			return id, Unchanged, err
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO legal.document (lex_id, kind, number, title, adopted, effective, status)
			VALUES ($1, $2, $3, $4, $5::date, nullif($6, '')::date, 'no_text') RETURNING id`,
			d.LexID, string(d.Kind), d.Number, d.Title, d.Adopted, d.Effective).Scan(&id)
		return id, Added, err
	}
	sum := d.Hash()
	outcome := Changed
	switch {
	case isNew:
		outcome = Added
		err = tx.QueryRow(ctx, `
			INSERT INTO legal.document (lex_id, kind, number, title, adopted, effective, status, content_hash)
			VALUES ($1, $2, $3, $4, $5::date, nullif($6, '')::date, 'new', $7) RETURNING id`,
			d.LexID, string(d.Kind), d.Number, d.Title, d.Adopted, d.Effective, sum).Scan(&id)
	case hash != nil && *hash == sum:
		_, err = tx.Exec(ctx, `UPDATE legal.document SET checked_at = now() WHERE id = $1`, id)
		return id, Unchanged, err
	default:
		_, err = tx.Exec(ctx, `
			UPDATE legal.document SET title = $2, effective = nullif($3, '')::date, content_hash = $4, checked_at = now(),
				revision = revision + (content_hash IS NOT NULL)::int,
				status = CASE WHEN status = 'irrelevant' THEN status ELSE 'new' END
			WHERE id = $1`, id, d.Title, d.Effective, sum)
	}
	if err != nil {
		return 0, "", err
	}
	// Topshiriqlar abzasga bog'langan: ON DELETE CASCADE ularni ham tozalaydi.
	if _, err := tx.Exec(ctx, `DELETE FROM legal.paragraph WHERE document = $1`, id); err != nil {
		return 0, "", err
	}
	rows := make([][]any, len(d.Paragraphs))
	for i, p := range d.Paragraphs {
		rows[i] = []any{id, int16(i), p.LexID, p.Heading, p.Text}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"legal", "paragraph"},
		[]string{"document", "idx", "lex_id", "heading", "body"}, pgx.CopyFromRows(rows)); err != nil {
		return 0, "", err
	}
	for _, t := range x.Extract(d) {
		if err := saveTask(ctx, tx, id, t); err != nil {
			return 0, "", fmt.Errorf("%s-son, %s-band: %w", d.Number, t.Clause, err)
		}
	}
	return id, outcome, nil
}

func saveTask(ctx context.Context, tx pgx.Tx, document int64, t Task) error {
	var text, kind, date *string
	if t.Deadline != nil {
		text, kind = &t.Deadline.Text, &t.Deadline.Kind
		if t.Deadline.Date != "" {
			date = &t.Deadline.Date
		}
	}
	if t.Details == nil {
		t.Details = []string{}
	}
	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO legal.task (document, paragraph, clause, context, body, details, deadline, deadline_text,
			deadline_kind, funding, direction, all_regions)
		VALUES ($1, $2, $3, $4, $5, $6, $7::text::date, $8, $9, nullif($10, ''), nullif($11, ''), $12) RETURNING id`,
		document, t.Paragraph, t.Clause, t.Context, t.Text, t.Details, date, text, kind, t.Funding, t.Direction, t.AllRegions).
		Scan(&id); err != nil {
		return err
	}
	if err := saveExecutors(ctx, tx, id, t.Executors); err != nil {
		return err
	}
	return saveRegions(ctx, tx, id, t.Regions)
}

func saveExecutors(ctx context.Context, tx pgx.Tx, task int64, es []Executor) error {
	for i, e := range es {
		if _, err := tx.Exec(ctx, `INSERT INTO legal.task_executor (task, sort, executor, name, lead)
			VALUES ($1, $2, nullif($3, ''), $4, $5)`, task, i, e.Code, e.Name, e.Lead); err != nil {
			return err
		}
	}
	return nil
}

func saveRegions(ctx context.Context, tx pgx.Tx, task int64, regions []int) error {
	_, err := tx.Exec(ctx, `INSERT INTO legal.task_region (task, region) SELECT $1, unnest($2::int[])`, task, regions)
	return err
}
