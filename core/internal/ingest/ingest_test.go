package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

// fakeSIAT haqiqiy javob tuzilishini takrorlaydi. edit orqali qiymatlar o'zgartiriladi.
type fakeSIAT struct {
	rows   map[string]map[string]any // hudud kodi -> yil -> qiymat
	etag   string
	status atomic.Int32
	hits   atomic.Int32
}

func (f *fakeSIAT) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.hits.Add(1)
	if code := f.status.Load(); code != 0 {
		w.WriteHeader(int(code))
		return
	}
	if r.URL.Path != "/media/uploads/sdmx/sdmx_data_691.json" {
		w.WriteHeader(404)
		return
	}
	if r.Header.Get("If-None-Match") == f.etag {
		w.WriteHeader(304)
		return
	}
	var data []map[string]any
	for code, years := range f.rows {
		row := map[string]any{"Code": code, "Klassifikator": "x", "Unnamed: 4": 1, "2024.1": 5}
		for y, v := range years {
			row[y] = v
		}
		data = append(data, row)
	}
	w.Header().Set("ETag", f.etag)
	_ = json.NewEncoder(w).Encode([]any{map[string]any{"data": data, "metadata": []any{
		map[string]any{"name_uz": "Ma'lumotlar to'plami nomi", "value_uz": "Pedagoglar"},
		map[string]any{"name_uz": "O‘lchov birligi", "value_uz": "kishi"},
		map[string]any{"name_uz": "Mas'ul hodim", "value_uz": "MAXFIY-SHAXS"},
		map[string]any{"name_uz": "Telefon raqami:", "value_uz": "MAXFIY-TEL"},
		map[string]any{"name_uz": "Elektron pochta", "value_uz": "MAXFIY-POCHTA"},
	}}})
}

type fixture struct {
	svc  *Service
	pool *pgxpool.Pool
	siat *fakeSIAT
}

