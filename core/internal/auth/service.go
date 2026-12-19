package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
)

const (
	// MaxFailedAttempts — ketma-ket muvaffaqiyatsiz urinishlar soni, shundan keyin hisob bloklanadi (TT).
	MaxFailedAttempts = 5
	LockDuration      = 15 * time.Minute

	sessionPrefix = "ixs_"
	apiKeyPrefix  = "ixk_"
)

var (
	ErrInvalidCredentials = errors.New("login yoki parol noto'g'ri")
	ErrInactive           = errors.New("hisob faol emas")
	ErrUnauthenticated    = errors.New("sessiya topilmadi yoki muddati tugagan")
	ErrLoginTaken         = errors.New("bu login band")
)

// LockedError — hisob vaqtincha bloklangan.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string {
	return fmt.Sprintf("hisob %s gacha bloklangan", e.Until.Format("15:04"))
}

type Service struct {
	db  *pgxpool.Pool
	ttl time.Duration
}

func NewService(db *pgxpool.Pool, sessionTTL time.Duration) *Service {
	return &Service{db: db, ttl: sessionTTL}
}

const principalCols = `u.id, u.login, u.full_name, u.role::text, u.region, u.org_id`

func scanPrincipal(row pgx.Row, extra ...any) (*Principal, error) {
	p := &Principal{}
	var role string
	dest := append([]any{&p.UserID, &p.Login, &p.FullName, &role, &p.Region, &p.OrgID}, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	p.Role = Role(role)
	return p, nil
}

// Login parolni tekshiradi va yangi sessiya ochadi. Qaytgan token faqat bir marta ko'rsatiladi;
// bazada uning SHA-256 xeshi saqlanadi.
func (s *Service) Login(ctx context.Context, login, password, ip, userAgent string) (string, *Principal, error) {
	login = strings.ToLower(strings.TrimSpace(login))
	var (
		id          int64
		hash        *string
		active      bool
		lockedUntil *time.Time
		role        string
	)
	err := s.db.QueryRow(ctx, `
		SELECT id, password_hash, active, locked_until, role::text FROM iam.app_user WHERE login = $1`, login).
		Scan(&id, &hash, &active, &lockedUntil, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		VerifyPassword(password, dummyHash) // vaqt bo'yicha farqlanmasligi uchun
		s.recordAttempt(ctx, login, ip, false, "unknown_login", nil, "")
		return "", nil, ErrInvalidCredentials
	}
	if err != nil {
		return "", nil, err
	}
	now := time.Now()
	if lockedUntil != nil && lockedUntil.After(now) {
		s.recordAttempt(ctx, login, ip, false, "locked", &id, role)
		return "", nil, &LockedError{Until: *lockedUntil}
	}
	if hash == nil || !VerifyPassword(password, *hash) {
		var attempts int
		var until *time.Time
		err := s.db.QueryRow(ctx, `
			UPDATE iam.app_user SET
				failed_attempts = CASE WHEN failed_attempts + 1 >= $2 THEN 0 ELSE failed_attempts + 1 END,
				locked_until    = CASE WHEN failed_attempts + 1 >= $2 THEN now() + make_interval(secs => $3) ELSE locked_until END
			WHERE id = $1 RETURNING failed_attempts, locked_until`,
			id, MaxFailedAttempts, LockDuration.Seconds()).Scan(&attempts, &until)
		if err != nil {
			return "", nil, err
		}
		reason := "bad_password"
		if until != nil && until.After(now) {
			reason = "locked_now"
		}
		s.recordAttempt(ctx, login, ip, false, reason, &id, role)
		if reason == "locked_now" {
			return "", nil, &LockedError{Until: *until}
		}
		return "", nil, ErrInvalidCredentials
	}
	if !active {
		s.recordAttempt(ctx, login, ip, false, "inactive", &id, role)
		return "", nil, ErrInactive
	}

	token, tokenHash := newSecret(sessionPrefix)
	var p *Principal
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE iam.app_user SET failed_attempts = 0, locked_until = NULL, last_login_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO iam.session (token_hash, user_id, expires_at, ip, user_agent) VALUES ($1, $2, $3, $4, $5)`,
			tokenHash, id, now.Add(s.ttl), parseIP(ip), truncate(userAgent, 300)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO iam.login_attempt (login, ip, success) VALUES ($1, $2, true)`,
			login, parseIP(ip)); err != nil {
			return err
		}
		var err error
		if p, err = scanPrincipal(tx.QueryRow(ctx, `SELECT `+principalCols+` FROM iam.app_user u WHERE u.id = $1`, id)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &id, ActorRole: role, Action: "auth.login",
			ObjectType: "user", ObjectID: fmt.Sprint(id), IP: ip})
	})
	if err != nil {
		return "", nil, err
	}
	p.Via = "session"
	return token, p, nil
}

