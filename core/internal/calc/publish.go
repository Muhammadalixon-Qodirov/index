package calc

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
)

var (
	ErrNotFound    = errors.New("hisob sikli topilmadi")
	ErrWrongStatus = errors.New("sikl bu amal uchun mos holatda emas")
)

// Actor — amalni bajaruvchi (audit va imzo uchun).
type Actor struct {
	UserID   int64
	FullName string
	Role     string
	IP       string
}

// RunPayloadHash — sikl uchun imzolanadigan xesh: identifikator, metodologiya, kompas va kirish xeshi.
func RunPayloadHash(id int64, methodology, compass, inputHash string) []byte {
	return sign.PayloadHash("calc.run", strconv.FormatInt(id, 10), methodology, compass, inputHash)
}

// Publish muvaffaqiyatli siklni rasmiy natija sifatida e'lon qiladi. Shu metodologiyaning
// oldingi rasmiy natijasi 'withdrawn' holatiga o'tadi (tarix saqlanadi).
func Publish(ctx context.Context, db *pgxpool.Pool, signer sign.Signer, runID int64, a Actor) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var status, methodology, compass string
		var hash *string
		err := tx.QueryRow(ctx, `SELECT status::text, methodology, compass, input_hash FROM calc.run WHERE id = $1 FOR UPDATE`,
			runID).Scan(&status, &methodology, &compass, &hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "succeeded" || hash == nil {
			return fmt.Errorf("%w: %s (faqat muvaffaqiyatli sikl e'lon qilinadi)", ErrWrongStatus, status)
		}
		sigID, err := sign.Store(ctx, tx, signer, sign.Subject{UserID: a.UserID, FullName: a.FullName},
			"calc.run", strconv.FormatInt(runID, 10), RunPayloadHash(runID, methodology, compass, *hash))
		if err != nil {
			return err
		}
		var previous *int64
		err = tx.QueryRow(ctx, `UPDATE calc.run SET status = 'withdrawn'
			WHERE methodology = $1 AND status = 'published' RETURNING id`, methodology).Scan(&previous)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE calc.run SET status = 'published', published_at = now(),
			published_by = $2, signature_id = $3 WHERE id = $1`, runID, a.UserID, sigID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &a.UserID, ActorRole: a.Role, Action: "run.publish",
			ObjectType: "calc.run", ObjectID: strconv.FormatInt(runID, 10), IP: a.IP,
			Details: map[string]any{"methodology": methodology, "input_hash": *hash, "signature_id": sigID, "superseded": previous}})
	})
}

// UseMethodology saytda ko'rinadigan versiyani tanlaydi. Versiyaning rasmiy e'lon qilingan natijasi
// bo'lishi shart: aks holda sayt natijasiz qolardi.
func UseMethodology(ctx context.Context, db *pgxpool.Pool, version string) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var published bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM calc.run WHERE methodology = $1 AND status = 'published')`,
			version).Scan(&published); err != nil {
			return err
		}
		if !published {
			return fmt.Errorf("%w: %q versiyaning rasmiy e'lon qilingan natijasi yo'q", ErrWrongStatus, version)
		}
		var previous *string
		if err := tx.QueryRow(ctx, `SELECT max(version) FROM ref.methodology_version WHERE is_current`).Scan(&previous); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE ref.methodology_version SET is_current = false WHERE is_current`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE ref.methodology_version SET is_current = true WHERE version = $1`, version); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{Action: "methodology.use", ObjectType: "ref.methodology_version", ObjectID: version,
			Details: map[string]any{"previous": previous}})
	})
}

// Withdraw rasmiy natijani qaytarib oladi (imzo bilan). Sabab majburiy.
func Withdraw(ctx context.Context, db *pgxpool.Pool, signer sign.Signer, runID int64, reason string, a Actor) error {
	if len([]rune(reason)) < 10 {
		return errors.New("qaytarib olish sababi kamida 10 belgi bo'lishi kerak")
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var status, methodology, compass string
		var hash *string
		err := tx.QueryRow(ctx, `SELECT status::text, methodology, compass, input_hash FROM calc.run WHERE id = $1 FOR UPDATE`,
			runID).Scan(&status, &methodology, &compass, &hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "published" {
			return fmt.Errorf("%w: %s (faqat rasmiy natija qaytarib olinadi)", ErrWrongStatus, status)
		}
		sigID, err := sign.Store(ctx, tx, signer, sign.Subject{UserID: a.UserID, FullName: a.FullName},
			"calc.run.withdraw", strconv.FormatInt(runID, 10),
			sign.PayloadHash("calc.run.withdraw", strconv.FormatInt(runID, 10), *hash, reason))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE calc.run SET status = 'withdrawn' WHERE id = $1`, runID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &a.UserID, ActorRole: a.Role, Action: "run.withdraw",
			ObjectType: "calc.run", ObjectID: strconv.FormatInt(runID, 10), IP: a.IP,
			Details: map[string]any{"methodology": methodology, "reason": reason, "signature_id": sigID}})
	})
}
