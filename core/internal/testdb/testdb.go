// Package testdb integratsion testlar uchun vaqtinchalik PostgreSQL bazasini yaratadi.
//
// INDEX_TEST_DATABASE_URL — CREATE DATABASE huquqiga ega ulanish. O'rnatilmagan bo'lsa
// integratsion testlar o'tkazib yuboriladi (go test ./... bazasiz ham ishlaydi).
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/store"
	"github.com/Muhammadalixon-Qodirov/index/db"
)

// New bo'sh baza yaratadi, migratsiyalarni qo'llaydi va test oxirida bazani o'chiradi.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	admin := os.Getenv("INDEX_TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("INDEX_TEST_DATABASE_URL o'rnatilmagan — integratsion test o'tkazib yuborildi")
	}
	ctx := context.Background()
	cfg, err := pgx.ParseConfig(admin)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)

	var b [6]byte
	_, _ = rand.Read(b[:])
	name := "index_test_" + hex.EncodeToString(b[:])
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal("INDEX_TEST_DATABASE_URL URL ko'rinishida bo'lishi kerak (postgres://...)")
	}
	u.Path = "/" + name
	pool, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		c, err := pgx.Connect(ctx, admin)
		if err != nil {
			t.Logf("tozalash: %v", err)
			return
		}
		defer c.Close(ctx)
		if _, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("tozalash: %v", err)
		}
	})
	if _, err := store.Migrate(ctx, pool, db.Migrations); err != nil {
		t.Fatal(err)
	}
	return pool
}

// DataDir repo ildizidagi data/ katalogining mutlaq yo'li.
func DataDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "data")
}
