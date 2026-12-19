package legal_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/legal"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

// page lex.uz sahifasining ajratgich uchun muhim qismlari.
func page(head string, paragraphs ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<html><head><title>PQ-900-son 18.12.2026. Xorazm viloyatini rivojlantirish to&#x27;g&#x27;risida</title></head><body>
<div class="docHeader__item-label">%s</div>`, head)
	for i, p := range paragraphs {
		fmt.Fprintf(&b, `<div class="ACT_TEXT lx_elem" onmouseover="lx_mo(event,-%[1]d)"><div class="lx_elem2">Havola olish</div><div name="-%[1]d" id="-%[1]d">%[2]s</div></div>`, 100+i, p)
	}
	b.WriteString(`<div class="SIGNATURE lx_elem"><div name="-200" id="-200">Imzo</div></div>
<div class="ACT_TEXT lx_elem"><div name="-201" id="-201">1. Ilova matni olinmasligi kerak.</div></div></body></html>`)
	return b.String()
}

const head = "Oʻzbekiston Respublikasi Prezidentining qarori, 18.12.2026 yildagi PQ-900-son"

func item(id, kind string) string {
	return `<item><title>Hujjat</title><link>https://lex.uz/uz/docs/` + id + `</link><description><![CDATA[` + kind +
		` №PQ-900. Qabul qilingan sana 18.12.2026. Kuchga kirish sanasi 19.12.2026]]></description></item>`
}

type outbox struct {
	to   []string
	fail bool
}

func (o *outbox) Send(_ context.Context, to, _, _ string) error {
	if o.fail {
		return errors.New("server javob bermadi")
	}
	o.to = append(o.to, to)
	return nil
}

