package legal

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
)

// lock hujjatni o'zgartirish uchun qulflaydi va joriy holatini qaytaradi.
func lock(ctx context.Context, tx pgx.Tx, id int64) (status string, revision int, err error) {
	err = tx.QueryRow(ctx, `SELECT status::text, revision FROM legal.document WHERE id = $1 FOR UPDATE`, id).Scan(&status, &revision)
	if errors.Is(err, pgx.ErrNoRows) {
		err = fmt.Errorf("hujjat %w", ErrNotFound)
	}
	return status, revision, err
}

// Send tekshirilgan hujjatni mas'ullarga yuboradi: har bir tegishli foydalanuvchiga xabarnoma ochiladi.
func (s *Service) Send(ctx context.Context, id int64, a *Actor) (recipients int, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		status, revision, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != "new" {
			return ErrStatus
		}
		var tasks int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM legal.task WHERE document = $1 AND active`, id).Scan(&tasks); err != nil {
			return err
		}
		if tasks == 0 {
			return fmt.Errorf("%w: hujjatda faol topshiriq yo'q", ErrInvalid)
		}
		if _, err := tx.Exec(ctx, `UPDATE legal.document SET status = 'sent', decided_at = $2, decided_by = $3, note = NULL WHERE id = $1`,
			id, s.now(), a.id()); err != nil {
			return err
		}
		kind := "new"
		if revision > 1 {
			kind = "changed"
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO legal.notice (user_id, document, kind, revision, created_at)
			SELECT DISTINCT user_id, document, $2, $3::int, $4::timestamptz FROM legal.user_task WHERE document = $1
			ON CONFLICT DO NOTHING`, id, kind, revision, s.now())
		if err != nil {
			return err
		}
		recipients = int(tag.RowsAffected())
		return record(ctx, tx, a, "document.send", "legal_document", id,
			map[string]any{"recipients": recipients, "tasks": tasks, "revision": revision})
	})
	return recipients, err
}

// Dismiss hujjatni «INDEX ga aloqasi yo'q» deb belgilaydi.
func (s *Service) Dismiss(ctx context.Context, id int64, reason string, a *Actor) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 500 {
		return fmt.Errorf("%w: sababni yozing (500 belgigacha)", ErrInvalid)
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		status, _, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != "new" && status != "no_text" {
			return ErrStatus
		}
		if _, err := tx.Exec(ctx, `UPDATE legal.document SET status = 'irrelevant', decided_at = $2, decided_by = $3, note = $4 WHERE id = $1`,
			id, s.now(), a.id(), reason); err != nil {
			return err
		}
		return record(ctx, tx, a, "document.dismiss", "legal_document", id, map[string]any{"reason": reason})
	})
}

// Reopen hujjatni qayta tekshiruvga qaytaradi. Yuborilgan hujjat tuzatilguncha oluvchilardan yashiriladi;
// shu tahrir bo'yicha «tanishdim» belgilari saqlanadi.
func (s *Service) Reopen(ctx context.Context, id int64, a *Actor) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		status, _, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if status != "sent" && status != "irrelevant" {
			return ErrStatus
		}
		if _, err := tx.Exec(ctx, `UPDATE legal.document SET decided_at = NULL, decided_by = NULL, note = NULL,
			status = CASE WHEN content_hash IS NULL THEN 'no_text' ELSE 'new' END::legal.document_status WHERE id = $1`, id); err != nil {
			return err
		}
		return record(ctx, tx, a, "document.reopen", "legal_document", id, map[string]any{"from": status})
	})
}

// TaskEdit — operator kiritadigan tuzatish. Hujjat matni o'zgartirilmaydi: faqat ajratilgan ma'lumot.
type TaskEdit struct {
	Active     bool     `json:"active"`
	Lead       []string `json:"lead"` // ijrochilar kodi
	Co         []string `json:"co"`
	Deadline   string   `json:"deadline"` // YYYY-MM-DD yoki bo'sh
	Direction  string   `json:"direction"`
	Regions    []int    `json:"regions"`
	AllRegions bool     `json:"all_regions"`
}

