package ask

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const maxQuotes = 5

// plain SQL ifodasi: qidiruv uchun tutuq belgisiz kichik harfli matn.
func plain(column string) string {
	return "translate(lower(" + column + `), '''‘’ʻʼ` + "`" + `', '')`
}

// topicText — plain, lekin nomida mavzu so'zi bor vazirliksiz: «bandlik vazirligi» bandlik haqidagi topshiriq degani emas.
func topicText(column string) string {
	return "regexp_replace(" + plain(column) + `, '(kambagallikni qisqartirish va )?bandlik vazirligi', '', 'g')`
}

// documents operator tekshirgan hujjatlardan topshiriqlarni qidiradi va bandni aynan keltiradi.
func (w *writer) documents(ctx context.Context, q Query) (*Answer, error) {
	var stems []string
	for _, x := range split(q.Words) {
		if s := stem(x.latin); utf8.RuneCountInString(s) > 2 {
			stems = append(stems, `\m`+s) // faqat harf va raqam: split boshqa belgini o'tkazmaydi
		}
	}
	regions := q.Regions
	if regions == nil {
		regions = []int{}
	}
	if stems == nil {
		stems = []string{}
	}
	rows, err := w.db.Query(ctx, `
		WITH hit AS (
			SELECT t.id, t.document, t.clause, t.body, t.deadline, t.paragraph, d.number, d.title, d.adopted, d.lex_id,
				(SELECT count(*) FROM unnest($1::text[]) s WHERE `+topicText("t.context || ' ' || t.body || ' ' || d.title")+` ~ s) AS words,
				(SELECT count(*) FROM unnest($1::text[]) s WHERE `+topicText("t.body")+` ~ s) AS inside,
				($2 <> '' AND t.direction = $2) AS topic,
				EXISTS (SELECT 1 FROM legal.task_region r WHERE r.task = t.id AND r.region = ANY ($3)) AS named
			FROM legal.task t JOIN legal.document d ON d.id = t.document AND d.status = 'sent'
			WHERE t.active AND (cardinality($3::int[]) = 0 OR t.all_regions
				OR EXISTS (SELECT 1 FROM legal.task_region r WHERE r.task = t.id AND r.region = ANY ($3)))
				AND ($4 = 0 OR extract(year FROM d.adopted) = $4)
		), best AS (
			SELECT *, max(words) OVER () AS top, row_number() OVER (PARTITION BY document ORDER BY words DESC, inside DESC, topic DESC, named DESC, id) AS nth,
				row_number() OVER (PARTITION BY md5(body) ORDER BY adopted DESC, id) AS copy FROM hit
		)
		SELECT b.number, b.title, b.adopted, b.clause, b.body, b.deadline, b.lex_id, p.lex_id
		FROM best b JOIN legal.paragraph p ON p.document = b.document AND p.idx = b.paragraph
		WHERE CASE WHEN cardinality($1::text[]) > 0 AND b.top * 2 >= cardinality($1::text[]) THEN b.words = b.top ELSE $2 <> '' AND b.topic OR cardinality($1::text[]) = 0 AND $2 = '' END
			AND b.copy = 1 AND b.nth <= CASE WHEN cardinality($1::text[]) = 0 THEN 1 ELSE 2 END
		ORDER BY b.inside DESC, b.named DESC, b.topic DESC, b.adopted DESC, b.document, b.id LIMIT $5`, stems, q.Direction, regions, q.Year, maxQuotes)
	if err != nil {
		return nil, err
	}
	a := w.reply()
	var number, title, clause, body string
	var adopted time.Time
	var deadline *time.Time
	var doc, par int64
	seen := map[int64]bool{}
	if _, err := pgx.ForEachRow(rows, []any{&number, &title, &adopted, &clause, &body, &deadline, &doc, &par}, func() error {
		x := Quote{Document: number, Title: quote(title), Adopted: adopted.Format(time.DateOnly), Clause: clause, Text: quote(cut(body, 420)),
			Href: fmt.Sprintf("https://lex.uz/uz/docs/%d#%d", doc, par)}
		if deadline != nil {
			x.Deadline = deadline.Format(time.DateOnly)
		}
		a.Quotes = append(a.Quotes, x)
		seen[doc] = true
		return nil
	}); err != nil {
		return nil, err
	}
	if len(a.Quotes) == 0 {
		return w.none(w.say("Tizimdagi tekshirilgan hujjatlarda bu mavzu topilmadi. Boshqa hujjatlar lex.uz saytida bo‘lishi mumkin.",
			"В проверенных документах системы эта тема не найдена. Другие документы могут быть на lex.uz.",
			"This topic was not found in the verified documents of the system. Other documents may be on lex.uz.")), nil
	}
	a.Text = append(a.Text, w.say(
		fmt.Sprintf("Savolga eng mos bandlar, %d ta hujjatdan. Matn hujjatdan aynan olingan.", len(seen)),
		fmt.Sprintf("Наиболее подходящие пункты, документов: %d. Текст приведён дословно, на узбекском языке.", len(seen)),
		fmt.Sprintf("The most relevant clauses, from %d document(s). The text is quoted verbatim, in Uzbek.", len(seen))))
	for _, x := range a.Quotes {
		a.Sources = append(a.Sources, Source{"document", w.say(x.Document+"-son, "+x.Clause+"-band", "№ "+x.Document+", пункт "+x.Clause, "No. "+x.Document+", clause "+x.Clause), x.Href})
	}
	return a, nil
}

// cut matnni so'z chegarasida qisqartiradi.
func cut(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	r := []rune(s)[:limit]
	t := string(r)
	if i := strings.LastIndexByte(t, ' '); i > 0 {
		t = t[:i]
	}
	return t + " …"
}

// documentsWithValue hujjat bandlarini va savolda ko'rsatkich ham so'ralgan bo'lsa, uning qiymatini qaytaradi.
func (w *writer) documentsWithValue(ctx context.Context, q Query) (*Answer, error) {
	a, err := w.documents(ctx, q)
	if err != nil {
		return nil, err
	}
	if len(a.Quotes) > 0 {
		a.Text = append(a.Text, w.say("Bu huquqiy maslahat emas.", "Это не юридическая консультация.", "This is not legal advice."))
	}
	if q.Recent && len(a.Quotes) > 0 && !slices.ContainsFunc(a.Quotes, func(x Quote) bool {
		return x.Adopted >= time.Now().AddDate(0, -1, 0).Format(time.DateOnly)
	}) {
		a.Text = append([]string{w.say("Oxirgi bir oyda qabul qilingan hujjatlar orasida bunday topshiriq topilmadi. Quyida undan oldingilari.",
			"Среди документов за последний месяц таких поручений нет. Ниже более ранние.",
			"No such assignment was found in documents adopted in the last month. Earlier ones are below.")}, a.Text...)
	}
	if q.Indicator == "" {
		return a, nil
	}
	get := w.value
	if q.Change {
		get = func(ctx context.Context, q Query) (*Answer, error) {
			q.Direction = "" // ko'rsatkichning o'zi so'ralgan, yo'nalish bali emas
			return w.change(ctx, q, w.f.run.LastYear)
		}
	}
	v, err := get(ctx, q)
	if err != nil {
		return nil, err
	}
	a.Text = append(v.Text, a.Text...)
	a.Sources = append(v.Sources, a.Sources...)
	if v.Status == Answered {
		a.Status, a.Table = Answered, v.Table
	}
	return a, nil
}