func setup(t *testing.T) (*pgxpool.Pool, sign.Signer, int64) {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	if _, err := seed.Load(ctx, pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	signer, err := sign.NewMock(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	region := 1733
	id, err := auth.NewService(pool, time.Hour).CreateUser(ctx, auth.NewUser{Login: "xorazm", FullName: "Hududiy",
		Role: auth.Regional, Region: &region, Password: "Sinov-Parol-2026!"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	return pool, signer, id
}

func TestSyncFollowsDocument(t *testing.T) {
	pool, signer, user := setup(t)
	ctx := context.Background()
	body := page(head) // avval faqat rekvizit: matn PDF ko'rinishida
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		switch r.URL.Path {
		case "/uz/rss":
			fmt.Fprint(w, "<rss>"+item("-900", "Oʻzbekiston Respublikasi Prezidentining qarori")+
				item("-901", "Oʻzbekiston Respublikasi Oliy Majlisi Senatining qarori")+"</rss>")
		case "/uz/docs/-900":
			fmt.Fprint(w, body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	svc := legal.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), legal.NewClient(srv.URL, 0), signer, nil)

	state := func() (id int64, status string, revision, tasks int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT id, status::text, revision, (SELECT count(*) FROM legal.task WHERE document = d.id)
			FROM legal.document d WHERE lex_id = -900`).Scan(&id, &status, &revision, &tasks); err != nil {
			t.Fatal(err)
		}
		return
	}
	sum, err := svc.Sync(ctx, nil)
	if err != nil || sum.Announced != 1 || sum.Added != 1 || sum.Waiting != 1 {
		t.Fatalf("birinchi tekshiruv: %+v %v", sum, err)
	}
	if _, status, _, _ := state(); status != "no_text" {
		t.Fatalf("matnsiz hujjat holati %q", status)
	}

	body = page(head, "1. Xorazm viloyati hokimligi bir oy muddatda maktablarni ta&#x27;mirlasin.")
	if sum, err = svc.Sync(ctx, nil); err != nil || sum.Changed != 1 {
		t.Fatalf("matn chiqqandan keyin: %+v %v", sum, err)
	}
	id, status, revision, tasks := state()
	if status != "new" || revision != 1 || tasks != 1 {
		t.Fatalf("holat %s, tahrir %d, topshiriq %d", status, revision, tasks)
	}

	actor := &legal.Actor{UserID: user, FullName: "Hududiy", Role: "regional"}
	if n, err := svc.Send(ctx, id, actor); err != nil || n != 1 {
		t.Fatalf("yuborish: %d %v", n, err)
	}
	if err := svc.Ack(ctx, id, true, actor); err != nil {
		t.Fatal(err)
	}
	// Yaqinda tekshirilgan hujjat qayta so'ralmaydi.
	requests = 0
	if _, err := svc.Sync(ctx, nil); err != nil || requests != 1 {
		t.Errorf("ortiqcha so'rovlar: %d %v", requests, err)
	}
	// Bir haftadan keyin manbada matn o'zgargan: hujjat tekshiruvga qaytadi.
	body = page(head, "1. Xorazm viloyati hokimligi ikki oy muddatda maktablarni ta&#x27;mirlasin.")
	if _, err := pool.Exec(ctx, `UPDATE legal.document SET checked_at = now() - interval '8 days' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if sum, err = svc.Sync(ctx, nil); err != nil || sum.Changed != 1 {
		t.Fatalf("o'zgarish sezilmadi: %+v %v", sum, err)
	}
	if _, status, revision, tasks = state(); status != "new" || revision != 2 || tasks != 1 {
		t.Errorf("o'zgargandan keyin: %s, tahrir %d, topshiriq %d", status, revision, tasks)
	}

	// Havola bo'yicha qo'shish: kuzatilmaydigan tur va yo'q hujjat tushunarli xato beradi.
	if _, _, err := svc.Add(ctx, "https://lex.uz/uz/docs/-999", actor); !errors.Is(err, legal.ErrNoDocument) {
		t.Errorf("yo'q hujjat: %v", err)
	}
	if _, out, err := svc.Add(ctx, "lex.uz/docs/-900#-100", actor); err != nil || out != legal.Unchanged {
		t.Errorf("mavjud hujjat: %s %v", out, err)
	}
	srv.Close()
	if _, err := svc.Sync(ctx, nil); !errors.Is(err, legal.ErrUpstream) {
		t.Errorf("manba o'chiq: %v", err)
	}
}

func TestRemindersAndMail(t *testing.T) {
	pool, signer, user := setup(t)
	ctx := context.Background()
	post := &outbox{}
	svc := legal.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, signer, post)
	actor := &legal.Actor{UserID: user, FullName: "Hududiy", Role: "regional"}
	// 515-son qarorda Xorazmga ijro yuklanmagan (faqat hudud nomi bor), PQ-328 da hokimlikka bir oy berilgan.
	var informed, assigned int64
	if err := pool.QueryRow(ctx, `SELECT (SELECT id FROM legal.document WHERE number = '515'),
		(SELECT id FROM legal.document WHERE number = 'PQ-328')`).Scan(&informed, &assigned); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{informed, assigned} {
		if _, err := pool.Exec(ctx, `UPDATE legal.task SET deadline = current_date + 5 WHERE document = $1`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Send(ctx, id, actor); err != nil {
			t.Fatal(err)
		}
	}
	n, err := svc.Remind(ctx)
	if err != nil || n != 1 {
		t.Errorf("muddat eslatmasi: %d %v, kutilgan 1 (faqat o'z topshirig'i)", n, err)
	}
	if n, _ = svc.Remind(ctx); n != 0 {
		t.Errorf("eslatma takrorlandi: %d", n)
	}
	if _, err := pool.Exec(ctx, `UPDATE legal.document SET decided_at = now() - interval '4 days' WHERE id = ANY ($1)`,
		[]int64{informed, assigned}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Ack(ctx, informed, false, actor); err != nil {
		t.Fatal(err)
	}
	if n, _ = svc.Remind(ctx); n != 1 {
		t.Errorf("tanishilmagan hujjat eslatmasi: %d, kutilgan 1", n)
	}

	if n, err := svc.Deliver(ctx); err != nil || n != 0 {
		t.Errorf("manzilsiz foydalanuvchiga pochta: %d %v", n, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE iam.app_user SET email = 'xorazm@example.uz' WHERE id = $1`, user); err != nil {
		t.Fatal(err)
	}
	post.fail = true
	if _, err := svc.Deliver(ctx); err == nil {
		t.Error("pochta xatosi yashirildi")
	}
	post.fail = false
	if n, err := svc.Deliver(ctx); err != nil || n != 3 || post.to[0] != "xorazm@example.uz" {
		t.Errorf("pochta: %d %v %v, kutilgan 3 (yangi, muddat, tanishilmagan)", n, err, post.to)
	}
	if n, _ := svc.Deliver(ctx); n != 0 {
		t.Errorf("xat takror yuborildi: %d", n)
	}
}