// EditTask topshiriqni tuzatadi. Reyestrda yo'q (nomi matndan olingan) ijrochilar saqlanib qoladi.
func (s *Service) EditTask(ctx context.Context, id int64, e TaskEdit, a *Actor) error {
	if e.Deadline != "" {
		if _, err := time.Parse(time.DateOnly, e.Deadline); err != nil {
			return fmt.Errorf("%w: muddat YYYY-MM-DD ko'rinishida bo'lishi kerak", ErrInvalid)
		}
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var document int64
		err := tx.QueryRow(ctx, `SELECT document FROM legal.task WHERE id = $1`, id).Scan(&document)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("topshiriq %w", ErrNotFound)
		}
		if err != nil {
			return err
		}
		status, _, err := lock(ctx, tx, document)
		if err != nil {
			return err
		}
		if status != "new" {
			return ErrStatus
		}
		if _, err := tx.Exec(ctx, `
			UPDATE legal.task SET active = $2, direction = nullif($4, ''), all_regions = $5, edited_by = $6, edited_at = $7,
				deadline_kind = CASE WHEN $3 = '' THEN CASE WHEN deadline_kind = 'recurring' THEN deadline_kind END
					WHEN deadline = $3::date THEN deadline_kind ELSE 'date' END,
				deadline_text = CASE WHEN $3 = '' AND deadline_kind IS DISTINCT FROM 'recurring' THEN NULL ELSE deadline_text END,
				deadline = nullif($3, '')::date
			WHERE id = $1`, id, e.Active, e.Deadline, e.Direction, e.AllRegions, a.id(), s.now()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM legal.task_region WHERE task = $1`, id); err != nil {
			return err
		}
		slices.Sort(e.Regions)
		if err := saveRegions(ctx, tx, id, slices.Compact(e.Regions)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM legal.task_executor WHERE task = $1 AND executor IS NOT NULL`, id); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, g := range []struct {
			codes []string
			lead  bool
		}{{e.Lead, true}, {e.Co, false}} {
			for _, code := range g.codes {
				if seen[code] {
					continue
				}
				seen[code] = true
				tag, err := tx.Exec(ctx, `
					INSERT INTO legal.task_executor (task, sort, executor, name, lead)
					SELECT $1, coalesce((SELECT max(sort) + 1 FROM legal.task_executor WHERE task = $1), 0), code, name_uz, $3
					FROM legal.executor WHERE code = $2`, id, code, g.lead)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 0 {
					return fmt.Errorf("%w: ijrochi %q reyestrda yo'q", ErrInvalid, code)
				}
			}
		}
		return record(ctx, tx, a, "document.task_edit", "legal_task", id, map[string]any{"document": document,
			"active": e.Active, "lead": e.Lead, "co": e.Co, "deadline": e.Deadline, "direction": e.Direction,
			"regions": e.Regions, "all_regions": e.AllRegions})
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return fmt.Errorf("%w: hudud yoki yo'nalish kodi noto'g'ri", ErrInvalid)
	}
	return err
}

// recipient foydalanuvchi hujjat oluvchisi ekanini tekshiradi va joriy tahrirni qaytaradi.
func recipient(ctx context.Context, q querier, document, user int64) (revision int, hash string, err error) {
	err = q.QueryRow(ctx, `SELECT d.revision, d.content_hash FROM legal.document d
		WHERE d.id = $1 AND EXISTS (SELECT 1 FROM legal.user_task t WHERE t.document = d.id AND t.user_id = $2)`, document, user).
		Scan(&revision, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		err = fmt.Errorf("hujjat %w", ErrNotFound)
	}
	return revision, hash, err
}

// Open oluvchi hujjatni ochganini yozadi («tanishdim» dan alohida).
func (s *Service) Open(ctx context.Context, document, user int64) error {
	revision, _, err := recipient(ctx, s.db, document, user)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO legal.receipt (document, user_id, revision, opened_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING`, document, user, revision, s.now())
	return err
}

// Ack «tanishdim» belgisini qo'yadi. signed bo'lsa, belgi elektron imzo bilan tasdiqlanadi:
// imzolanadigan xesh hujjat matni xeshini o'z ichiga oladi.
func (s *Service) Ack(ctx context.Context, document int64, signed bool, a *Actor) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		status, _, err := lock(ctx, tx, document)
		if err != nil {
			return err
		}
		if status != "sent" {
			return fmt.Errorf("hujjat %w", ErrNotFound)
		}
		revision, hash, err := recipient(ctx, tx, document, a.UserID)
		if err != nil {
			return err
		}
		var done bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM legal.receipt WHERE document = $1 AND user_id = $2
			AND revision = $3 AND acked_at IS NOT NULL)`, document, a.UserID, revision).Scan(&done); err != nil || done {
			return err
		}
		var signature *int64
		oid := strconv.FormatInt(document, 10)
		if signed {
			payload := sign.PayloadHash("legal_document", oid, strconv.Itoa(revision), hash)
			id, err := sign.Store(ctx, tx, s.signer, sign.Subject{UserID: a.UserID, FullName: a.FullName}, "legal_document", oid, payload)
			if err != nil {
				return err
			}
			signature = &id
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO legal.receipt (document, user_id, revision, opened_at, acked_at, signature_id) VALUES ($1, $2, $3, $4, $4, $5)
			ON CONFLICT (document, user_id, revision) DO UPDATE SET acked_at = EXCLUDED.acked_at, signature_id = EXCLUDED.signature_id`,
			document, a.UserID, revision, s.now(), signature); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE legal.notice SET read_at = $3 WHERE document = $1 AND user_id = $2 AND task IS NULL AND read_at IS NULL`,
			document, a.UserID, s.now()); err != nil {
			return err
		}
		details := map[string]any{"revision": revision, "signed": signed}
		if signature != nil {
			payload := sign.PayloadHash("legal_document", oid, strconv.Itoa(revision), hash)
			details["signature_id"], details["payload"] = *signature, hex.EncodeToString(payload)
		}
		return record(ctx, tx, a, "document.ack", "legal_document", document, details)
	})
}
