package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
)

var (
	ErrOrgTaken   = errors.New("bu nomdagi tashkilot allaqachon mavjud")
	ErrInvalidOrg = errors.New("tashkilot ma'lumotlari noto'g'ri")
)

// OrgKinds — tashkilot turlari.
var OrgKinds = []string{"ministry", "agency", "khokimiyat", "research", "other"}

// NewOrg — yangi tashkilot ma'lumotlari.
type NewOrg struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Region *int   `json:"region"`
	// Executor — hujjatlardagi ijrochi kodi (legal.executor): tashkilotga tegishli topshiriqlar shu bo'yicha topiladi.
	Executor *string `json:"executor"`
}

// CreateOrg tashkilot yaratadi (actor nil — tizim/CLI).
func (s *Service) CreateOrg(ctx context.Context, o NewOrg, actor *Principal, ip string) (int64, error) {
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" || len([]rune(o.Name)) > 300 {
		return 0, fmt.Errorf("%w: nomi 1–300 belgi bo'lishi kerak", ErrInvalidOrg)
	}
	if !slices.Contains(OrgKinds, o.Kind) {
		return 0, fmt.Errorf("%w: turi %v dan biri bo'lishi kerak", ErrInvalidOrg, OrgKinds)
	}
	var id int64
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO iam.org (name_uz, kind, region, executor) VALUES ($1, $2, $3, $4) RETURNING id`,
			o.Name, o.Kind, o.Region, o.Executor).Scan(&id); err != nil {
			return err
		}
		e := audit.Event{Action: "org.create", ObjectType: "org", ObjectID: fmt.Sprint(id), IP: ip,
			Details: map[string]any{"name": o.Name, "kind": o.Kind, "region": o.Region, "executor": o.Executor}}
		if actor != nil {
			e.ActorID, e.ActorRole = &actor.UserID, string(actor.Role)
		}
		return audit.Record(ctx, tx, e)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return 0, ErrOrgTaken
		case "23503":
			return 0, fmt.Errorf("%w: hudud yoki ijrochi kodi topilmadi", ErrInvalidOrg)
		}
	}
	return id, err
}

// EnsureOrg tashkilotni nomi bo'yicha topadi, bo'lmasa yaratadi.
func (s *Service) EnsureOrg(ctx context.Context, o NewOrg) (int64, error) {
	var id int64
	err := s.db.QueryRow(ctx, `SELECT id FROM iam.org WHERE name_uz = $1`, strings.TrimSpace(o.Name)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.CreateOrg(ctx, o, nil, "")
	}
	return id, err
}
