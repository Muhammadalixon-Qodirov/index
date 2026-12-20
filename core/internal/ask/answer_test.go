package ask

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/testdb"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// published boshlang'ich paket yuklangan va 1.0 natijasi e'lon qilingan baza.
func published(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, ctx := testdb.New(t), context.Background()
	if _, err := seed.Load(ctx, pool, testdb.DataDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := NewService(pool, quiet, nil).Ask(ctx, "Xorazm qanday?", "uz", nil, Asker{}); err != ErrNoRun {
		t.Fatalf("rasmiy natijasiz ErrNoRun kutilgan: %v", err)
	}
	id, err := calc.NewRunner(pool, quiet).Run(ctx, calc.Request{Methodology: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE calc.run SET status = 'published', published_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestAnswers(t *testing.T) {
	pool := published(t)
	ctx := context.Background()
	s := NewService(pool, quiet, nil)
	ask := func(t *testing.T, q, lang string, prev *Query, who Asker) *Answer {
		t.Helper()
		a, err := s.Ask(ctx, q, lang, prev, who)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return a
	}

	for _, c := range []struct {
		lang, question string
		status         Status
		want           string // birinchi gapda bo'lishi kerak
	}{
		{"uz", "Xorazm qanday ahvolda?", Answered, "Xorazm viloyati, 2024-yil: HITHI 46,4 ball, 14 hudud ichida 10-o‘rin"},
		{"en", "Which region ranks last?", Answered, "lowest is Syrdarya Region, 34.7 points"},
		{"uz", "Hududlar orasidagi farq qisqaryaptimi?", Answered, "(ITI) 69,8 ball"},
		{"uz", "Samarqandda o'rtacha ish haqi qancha?", Answered, "so‘m"},
		{"uz", "Navoiy 2015 yildan beri qanday o'zgardi?", Answered, "2015-yilda 32,2, 2024-yilda 38,5"},
		{"uz", "Uy-joy bo'yicha eng yomon hudud qaysi?", NoData, "deyarli farqlamaydi"},
		{"uz", "Xorazm 2005 yilda", NoData, "2005-yil uchun rasmiy natija yo‘q"},
		{"uz", "Ertaga ob-havo qanday?", NoData, "topilmadi"},
		{"uz", "Xorazm 2027 yilda qanday bo'ladi?", Forbidden, "yopiq bo‘limda"},
		{"ru", "Где зоны риска?", Forbidden, "закрытом разделе"},
		{"uz", "HITHI nima?", Answered, "0 dan 100 gacha"},
		{"en", "Which region has the highest poverty?", Answered, "Poverty rate"},
		{"uz", "Qaysi tumanda ishsizlik eng yuqori?", Answered, "tumanlar va shaharlar: eng yuqori"},
		{"uz", "Eng kambag'al tuman qaysi?", NoData, "tumanlar kesimida tizimda yo‘q"},
		{"uz", "Oxirgi 5 yilda Namangan qanday o'zgardi?", Answered, "2019-yilda"},
		{"uz", "Salom", Answered, "INDEX yordamchisiman"},
		{"uz", "Urgut tumanida shifokorlar soni qancha?", Answered, "Urgut tumani, Samarqand viloyati"},
	} {
		a := ask(t, c.question, c.lang, nil, Asker{})
		if a.Status != c.status || !strings.Contains(a.Text[0], c.want) {
			t.Errorf("%s\n  %s %q\n  kutilgan: %s %q", c.question, a.Status, a.Text, c.status, c.want)
		}
		if a.Status == Answered && len(a.Sources) == 0 {
			t.Errorf("%s: manba ko'rsatilmagan", c.question)
		}
		if a.Status != Answered && len(a.Suggest) == 0 {
			t.Errorf("%s: namuna savollar yo'q", c.question)
		}
		if a.Run == nil || a.Run.Methodology != "1.0" {
			t.Errorf("%s: sikl ko'rsatilmagan", c.question)
		}
	}

	t.Run("jadvaldagi sonlar bazadagi natija bilan bir xil", func(t *testing.T) {
		a := ask(t, "Samarqand va Buxoroni solishtir", "en", nil, Asker{})
		var want float64
		if err := pool.QueryRow(ctx, `SELECT value FROM calc.hithi WHERE run_id = $1 AND region = 1718 AND year = 2024`, a.Run.ID).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if got := a.Table.Rows[0][1]; got != voice(2).num(want, 1) {
			t.Errorf("Samarqand: %s, bazada %v", got, want)
		}
	})
	t.Run("suhbat davomi", func(t *testing.T) {
		a := ask(t, "Xorazmning zaif tomonlari nima?", "uz", nil, Asker{})
		a = ask(t, "Nega?", "uz", &a.Query, Asker{})
		if a.Query.Topic != TopicWeak || !strings.Contains(strings.Join(a.Text, " "), "isbotlamaydi") {
			t.Errorf("nega: %+v", a)
		}
		a = ask(t, "Buxoroda-chi?", "uz", &a.Query, Asker{})
		if a.Query.Topic != TopicWeak || a.Query.Regions[0] != 1706 {
			t.Errorf("Buxoroda-chi: %+v", a.Query)
		}
	})
	t.Run("o'z hududi", func(t *testing.T) {
		if a := ask(t, "Mening hududim qanday?", "uz", nil, Asker{Region: 1733}); len(a.Query.Regions) != 1 || a.Query.Regions[0] != 1733 {
			t.Errorf("%+v", a.Query)
		}
	})
	t.Run("tahlil hali yo'q", func(t *testing.T) {
		if a := ask(t, "Xorazm 2027 yilda qanday bo'ladi?", "uz", nil, Asker{Analytics: true}); a.Status != NoData {
			t.Errorf("%+v", a)
		}
	})
	t.Run("barcha tillar va mavzular", func(t *testing.T) {
		leak := regexp.MustCompile(`%!|\{[a-z]+\}|NaN`)
		for _, q := range []string{"Xorazm qanday?", "Navoiy kuchli tomoni", "Eng past hudud", "Samarqand va Navoiy", "Tengsizlik 2018", "Qaysi hudud eng ko'p o'sgan?",
			"Eng yuqori ish haqi qayerda?", "Samarqandda ishsizlik 2015 yildan beri qanday o'zgardi?", "Urgut tumani", "ITI nima?", "Yo'nalishlar qaysilar?", "Ma'lumot manbalari"} {
			for lang := range langs {
				a := ask(t, q, lang, nil, Asker{})
				text := strings.Join(a.Text, " ")
				if a.Status != Answered || leak.MatchString(text) || strings.Contains(text, "  ") {
					t.Errorf("%s (%s): %s %q", q, lang, a.Status, a.Text)
				}
			}
		}
	})
	t.Run("rasmiy sikl almashsa, javob yangilanadi", func(t *testing.T) {
		old := ask(t, "Xorazm qanday?", "uz", nil, Asker{}).Run.ID
		id, err := calc.NewRunner(pool, quiet).Run(ctx, calc.Request{Methodology: "1.0"})
		if err != nil {
			t.Fatal(err)
		}
		if got := ask(t, "Xorazm qanday?", "uz", nil, Asker{}).Run.ID; got != old {
			t.Errorf("e'lon qilinmagan sikldan javob berildi: %d", got)
		}
		if _, err := pool.Exec(ctx, `UPDATE calc.run SET status = CASE WHEN id = $1 THEN 'published' ELSE 'withdrawn' END::calc.run_status, published_at = now() WHERE id IN ($1, $2)`, id, old); err != nil {
			t.Fatal(err)
		}
		if got := ask(t, "Xorazm qanday?", "uz", nil, Asker{}).Run.ID; got != id {
			t.Errorf("yangi sikl %d, javob %d", id, got)
		}
	})
}

func TestDocuments(t *testing.T) {
	pool := published(t)
	ctx := context.Background()
	s := NewService(pool, quiet, nil)
	// Yuborilmagan (operator tekshirmagan) hujjat javobga tushmaydi.
	if _, err := pool.Exec(ctx, `UPDATE legal.document SET status = 'new'`); err != nil {
		t.Fatal(err)
	}
	const q = "Ichimlik suvi bo'yicha qanday topshiriqlar bor?"
	if a, err := s.Ask(ctx, q, "uz", nil, Asker{}); err != nil || a.Status != NoData {
		t.Fatalf("tekshirilmagan hujjat: %+v %v", a, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE legal.document SET status = 'sent'`); err != nil {
		t.Fatal(err)
	}
	a, err := s.Ask(ctx, q, "uz", nil, Asker{})
	if err != nil || a.Status != Answered || len(a.Quotes) == 0 || len(a.Sources) != len(a.Quotes) {
		t.Fatalf("%+v %v", a, err)
	}
	for _, x := range a.Quotes {
		if !strings.HasPrefix(x.Href, "https://lex.uz/") || x.Text == "" || x.Document == "" {
			t.Errorf("%+v", x)
		}
	}
	// Bitta savolda ham qiymat, ham hujjat so'ralsa, ikkalasi ham manbasi bilan qaytadi.
	a, err = s.Ask(ctx, "Sirdaryoda kambag'allik darajasi qancha va qanday qarorlar bor?", "uz", nil, Asker{})
	if err != nil || a.Status != Answered || len(a.Quotes) == 0 || len(a.Sources) != len(a.Quotes)+1 ||
		a.Sources[0].Kind != "indicator" || !strings.Contains(a.Text[0], "Sirdaryo viloyati") {
		t.Errorf("%+v %v", a, err)
	}
	a, err = s.Ask(ctx, "Ichimlik suvi bo'yicha qanday topshiriqlar bor va qaysi hududlarda suv bilan ta'minlanganlik eng past?", "uz", nil, Asker{})
	if err != nil || len(a.Quotes) == 0 || a.Table == nil || !strings.Contains(a.Text[0], "eng past") {
		t.Errorf("%+v %v", a, err)
	}
	a, err = s.Ask(ctx, "Kambag'allik bo'yicha oxirgi farmonda nima deyilgan va bu ko'rsatkich Xorazmda qanday o'zgargan?", "uz", nil, Asker{})
	if err != nil || len(a.Quotes) == 0 || !strings.Contains(a.Text[0], "2021-yilda") {
		t.Errorf("%+v %v", a, err)
	}
	a, err = s.Ask(ctx, "Sirdaryo hokimligiga oxirgi oyda qanday topshiriqlar yuklatilgan?", "uz", nil, Asker{})
	if err != nil || len(a.Quotes) == 0 || !a.Query.Recent {
		t.Errorf("%+v %v", a, err)
	}
}

// TestModel soxta model serveri bilan: vosita tanlash, argumentlarni tekshirish va qoidalarga qaytish.
func TestModel(t *testing.T) {
	pool := published(t)
	var reply, conclusion string // reja (qadamlar ro'yxati) va xulosa
	var calls int
	var asked, results string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var in struct {
			Model    string
			Messages []struct{ Role, Content string }
			Tools    []struct {
				Function struct{ Name string }
			}
			Choice string `json:"tool_choice"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Model != "sinov" || len(in.Messages) != 2 ||
			(len(in.Tools) == 1) != (in.Choice == "required") || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer kalit" {
			t.Errorf("so'rov: %s %+v %v", r.URL.Path, in, err)
		}
		answer := map[string]any{"content": conclusion}
		if len(in.Tools) == 1 {
			asked = in.Messages[1].Content
			answer = map[string]any{"tool_calls": []any{map[string]any{"function": map[string]string{"name": "run", "arguments": `{"steps":` + reply + `}`}}}}
		} else {
			results = in.Messages[1].Content
		}
		if reply == "" {
			http.Error(w, "band", http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": answer}}})
	}))
	defer srv.Close()
	ask := func(t *testing.T, question string, prev *Query, who Asker) *Answer {
		t.Helper()
		calls, asked, results = 0, "", ""
		s := NewService(pool, quiet, NewModel(srv.URL+"/v1/", "sinov", "kalit", time.Second))
		a, err := s.Ask(context.Background(), question, "uz", prev, who)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	const hard = "Navoiydagi vaziyatni batafsil tahlil qilib odamlarga tushuntirib ber"
	const many = "Batafsil tahlil qilib odamlarga tushuntirib bering, iltimos"
	const weak = "Xorazmning zaif tomonlari nima va nega?"

	for _, c := range []struct {
		name, question string
		reply          string
		by             string
		topic          Topic
		calls          int
	}{
		{"salomlashishda model chaqirilmaydi", "Salom", `[{"tool":"not_available"}]`, "rules", TopicAbout, 0},
		{"mavzudan tashqari savolda ham", "Bugun ob-havo qanday?", `[{"tool":"ranking","order":"high"}]`, "rules", TopicNone, 0},
		{"model vosita tanlaydi", hard, `[{"tool":"region_profile","region":"navoiy"}]`, "model", TopicRegion, 1},
		{"hudud qoidalardan to'ldiriladi", weak, `[{"tool":"strengths_weaknesses","side":"weak"}]`, "model", TopicWeak, 1},
		{"mavjud bo'lmagan hudud qabul qilinmaydi", hard, `[{"tool":"compare_regions","regions":["parij","london"]}]`, "rules", TopicNone, 1},
		{"savoldagi hudud almashtirilmaydi", hard, `[{"tool":"region_profile","region":"xorazm"}]`, "rules", TopicNone, 1},
		{"ro'yxatga berilgan bitta hudud ham tekshiriladi", hard, `[{"tool":"ranking","order":"high","region":"navoiy"},{"tool":"region_profile","region":"$1"}]`, "rules", TopicNone, 1},
		{"noma'lum vosita qabul qilinmaydi", hard, `[{"tool":"drop_table"}]`, "rules", TopicNone, 1},
		{"noma'lum ko'rsatkich almashtirilmaydi", hard, `[{"tool":"ranking","order":"high","indicator":"baxt darajasi"}]`, "rules", TopicNone, 1},
		{"buzuq JSON", hard, `[Navoiy yaxshi]`, "rules", TopicNone, 1},
		{"vosita tanlanmagan", hard, `[]`, "rules", TopicNone, 1},
		{"model band bo'lsa qoidalar ishlaydi", weak, "", "rules", TopicWeak, 1},
		{"model bilmasa, javob to'qilmaydi", hard, `[{"tool":"not_available"}]`, "model", TopicNone, 1},
		{"qoidalar aniq tushungan savol yo'qolmaydi", weak, `[{"tool":"not_available"}]`, "rules", TopicWeak, 1},
		{"prognoz model orqali ham yopiq", hard, `[{"tool":"forecast","region":"navoiy"}]`, "model", TopicForecast, 1},
		{"xavf zonalari ham yopiq", hard, `[{"tool":"risk_zones"}]`, "model", TopicRisk, 1},
		{"Jini respublika bo'yicha", hard, `[{"tool":"ranking","order":"high","indicator":"Jini koeffitsiyenti"}]`, "model", TopicNational, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			reply = c.reply
			a := ask(t, c.question, nil, Asker{})
			if a.By != c.by || a.Query.Topic != c.topic || calls != c.calls {
				t.Errorf("by=%s topic=%s chaqiruv=%d; kutilgan %s %s %d", a.By, a.Query.Topic, calls, c.by, c.topic, c.calls)
			}
			if (c.topic == TopicForecast || c.topic == TopicRisk) && a.Status != Forbidden {
				t.Errorf("yopiq ma'lumot: %+v", a)
			}
		})
	}

	t.Run("keyingi qadam oldingisining natijasiga tayanadi", func(t *testing.T) {
		reply = `[{"tool":"ranking","order":"low","region":"$1"},{"tool":"strengths_weaknesses","region":"$1","side":"weak"},{"tool":"ranking","order":"high","indicator":"baxt darajasi"}]`
		conclusion = ""
		a := ask(t, many, nil, Asker{})
		if len(a.Tools) != 2 || len(a.Parts) != 3 || a.Parts[2].Status != NoData || a.Summary != "" || len(a.Query.Regions) != 1 {
			t.Fatalf("%v %+v", a.Tools, a)
		}
		if lowest := a.Parts[0].Table.Rows[0][1]; !strings.HasPrefix(a.Parts[1].Text[0], lowest) {
			t.Errorf("%s ≠ %s", a.Parts[1].Text[0], lowest)
		}
		reply = `[{"tool":"ranking","order":"high"},{"tool":"compare_regions","regions":["$1","$1.last"]}]`
		if a = ask(t, "Eng yaxshi va eng yomon hudud, ularni batafsil solishtir", nil, Asker{}); len(a.Parts) != 2 {
			t.Errorf("%v", a.Tools)
		}
	})
	t.Run("aytilgan hududlar ichidan birinchisi olinadi", func(t *testing.T) {
		reply = `[{"tool":"ranking","order":"high","indicator":"ishsizlik darajasi","regions":["navoiy","xorazm"]},{"tool":"region_profile","region":"$1"}]`
		a := ask(t, many, nil, Asker{})
		if len(a.Parts) != 2 || !strings.Contains(a.Parts[0].Text[2], strings.Split(a.Parts[1].Text[0], ",")[0]+" qiymati") {
			t.Errorf("%+v", a.Parts)
		}
	})
	t.Run("o'ziga havola hududsiz so'rov bo'lib qoladi", func(t *testing.T) {
		reply = `[{"tool":"trend","region":"$1","indicator":"HITHI umumiy ball"},{"tool":"region_profile","region":"$1"}]`
		if a := ask(t, many, nil, Asker{}); len(a.Tools) != 2 {
			t.Errorf("%v", a.Tools)
		}
	})
	t.Run("havola ochilmasa, qadam bajarilmaydi", func(t *testing.T) {
		reply = `[{"tool":"explain","term":"hithi"},{"tool":"region_profile","region":"$1"}]`
		if a := ask(t, many, nil, Asker{}); len(a.Tools) != 1 || a.Tools[0] != "explain" {
			t.Errorf("%v", a.Tools)
		}
	})
	t.Run("xulosadagi son tekshiriladi", func(t *testing.T) {
		reply = `[{"tool":"region_profile","region":"navoiy"},{"tool":"region_profile","region":"xorazm"}]`
		conclusion = "Navoiy viloyati 999,9 ball oldi."
		a := ask(t, many, nil, Asker{})
		if a.Summary != "" || !strings.Contains(results, "RESULT 2") {
			t.Fatalf("to'qilgan son o'tdi: %q", a.Summary)
		}
		_, score, _ := strings.Cut(a.Parts[0].Text[0], "HITHI ")
		score, _, _ = strings.Cut(score, " ball")
		conclusion = "Navoiy viloyatining HITHI bali " + score + "."
		if a = ask(t, many, nil, Asker{}); a.Summary != conclusion {
			t.Errorf("to'g'ri xulosa o'tmadi: %q", conclusion)
		}
		conclusion = "Navoiy viloyatining farqi " + strings.TrimLeft(strings.Fields(a.Parts[0].Text[1])[3], "+−") + " ball."
		if a = ask(t, many, nil, Asker{}); a.Summary != "" {
			t.Errorf("farq ball o'rnida o'tdi: %q", a.Summary)
		}
		conclusion = "Xorazm viloyatining HITHI bali " + score + "."
		if a = ask(t, many, nil, Asker{}); a.Summary != "" {
			t.Errorf("boshqa hududning soni o'tdi: %q", a.Summary)
		}
	})
	t.Run("yopiq natija modelga yuborilmaydi", func(t *testing.T) {
		reply = `[{"tool":"forecast","region":"navoiy"},{"tool":"region_profile","region":"navoiy"}]`
		if ask(t, many, nil, Asker{Analytics: true}); results != "" {
			t.Errorf("yuborildi: %s", results)
		}
	})
	t.Run("shaxsiy raqam yuborilmaydi", func(t *testing.T) {
		reply = `[{"tool":"region_profile","region":"navoiy"}]`
		ask(t, many+" menga yozing ism@pochta.uz yoki +998 90 123 45 67, 2015 2024 yillar", &Query{Topic: TopicRegion, Regions: []int{1733}}, Asker{})
		if strings.Contains(asked, "@") || strings.Contains(asked, "123") || !strings.Contains(asked, "2015 2024") || !strings.Contains(asked, "region, xorazm") {
			t.Errorf("yuborilgan matn: %s", asked)
		}
	})
}
