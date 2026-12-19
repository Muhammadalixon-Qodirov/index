package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// migrationLockKey — bir vaqtda faqat bitta jarayon migratsiya qilishi uchun advisory lock kaliti.
const migrationLockKey int64 = 0x494e444558 // "INDEX"

var migrationName = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)

type Migration struct {
	Version  string
	Name     string
	SQL      string
	Checksum string
}

// LoadMigrations fs ildizidagi migrations/ katalogidan fayllarni tartib bilan o'qiydi.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, "migrations")
	if err != nil {
		return nil, err
	}
	var out []Migration
	seen := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("migratsiya nomi noto'g'ri: %s (kutilgan: NNNN_nom.sql)", e.Name())
		}
		if prev, dup := seen[m[1]]; dup {
			return nil, fmt.Errorf("takroriy migratsiya raqami %s: %s va %s", m[1], prev, e.Name())
		}
		seen[m[1]] = e.Name()
		body, err := fs.ReadFile(fsys, path.Join("migrations", e.Name()))
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(body)
		out = append(out, Migration{Version: m[1], Name: e.Name(), SQL: string(body), Checksum: hex.EncodeToString(sum[:])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// MigrationResult — qo'llangan va allaqachon mavjud migratsiyalar.
type MigrationResult struct {
	Applied []string
	Current string
}

// Migrate qo'llanmagan migratsiyalarni har birini alohida tranzaksiyada bajaradi.
// Avval qo'llangan fayl o'zgartirilgan bo'lsa (checksum mos emas) — xato qaytaradi.
func Migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) (MigrationResult, error) {
	var res MigrationResult
	migs, err := LoadMigrations(fsys)
	if err != nil {
		return res, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return res, err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockKey); err != nil {
		return res, err
	}
	defer conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, migrationLockKey) //nolint:errcheck

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS public.schema_migration (
			version    text PRIMARY KEY,
			name       text        NOT NULL,
			checksum   text        NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return res, err
	}

	applied := map[string]string{}
	rows, err := conn.Query(ctx, `SELECT version, checksum FROM public.schema_migration`)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var v, c string
		if err := rows.Scan(&v, &c); err != nil {
			return res, err
		}
		applied[v] = c
	}
	if err := rows.Err(); err != nil {
		return res, err
	}

	known := map[string]bool{}
	for _, m := range migs {
		known[m.Version] = true
		if sum, ok := applied[m.Version]; ok {
			if sum != m.Checksum {
				return res, fmt.Errorf("%s qo'llanganidan keyin o'zgartirilgan — yangi migratsiya yozing", m.Name)
			}
			res.Current = m.Version
			continue
		}
		err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, m.SQL); err != nil {
				return err
			}
			_, err := tx.Exec(ctx,
				`INSERT INTO public.schema_migration (version, name, checksum) VALUES ($1, $2, $3)`,
				m.Version, m.Name, m.Checksum)
			return err
		})
		if err != nil {
			return res, fmt.Errorf("%s: %w", m.Name, err)
		}
		res.Applied = append(res.Applied, m.Name)
		res.Current = m.Version
	}
	for v := range applied {
		if !known[v] {
			return res, errors.New("bazada binarda yo'q migratsiya bor (" + v + "): eski versiya ishga tushirilgan")
		}
	}
	return res, nil
}
