// Package sign muhim amallarni elektron raqamli imzo bilan tasdiqlaydi (TT: chegara qiymatlarini
// tasdiqlash, natijani e'lon qilish, metodologiyani o'zgartirish, rasmiy hisobotlar).
//
// Ishlab chiqarishda E-IMZO (PKCS#7) adapteri ulanadi. Demo va testlarda Mock ishlatiladi:
// imzo HMAC-SHA256 bilan hosil qilinadi va uning kaliti bazada (cfg.setting) saqlanadi.
package sign

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Signer — imzo provayderi.
type Signer interface {
	Provider() string
	// Sign imzolovchi nomidan payload xeshini imzolaydi.
	Sign(ctx context.Context, s Subject, payloadHash []byte) (signature []byte, certificate map[string]any, err error)
	// Verify saqlangan imzoni tekshiradi.
	Verify(s Subject, payloadHash, signature []byte) bool
}

// Subject — imzolovchi.
type Subject struct {
	UserID   int64
	FullName string
}

// PayloadHash obyekt uchun imzolanadigan xeshni hosil qiladi: maydonlar tartibi qat'iy.
func PayloadHash(objectType, objectID string, fields ...string) []byte {
	h := sha256.New()
	for _, f := range append([]string{objectType, objectID}, fields...) {
		fmt.Fprintf(h, "%d:%s|", len(f), f)
	}
	return h.Sum(nil)
}

// Signature — saqlangan imzo yozuvi.
type Signature struct {
	ID          int64          `json:"id"`
	UserID      int64          `json:"user_id"`
	Signer      string         `json:"signer"`
	Provider    string         `json:"provider"`
	ObjectType  string         `json:"object_type"`
	ObjectID    string         `json:"object_id"`
	PayloadHash string         `json:"payload_hash"`
	Certificate map[string]any `json:"certificate"`
	SignedAt    string         `json:"signed_at"`
	Valid       bool           `json:"valid"`
}

// Store imzoni joriy tranzaksiyada hosil qiladi va audit.signature ga yozadi.
func Store(ctx context.Context, tx pgx.Tx, s Signer, sub Subject, objectType, objectID string, payloadHash []byte) (int64, error) {
	sig, cert, err := s.Sign(ctx, sub, payloadHash)
	if err != nil {
		return 0, fmt.Errorf("imzolash: %w", err)
	}
	certJSON, _ := json.Marshal(cert)
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO audit.signature (user_id, provider, object_type, object_id, payload_hash, signature, certificate)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		sub.UserID, s.Provider(), objectType, objectID, payloadHash, sig, certJSON).Scan(&id)
	return id, err
}

// Load imzoni o'qiydi va qayta tekshiradi.
func Load(ctx context.Context, db *pgxpool.Pool, s Signer, id int64) (*Signature, error) {
	var (
		out       Signature
		hash, sig []byte
	)
	err := db.QueryRow(ctx, `
		SELECT g.id, g.user_id, u.full_name, g.provider, g.object_type, g.object_id, g.payload_hash, g.signature,
		       g.certificate, to_char(g.signed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM audit.signature g JOIN iam.app_user u ON u.id = g.user_id WHERE g.id = $1`, id).
		Scan(&out.ID, &out.UserID, &out.Signer, &out.Provider, &out.ObjectType, &out.ObjectID, &hash, &sig,
			&out.Certificate, &out.SignedAt)
	if err != nil {
		return nil, err
	}
	out.PayloadHash = hex.EncodeToString(hash)
	out.Valid = out.Provider == s.Provider() && s.Verify(Subject{UserID: out.UserID, FullName: out.Signer}, hash, sig)
	return &out, nil
}

// Mock — E-IMZO o'rnini bosuvchi demo imzo.
type Mock struct{ key []byte }

const mockKeySetting = "eimzo_mock_key"

// NewMock kalitni bazadan oladi yoki birinchi marta yaratadi.
func NewMock(ctx context.Context, db *pgxpool.Pool) (*Mock, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	candidate, _ := json.Marshal(hex.EncodeToString(b[:]))
	var stored string
	err := db.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO cfg.setting (key, value) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING RETURNING value
		)
		SELECT value #>> '{}' FROM ins UNION ALL SELECT value #>> '{}' FROM cfg.setting WHERE key = $1 LIMIT 1`,
		mockKeySetting, candidate).Scan(&stored)
	if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(strings.TrimSpace(stored))
	if err != nil || len(key) != 32 {
		return nil, errors.New("eimzo_mock_key sozlamasi buzilgan")
	}
	return &Mock{key: key}, nil
}

func (m *Mock) Provider() string { return "eimzo-mock" }

func (m *Mock) mac(s Subject, payloadHash []byte) []byte {
	h := hmac.New(sha256.New, m.key)
	fmt.Fprintf(h, "%d|", s.UserID)
	h.Write(payloadHash)
	return h.Sum(nil)
}

func (m *Mock) Sign(_ context.Context, s Subject, payloadHash []byte) ([]byte, map[string]any, error) {
	return m.mac(s, payloadHash), map[string]any{
		"subject": s.FullName,
		"serial":  fmt.Sprintf("MOCK-%06d", s.UserID),
		"issuer":  "E-IMZO (demo rejimi)",
	}, nil
}

func (m *Mock) Verify(s Subject, payloadHash, signature []byte) bool {
	return hmac.Equal(m.mac(s, payloadHash), signature)
}