func (s *Service) recordAttempt(ctx context.Context, login, ip string, ok bool, reason string, userID *int64, role string) {
	bg := context.WithoutCancel(ctx)
	_, _ = s.db.Exec(bg, `INSERT INTO iam.login_attempt (login, ip, success, reason) VALUES ($1, $2, $3, $4)`,
		truncate(login, 64), parseIP(ip), ok, reason)
	_ = audit.RecordStandalone(bg, s.db, audit.Event{ActorID: userID, ActorRole: role, Action: "auth.login_failed",
		ObjectType: "user", ObjectID: truncate(login, 64), IP: ip, Details: map[string]any{"reason": reason}})
}

// Authenticate sessiya tokenini tekshiradi.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	if !strings.HasPrefix(token, sessionPrefix) {
		return nil, ErrUnauthenticated
	}
	h := hashSecret(token)
	p, err := scanPrincipal(s.db.QueryRow(ctx, `
		SELECT `+principalCols+` FROM iam.session s JOIN iam.app_user u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND u.active`, h))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	// last_seen daqiqasiga bir martadan ko'p yangilanmaydi.
	_, _ = s.db.Exec(ctx, `UPDATE iam.session SET last_seen = now()
		WHERE token_hash = $1 AND last_seen < now() - interval '1 minute'`, h)
	p.Via = "session"
	return p, nil
}

// Logout sessiyani bekor qiladi.
func (s *Service) Logout(ctx context.Context, token, ip string) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var uid int64
		var role string
		err := tx.QueryRow(ctx, `
			UPDATE iam.session s SET revoked_at = now() FROM iam.app_user u
			WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND u.id = s.user_id
			RETURNING u.id, u.role::text`, hashSecret(token)).Scan(&uid, &role)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &uid, ActorRole: role, Action: "auth.logout",
			ObjectType: "user", ObjectID: fmt.Sprint(uid), IP: ip})
	})
}

// CheckPassword foydalanuvchi parolini qayta tekshiradi (muhim amalni tasdiqlash uchun).
func (s *Service) CheckPassword(ctx context.Context, userID int64, password string) bool {
	var hash *string
	if err := s.db.QueryRow(ctx, `SELECT password_hash FROM iam.app_user WHERE id = $1 AND active`, userID).
		Scan(&hash); err != nil || hash == nil {
		VerifyPassword(password, dummyHash)
		return false
	}
	return VerifyPassword(password, *hash)
}

// NewUser — yangi foydalanuvchi ma'lumotlari.
type NewUser struct {
	Login    string `json:"login"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Role     Role   `json:"role"`
	Region   *int   `json:"region"`
	OrgID    *int64 `json:"org_id"`
	Password string `json:"password"`
}

// CreateUser foydalanuvchi yaratadi va audit yozuvini qo'shadi (actor nil — tizim/CLI).
func (s *Service) CreateUser(ctx context.Context, u NewUser, actor *Principal, ip string) (int64, error) {
	u.Login = strings.ToLower(strings.TrimSpace(u.Login))
	if !u.Role.Valid() {
		return 0, fmt.Errorf("noma'lum rol %q", u.Role)
	}
	if err := CheckPolicy(u.Password, u.Login); err != nil {
		return 0, err
	}
	hash, err := HashPassword(u.Password)
	if err != nil {
		return 0, err
	}
	var id int64
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO iam.app_user (login, full_name, email, role, region, org_id, password_hash, password_set_at)
			VALUES ($1, $2, nullif($3, ''), $4, $5, $6, $7, now()) RETURNING id`,
			u.Login, strings.TrimSpace(u.FullName), u.Email, string(u.Role), u.Region, u.OrgID, hash).Scan(&id)
		if err != nil {
			return err
		}
		e := audit.Event{Action: "user.create", ObjectType: "user", ObjectID: fmt.Sprint(id), IP: ip,
			Details: map[string]any{"login": u.Login, "role": string(u.Role), "region": u.Region}}
		if actor != nil {
			e.ActorID, e.ActorRole = &actor.UserID, string(actor.Role)
		}
		return audit.Record(ctx, tx, e)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch {
		case pg.Code == "23505":
			return 0, ErrLoginTaken
		case pg.ConstraintName == "app_user_login_check":
			return 0, errors.New("login 3–64 belgi bo'lishi va faqat a-z, 0-9, nuqta, chiziqcha va pastki chiziqdan iborat bo'lishi kerak")
		case pg.Code == "23514" || pg.Code == "23503":
			return 0, fmt.Errorf("foydalanuvchi ma'lumotlari noto'g'ri (%s): hududiy nazoratchiga hudud, "+
				"idoraviy foydalanuvchiga tashkilot biriktirilishi shart", pg.ConstraintName)
		}
	}
	return id, err
}

