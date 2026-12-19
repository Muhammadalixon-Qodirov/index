package store_test

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/store"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
	"github.com/Muhammadalixon-Qodirov/index/db"
)

func TestLoadMigrationsOrderAndNames(t *testing.T) {
	migs, err := store.LoadMigrations(db.Migrations)
	if err != nil {
		t.Fatal(err)
	}
	if len(migs) == 0 {
		t.Fatal("migratsiyalar topilmadi")
	}
	for i := 1; i < len(migs); i++ {
		if migs[i-1].Version >= migs[i].Version {
			t.Fatalf("tartib buzilgan: %s, %s", migs[i-1].Name, migs[i].Name)
		}
	}
}

func TestLoadMigrationsRejectsBadNames(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"nom":      {"migrations/init.sql": {Data: []byte("SELECT 1")}},
		"takroriy": {"migrations/0001_a.sql": {Data: []byte("")}, "migrations/0001_b.sql": {Data: []byte("")}},
	}
	for name, fsys := range cases {
		if _, err := store.LoadMigrations(fsys); err == nil {
			t.Errorf("%s: xato kutilgan edi", name)
		}
	}
}

func TestMigrateIsIdempotentAndDetectsTampering(t *testing.T) {
	pool := testdb.New(t) // migratsiyalar bir marta qo'llangan
	ctx := context.Background()

	res, err := store.Migrate(ctx, pool, db.Migrations)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Applied) != 0 {
		t.Fatalf("ikkinchi ishga tushirishda %v qo'llandi", res.Applied)
	}

	if _, err := pool.Exec(ctx, `UPDATE public.schema_migration SET checksum = 'x' WHERE version = '0001'`); err != nil {
		t.Fatal(err)
	}
	_, err = store.Migrate(ctx, pool, db.Migrations)
	if err == nil || !strings.Contains(err.Error(), "o'zgartirilgan") {
		t.Fatalf("o'zgartirilgan migratsiya aniqlanmadi: %v", err)
	}
}

func TestAuditLogIsAppendOnly(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit.event (action, object_type, hash) VALUES ('test', 'test', '\x00')`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`UPDATE audit.event SET action = 'x'`,
		`DELETE FROM audit.event`,
		`TRUNCATE audit.event`,
	} {
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Errorf("%q bajarilmasligi kerak edi", q)
		}
	}
}
