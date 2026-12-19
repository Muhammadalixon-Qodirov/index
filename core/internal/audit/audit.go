// Package audit o'zgarmas audit jurnalini yuritadi.
//
// Har bir yozuv o'zidan oldingi yozuvning xeshini o'z ichiga oladi (hash zanjiri):
//
//	hash = SHA-256(prev_hash ‖ at ‖ actor ‖ role ‖ action ‖ object ‖ ip ‖ details)
//
// Bazada UPDATE/DELETE/TRUNCATE trigger bilan taqiqlangan; trigger chetlab o'tilgan taqdirda
// ham (masalan, superuser tomonidan) Verify zanjir uzilgan joyni ko'rsatadi.
package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/netip"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// chainLockKey — zanjirga yozishni ketma-ketlashtiruvchi advisory lock.
const chainLockKey int64 = 0x41554449 // "AUDI"

type Event struct {
	ActorID    *int64
	ActorRole  string
	Action     string // masalan: auth.login, run.publish, user.create
	ObjectType string
	ObjectID   string
	IP         string
	Details    map[string]any
}

// Record hodisani joriy tranzaksiyada yozadi. Tranzaksiya bekor qilinsa, yozuv ham bekor bo'ladi.
func Record(ctx context.Context, tx pgx.Tx, e Event) error {
	if e.Action == "" || e.ObjectType == "" {
		return fmt.Errorf("audit: action va object_type majburiy")
	}
	details, err := canonical(e.Details)
	if err != nil {
		return fmt.Errorf("audit: details: %w", err)
	}
	var ip *netip.Addr
	if e.IP != "" {
		if a, err := netip.ParseAddr(e.IP); err == nil {
			ip = &a
		}
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, chainLockKey); err != nil {
		return err
	}
	var prev []byte
	err = tx.QueryRow(ctx, `SELECT hash FROM audit.event ORDER BY id DESC LIMIT 1`).Scan(&prev)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	h := digest(prev, at, e.ActorID, e.ActorRole, e.Action, e.ObjectType, e.ObjectID, ipString(ip), details)
	_, err = tx.Exec(ctx, `
		INSERT INTO audit.event (at, actor_id, actor_role, action, object_type, object_id, ip, details, prev_hash, hash)
		VALUES ($1, $2, nullif($3, ''), $4, $5, nullif($6, ''), $7, $8, $9, $10)`,
		at, e.ActorID, e.ActorRole, e.Action, e.ObjectType, e.ObjectID, ip, details, prev, h)
	return err
}

// RecordStandalone hodisani alohida tranzaksiyada yozadi (masalan, muvaffaqiyatsiz kirish urinishi).
func RecordStandalone(ctx context.Context, db *pgxpool.Pool, e Event) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return Record(ctx, tx, e) })
}

// VerifyResult — zanjir tekshiruvi natijasi.
type VerifyResult struct {
	Checked  int    `json:"checked"`
	Valid    bool   `json:"valid"`
	BrokenAt *int64 `json:"broken_at,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// Verify butun zanjirni boshidan tekshiradi.
func Verify(ctx context.Context, db *pgxpool.Pool) (VerifyResult, error) {
	res := VerifyResult{Valid: true}
	rows, err := db.Query(ctx, `
		SELECT id, at, actor_id, coalesce(actor_role, ''), action, object_type, coalesce(object_id, ''),
		       ip, details::text, prev_hash, hash
		FROM audit.event ORDER BY id`)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	var last []byte
	for rows.Next() {
		var (
			id                                int64
			at                                time.Time
			actor                             *int64
			role, action, otype, oid, details string
			ip                                *netip.Addr
			prev, hash                        []byte
		)
		if err := rows.Scan(&id, &at, &actor, &role, &action, &otype, &oid, &ip, &details, &prev, &hash); err != nil {
			return res, err
		}
		res.Checked++
		fail := func(reason string) {
			res.Valid, res.BrokenAt, res.Reason = false, &id, reason
		}
		if !bytes.Equal(prev, last) {
			fail("oldingi yozuv xeshi mos emas — yozuv o'chirilgan yoki qo'shilgan")
			break
		}
		norm, err := normalizeJSON([]byte(details))
		if err != nil {
			return res, err
		}
		if !bytes.Equal(digest(prev, at.UTC(), actor, role, action, otype, oid, ipString(ip), norm), hash) {
			fail("yozuv mazmuni o'zgartirilgan")
			break
		}
		last = hash
	}
	return res, rows.Err()
}

func digest(prev []byte, at time.Time, actor *int64, role, action, otype, oid, ip string, details []byte) []byte {
	h := sha256.New()
	field := func(b []byte) {
		h.Write([]byte(strconv.Itoa(len(b))))
		h.Write([]byte{':'})
		h.Write(b)
	}
	field(prev)
	field([]byte(at.Format(time.RFC3339Nano)))
	a := ""
	if actor != nil {
		a = strconv.FormatInt(*actor, 10)
	}
	for _, s := range []string{a, role, action, otype, oid, ip} {
		field([]byte(s))
	}
	field(details)
	return h.Sum(nil)
}

func ipString(ip *netip.Addr) string {
	if ip == nil {
		return ""
	}
	return ip.String()
}

// canonical details ni kalitlari saralangan JSON ga aylantiradi. Bazadan o'qilgan jsonb
// normalizeJSON orqali aynan shu ko'rinishga qaytadi.
func canonical(d map[string]any) ([]byte, error) {
	if d == nil {
		d = map[string]any{}
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	return normalizeJSON(raw)
}

func normalizeJSON(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