// ChangePassword foydalanuvchining o'z parolini almashtiradi; boshqa barcha sessiyalari yopiladi.
func (s *Service) ChangePassword(ctx context.Context, p *Principal, oldPassword, newPassword, currentToken, ip string) error {
	if !s.CheckPassword(ctx, p.UserID, oldPassword) {
		return ErrInvalidCredentials
	}
	if err := CheckPolicy(newPassword, p.Login); err != nil {
		return err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE iam.app_user SET password_hash = $2, password_set_at = now() WHERE id = $1`,
			p.UserID, hash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE iam.session SET revoked_at = now()
			WHERE user_id = $1 AND revoked_at IS NULL AND token_hash <> $2`, p.UserID, hashSecret(currentToken)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.UserID, ActorRole: string(p.Role),
			Action: "auth.password_change", ObjectType: "user", ObjectID: fmt.Sprint(p.UserID), IP: ip})
	})
}

// CreateAPIKey yangi kalit yaratadi. To'liq kalit faqat shu javobda qaytadi.
func (s *Service) CreateAPIKey(ctx context.Context, p *Principal, name, ip string) (int64, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return 0, "", errors.New("kalit nomi 1–100 belgi bo'lishi kerak")
	}
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, "", err
	}
	prefix := hex.EncodeToString(b[:])
	secret, _ := newSecret("")
	key := apiKeyPrefix + prefix + "_" + secret
	var id int64
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO iam.api_key (user_id, name, prefix, key_hash) VALUES ($1, $2, $3, $4) RETURNING id`,
			p.UserID, name, prefix, hashSecret(key)).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.UserID, ActorRole: string(p.Role),
			Action: "api_key.create", ObjectType: "api_key", ObjectID: fmt.Sprint(id), IP: ip,
			Details: map[string]any{"name": name, "prefix": prefix}})
	})
	return id, key, err
}

// RevokeAPIKey foydalanuvchining kalitini bekor qiladi.
func (s *Service) RevokeAPIKey(ctx context.Context, p *Principal, id int64, ip string) (bool, error) {
	var done bool
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE iam.api_key SET revoked_at = now()
			WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, id, p.UserID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		done = true
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.UserID, ActorRole: string(p.Role),
			Action: "api_key.revoke", ObjectType: "api_key", ObjectID: fmt.Sprint(id), IP: ip})
	})
	return done, err
}

// AuthenticateAPIKey X-API-Key qiymatini tekshiradi.
func (s *Service) AuthenticateAPIKey(ctx context.Context, key string) (*Principal, error) {
	rest, ok := strings.CutPrefix(key, apiKeyPrefix)
	prefix, _, ok2 := strings.Cut(rest, "_")
	if !ok || !ok2 || len(prefix) != 8 {
		return nil, ErrUnauthenticated
	}
	var (
		stored []byte
		keyID  int64
		limit  int
	)
	p, err := scanPrincipal(s.db.QueryRow(ctx, `
		SELECT `+principalCols+`, k.id, k.hourly_limit, k.key_hash
		FROM iam.api_key k JOIN iam.app_user u ON u.id = k.user_id
		WHERE k.prefix = $1 AND k.revoked_at IS NULL AND u.active`, prefix), &keyID, &limit, &stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(stored, hashSecret(key)) != 1 {
		return nil, ErrUnauthenticated
	}
	_, _ = s.db.Exec(ctx, `UPDATE iam.api_key SET last_used = now()
		WHERE id = $1 AND (last_used IS NULL OR last_used < now() - interval '1 minute')`, keyID)
	p.Via, p.KeyID, p.KeyLimit = "api_key", keyID, limit
	return p, nil
}

func newSecret(prefix string) (string, []byte) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand ishlamasa xavfsiz davom etib bo'lmaydi
	}
	tok := prefix + base64.RawURLEncoding.EncodeToString(b[:])
	return tok, hashSecret(tok)
}

func hashSecret(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func parseIP(s string) *netip.Addr {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return nil
	}
	return &a
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