func setup(t *testing.T) *fixture {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	if _, err := seed.Load(ctx, pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	// Sinovlar 2025-yil hali yuklanmagan holatdan boshlanadi.
	if _, err := pool.Exec(ctx, `DELETE FROM obs.observation WHERE indicator = 'TI-001' AND year >= 2025`); err != nil {
		t.Fatal(err)
	}
	f := &fakeSIAT{etag: `"v1"`, rows: map[string]map[string]any{}}
	rows, err := pool.Query(ctx, `SELECT region::text, year::text, value FROM obs.observation WHERE indicator = 'TI-001'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var r, y string
		var v float64
		if err := rows.Scan(&r, &y, &v); err != nil {
			t.Fatal(err)
		}
		if f.rows[r] == nil {
			f.rows[r] = map[string]any{}
		}
		f.rows[r][y] = v
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	client := NewSIAT(srv.URL)
	client.delay = time.Millisecond
	svc := NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), client)
	svc.pause = 0
	return &fixture{svc, pool, f}
}

func scalar[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (f *fixture) confirm(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if err := f.svc.Confirm(ctx, "TI-001", 691, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("solishtirilmagan bog'lanish tasdiqlandi: %v", err)
	}
	ev, err := f.svc.Propose(ctx, "TI-001", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Compared != 210 || ev.Name != "Pedagoglar" || ev.Unit != "kishi" {
		t.Fatalf("dalil: %+v", ev)
	}
	if err := f.svc.Confirm(ctx, "TI-001", 692, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("boshqa to'plam tasdiqlandi: %v", err)
	}
	if err := f.svc.Confirm(ctx, "TI-001", 691, nil); err != nil {
		t.Fatal(err)
	}
}

const cell = `SELECT value FROM obs.observation WHERE indicator = 'TI-001' AND region = $1 AND year = $2`

func TestSyncLifecycle(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	// Tasdiqlanmagan bog'lanish yuklanmaydi.
	if sum, err := f.svc.Sync(ctx, SyncOptions{}, nil); err != nil || sum.Checked != 0 {
		t.Fatalf("tasdiqsiz yuklash: %+v %v", sum, err)
	}
	f.confirm(t)

	hash := func() string {
		id, err := calc.NewRunner(f.pool, f.svc.log).Run(ctx, calc.Request{Methodology: "1.0"})
		if err != nil {
			t.Fatal(err)
		}
		return scalar[string](t, f.pool, `SELECT input_hash FROM calc.run WHERE id = $1`, id)
	}
	before := hash()

	original := scalar[float64](t, f.pool, cell, 1703, 2020)
	f.siat.rows["1703"]["2020"] = original * 1.2 // manba qayta ko'rib chiqdi
	f.siat.rows["1706"]["2024"] = -7.0           // xato qiymat
	f.siat.rows["1703401"] = map[string]any{"2024": 5}
	f.siat.rows["1714401365"] = map[string]any{"2024": 5}
	f.siat.rows["1700"] = map[string]any{"2020": 1e9}
	for code, years := range f.siat.rows {
		if v, ok := years["2024"].(float64); ok && len(code) == 4 && v > 0 {
			years["2025"] = v
		}
	}
	f.siat.rows["1706"]["2025"] = "…"

	sum, err := f.svc.Sync(ctx, SyncOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Loaded != 1 || sum.Totals.Inserted != 13 || sum.Totals.Updated != 1 || sum.Totals.Quarantined != 1 || sum.Totals.Rejected != 0 {
		t.Fatalf("natija: %+v", sum)
	}
	if v := scalar[float64](t, f.pool, cell, 1703, 2020); v != original*1.2 {
		t.Errorf("yangilangan qiymat yozilmadi: %v", v)
	}
	if v := scalar[float64](t, f.pool, cell, 1706, 2024); v < 0 {
		t.Errorf("manfiy qiymat bazaga tushdi: %v", v)
	}
	body := scalar[string](t, f.pool, `SELECT body::text FROM obs.raw_payload`)
	if strings.Contains(body, "MAXFIY") {
		t.Error("mas'ul xodim ma'lumotlari saqlangan")
	}

	// Kritik muammo ochiq — hisob to'xtaydi.
	runner := calc.NewRunner(f.pool, f.svc.log)
	if _, err := runner.Run(ctx, calc.Request{Methodology: "1.0"}); !errors.Is(err, calc.ErrBlocked) {
		t.Fatalf("hisob bloklanishi kerak edi: %v", err)
	}
	issue := scalar[int64](t, f.pool, `SELECT id FROM obs.validation_issue WHERE severity = 'critical'`)
	if err := f.svc.Resolve(ctx, issue, "reject", "", nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("izohsiz yopildi: %v", err)
	}
	if err := f.svc.Resolve(ctx, issue, "dismiss", "izoh matni", nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("karantin dismiss bilan yopildi: %v", err)
	}
	if err := f.svc.Resolve(ctx, issue, "reject", "Manbadagi xato", nil); err != nil {
		t.Fatal(err)
	}

	// Hisobotdagi qiymatlar muzlatilgan: 1.0 kirishi o'zgarmaydi.
	if after := hash(); after != before {
		t.Errorf("SIAT yangilanishi 1.0 natijasini o'zgartirdi: %s != %s", after, before)
	}

	// Manba yangilanmagan bo'lsa yuklanmaydi; rad etilgan qiymat qayta ochilmaydi.
	if sum, err = f.svc.Sync(ctx, SyncOptions{}, nil); err != nil || sum.NotModified != 1 || sum.Loaded != 0 {
		t.Fatalf("304: %+v %v", sum, err)
	}
	if sum, err = f.svc.Sync(ctx, SyncOptions{Force: true}, nil); err != nil || sum.Totals.Updated != 0 || sum.Totals.Quarantined != 1 {
		t.Fatalf("majburiy: %+v %v", sum, err)
	}
	if n := scalar[int](t, f.pool, `SELECT count(*) FROM obs.validation_issue WHERE severity = 'critical' AND resolved_at IS NULL`); n != 0 {
		t.Errorf("yopilgan muammo qayta ochildi")
	}

	// Qayta seed SIAT dan kelgan yangi qiymatlarni o'chirmaydi.
	if _, err := seed.Load(ctx, f.pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	if v := scalar[float64](t, f.pool, cell, 1703, 2020); v != original*1.2 {
		t.Errorf("seed yangilangan qiymatni bosib ketdi: %v", v)
	}
	if s := scalar[string](t, f.pool, `SELECT status FROM ref.siat_binding WHERE indicator = 'TI-001'`); s != "confirmed" {
		t.Errorf("seed tasdiqni bekor qildi: %s", s)
	}
}

func TestSyncSurvivesSourceOutage(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.confirm(t)
	n := scalar[int](t, f.pool, `SELECT count(*) FROM obs.observation`)
	f.siat.status.Store(503)
	f.siat.hits.Store(0)
	sum, err := f.svc.Sync(ctx, SyncOptions{Force: true}, nil)
	if err != nil || sum.Failed != 1 || f.siat.hits.Load() != fetchAttempts {
		t.Fatalf("%+v %v, so'rovlar %d", sum, err, f.siat.hits.Load())
	}
	if got := scalar[int](t, f.pool, `SELECT count(*) FROM obs.observation`); got != n {
		t.Errorf("manba ishlamaganda ma'lumot o'zgardi: %d != %d", got, n)
	}
	if got := scalar[int](t, f.pool, `SELECT count(*) FROM obs.ingest WHERE status = 'failed' AND indicator = 'TI-001'`); got != 1 {
		t.Errorf("xato jurnalga yozilmadi")
	}
	if _, err := f.svc.Propose(ctx, "TI-002", 0, nil); !errors.Is(err, ErrUpstream) {
		t.Errorf("ErrUpstream kutilgan: %v", err)
	}
}

func entry(year int, value func(i int) float64) Entry {
	e := Entry{Indicator: "TI-001", Year: year, Source: "mehnat",
		Document: Document{Title: "Vazirlik ma'lumotnomasi", Number: "12-34", Date: "2026-01-15"}}
	for i, r := range []int{1703, 1706, 1708, 1710, 1712, 1714, 1718, 1722, 1724, 1726, 1727, 1730, 1733, 1735} {
		v := value(i)
		e.Values = append(e.Values, struct {
			Region int      `json:"region"`
			Value  *float64 `json:"value"`
		}{r, &v})
	}
	return e
}

func TestManualEntry(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	good := func(i int) float64 { return float64(10000 + 100*i) }

	bad := entry(2025, good)
	bad.Document.Number = " "
	if _, err := f.svc.Manual(ctx, bad, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("rekvizitsiz qabul qilindi: %v", err)
	}
	dry := entry(2025, good)
	dry.DryRun = true
	if res, err := f.svc.Manual(ctx, dry, nil); err != nil || res.Saved || res.Counts.Inserted != 14 {
		t.Errorf("sinov rejimi: %+v %v", res, err)
	}
	negative := entry(2025, func(i int) float64 { return good(i) - 10050 })
	res, err := f.svc.Manual(ctx, negative, nil)
	if err != nil || res.Saved || len(res.Findings) == 0 {
		t.Errorf("manfiy qiymat: %+v %v", res, err)
	}
	if n := scalar[int](t, f.pool, `SELECT count(*) FROM obs.observation WHERE indicator = 'TI-001' AND year = 2025`); n != 0 {
		t.Errorf("rad etilgan jadval qisman yozilgan: %d", n)
	}

	res, err = f.svc.Manual(ctx, entry(2024, good), nil)
	if err != nil || !res.Saved {
		t.Fatalf("%+v %v", res, err)
	}
	if ref := scalar[string](t, f.pool, `SELECT doc_ref FROM obs.observation WHERE indicator = 'TI-001' AND region = 1703 AND year = 2024`); ref != "Vazirlik ma'lumotnomasi, №12-34, 2026-01-15" {
		t.Errorf("rekvizit: %q", ref)
	}

	// Avtomatik yuklash qo'lda kiritilganini o'zgartirmaydi.
	f.confirm(t)
	sum, err := f.svc.Sync(ctx, SyncOptions{}, nil)
	if err != nil || sum.Totals.Protected != 14 {
		t.Fatalf("%+v %v", sum, err)
	}
	if v := scalar[float64](t, f.pool, cell, 1703, 2024); v != 10000 {
		t.Errorf("qo'lda kiritilgan qiymat o'chdi: %v", v)
	}

	// Karantin orqali: qabul qilingach yoziladi, lekin keyinroq yozilgan qiymatni bosmaydi.
	scale := entry(2025, func(i int) float64 { return good(i) * 1000 })
	scale.Quarantine = true
	if res, err = f.svc.Manual(ctx, scale, nil); err != nil || !res.Saved || res.Counts.Quarantined != 14 {
		t.Fatalf("karantin: %+v %v", res, err)
	}
	issue := scalar[int64](t, f.pool, `SELECT id FROM obs.validation_issue WHERE severity = 'critical' AND resolved_at IS NULL`)
	if res, err = f.svc.Manual(ctx, entry(2025, good), nil); err != nil || !res.Saved {
		t.Fatalf("%+v %v", res, err)
	}
	if err := f.svc.Resolve(ctx, issue, "accept", "tasdiqlayman", nil); !errors.Is(err, ErrConflict) {
		t.Errorf("eski karantin yangi qiymatni bosdi: %v", err)
	}
	if err := f.svc.Resolve(ctx, issue, "reject", "tuzatib kiritildi", nil); err != nil {
		t.Error(err)
	}
}

func TestQuarantineAccept(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	e := entry(2025, func(i int) float64 { return float64(10000+100*i) * 1000 })
	e.Quarantine = true
	if _, err := f.svc.Manual(ctx, e, nil); err != nil {
		t.Fatal(err)
	}
	issue := scalar[int64](t, f.pool, `SELECT id FROM obs.validation_issue WHERE severity = 'critical'`)
	if err := f.svc.Resolve(ctx, issue, "accept", "birlik o'zgargan", nil); err != nil {
		t.Fatal(err)
	}
	if v := scalar[float64](t, f.pool, cell, 1703, 2025); v != 1e7 {
		t.Errorf("qabul qilingan qiymat: %v", v)
	}
	// Skanerlash operator qabul qilgan qiymatni qayta kritik deb ochmaydi.
	if _, err := f.svc.Scan(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, f.pool, `SELECT count(*) FROM obs.validation_issue WHERE severity = 'critical' AND resolved_at IS NULL`); n != 0 {
		t.Errorf("qabul qilingan qiymat qayta bloklandi: %d", n)
	}
}

func TestScanIsIdempotent(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a, err := f.svc.Scan(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.svc.Scan(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.Indicators != 164 || a.New != a.Found || b.New != 0 || b.Found != a.Found {
		t.Errorf("birinchi %+v, ikkinchi %+v", a, b)
	}
	if n := scalar[int](t, f.pool, `SELECT count(*) FROM obs.validation_issue WHERE severity = 'critical'`); n != 0 {
		t.Errorf("boshlang'ich panelda kritik muammo: %d", n)
	}
	if a.ByRule["VR-12"] != 10 {
		t.Errorf("to'liqlik qoidasi 10 indikatorni topishi kerak (1.1 da hisobdan chiqarilganlar): %d", a.ByRule["VR-12"])
	}
}

func TestParseSIATRejectsChangedStructure(t *testing.T) {
	for _, body := range []string{``, `<html>`, `{}`, `[]`, `[{"data":[]}]`, `[{"data":[{"Code":"1700","2020":1}]}]`} {
		if _, err := parseSIAT([]byte(body)); err == nil {
			t.Errorf("%q qabul qilindi", body)
		}
	}
	d, err := parseSIAT([]byte(`[{"metadata":[],"data":[{"Code":1703,"2020":1.5,"2021":null,"2022":"-"},{"Code":"1700","2020":9}]}]`))
	if err != nil || len(d.Rows) != 1 || d.National[2020] != 9 {
		t.Errorf("%+v %v", fmt.Sprintf("%+v", d), err)
	}
}
