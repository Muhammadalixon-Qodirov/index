// Package ask — savol-javob yordamchisi.
//
// Javobdagi har bir raqam rasmiy hisob siklidan, statistik bazadan yoki operator tekshirgan hujjatdan
// olinadi va manbasi ko'rsatiladi. Til modeli (sozlangan bo'lsa) faqat savolga mos vositalarni
// tanlaydi: u javob yozmaydi, shuning uchun raqam to'qib chiqara olmaydi.
package ask

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Status — javob holati.
type Status string

const (
	Answered  Status = "answered"
	NoData    Status = "no_data"   // tizimda bunday ma'lumot yo'q
	Forbidden Status = "forbidden" // yopiq qism
)

// Source — javob asosi. Href «/» bilan boshlansa, sayt ichidagi sahifa.
type Source struct {
	Kind  string `json:"kind"` // run | indicator | analysis | district | document | method
	Label string `json:"label"`
	Href  string `json:"href,omitempty"`
}

type Table struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// Quote — hujjatdan aynan olingan band.
type Quote struct {
	Document string `json:"document"`
	Title    string `json:"title"`
	Adopted  string `json:"adopted"`
	Clause   string `json:"clause,omitempty"`
	Text     string `json:"text,omitempty"`
	Deadline string `json:"deadline,omitempty"`
	Href     string `json:"href"`
}

type Answer struct {
	Status  Status   `json:"status"`
	Text    []string `json:"text"`
	Table   *Table   `json:"table,omitempty"`
	Quotes  []Quote  `json:"quotes,omitempty"`
	Sources []Source `json:"sources"`
	Suggest []string `json:"suggest,omitempty"`
	Query   Query    `json:"query"`
	By      string   `json:"by"`              // rules | model — savolni kim tushungani
	Tools   []string `json:"tools,omitempty"` // model tanlagan vositalar
	Run     *Run     `json:"run,omitempty"`
}

// Asker — savol beruvchining huquqi va hududi.
type Asker struct {
	Analytics bool // prognoz va xavf zonalari
	Region    int
}

type Service struct {
	db    *pgxpool.Pool
	log   *slog.Logger
	model *Model

	mu     sync.Mutex
	facts  *facts
	reader *Reader
	slots  chan struct{}
	now    func() time.Time
}

// NewService model nil bo'lsa faqat qoidalar bilan ishlaydi.
func NewService(db *pgxpool.Pool, log *slog.Logger, model *Model) *Service {
	return &Service{db: db, log: log, model: model, slots: make(chan struct{}, 4), now: time.Now}
}

// load joriy rasmiy siklni topadi; u almashgan bo'lsa natijalar qayta o'qiladi.
func (s *Service) load(ctx context.Context) (*facts, *Reader, error) {
	var run Run
	err := s.db.QueryRow(ctx, `
		SELECT r.id, r.methodology, r.published_at, m.first_year, m.last_year
		FROM calc.run r JOIN ref.methodology_version m ON m.version = r.methodology
		WHERE m.is_current AND r.status = 'published' ORDER BY r.id DESC LIMIT 1`).
		Scan(&run.ID, &run.Methodology, &run.PublishedAt, &run.FirstYear, &run.LastYear)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNoRun
	}
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.facts != nil && s.facts.run.ID == run.ID {
		return s.facts, s.reader, nil
	}
	f, err := loadFacts(ctx, s.db, run)
	if err != nil {
		return nil, nil, err
	}
	c, err := s.catalog(ctx)
	if err != nil {
		return nil, nil, err
	}
	s.facts, s.reader = f, NewReader(c, run.LastYear)
	return s.facts, s.reader, nil
}

func (s *Service) catalog(ctx context.Context) (Catalog, error) {
	var c Catalog
	rows, err := s.db.Query(ctx, `SELECT code, region, is_city, ARRAY[name_uz, name_ru, name_en] FROM ref.district ORDER BY code`)
	if err != nil {
		return c, err
	}
	var d Place
	if _, err = pgx.ForEachRow(rows, []any{&d.Code, &d.Region, &d.City, &d.Names}, func() error {
		c.Districts = append(c.Districts, Place{d.Code, d.Region, d.City, append([]string(nil), d.Names...)})
		return nil
	}); err != nil {
		return c, err
	}
	rows, err = s.db.Query(ctx, `
		SELECT code, direction, orientation::text, ARRAY[name_uz, coalesce(name_ru, ''), coalesce(name_en, '')]
		FROM ref.indicator i WHERE status <> 'excluded' OR EXISTS (SELECT 1 FROM ref.headline h WHERE h.indicator = i.code)
		ORDER BY direction, ordinal`)
	if err != nil {
		return c, err
	}
	var i Indicator
	_, err = pgx.ForEachRow(rows, []any{&i.Code, &i.Direction, &i.Orientation, &i.Names}, func() error {
		c.Indicators = append(c.Indicators, Indicator{Code: i.Code, Direction: i.Direction, Orientation: i.Orientation,
			Names: append([]string(nil), i.Names...)})
		return nil
	})
	return c, err
}

// Ask savolga javob beradi. prev — suhbatdagi oldingi savol.
func (s *Service) Ask(ctx context.Context, question, lang string, prev *Query, who Asker) (*Answer, error) {
	f, reader, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	start := s.now()
	u := reader.Read(question, prev, who.Region)
	queries, by, tools, partial := []Query{u.Query}, "rules", []string(nil), false
	if s.model != nil && !u.Final {
		if qs, names, lost := s.choose(ctx, question, prev, u, f, reader); len(qs) > 0 {
			queries, by, tools, partial = qs, "model", names, lost
		}
	}
	w := &writer{voice: voice(langs[lang]), f: f, db: s.db, who: who, today: s.now(), reader: reader}
	answers := make([]*Answer, 0, len(queries))
	for _, q := range queries {
		x, err := w.answer(ctx, q)
		if err != nil {
			return nil, err
		}
		answers = append(answers, x)
	}
	a, q := merge(answers), queries[0]
	if partial {
		a.Text = append(a.Text, w.say("Savolning bir qismi bo‘yicha tizimda ma’lumot topilmadi.", "По части вопроса в системе данных нет.", "The system has no data for part of the question."))
	}
	for i, t := range a.Text {
		a.Text[i] = strings.ReplaceAll(t, "..", ".") // «тыс. чел.» gap oxirida
	}
	a.Query, a.By, a.Tools, a.Run = q, by, tools, &f.run
	if a.Status != Answered {
		a.Suggest = w.examples()
	}
	// Savol matni jurnalga yozilmaydi: unda shaxsiy ma'lumot bo'lishi mumkin.
	s.log.Info("savol", "topic", q.Topic, "by", by, "tools", tools, "status", a.Status, "took", s.now().Sub(start))
	return a, nil
}

// choose modelga vositalarni tanlatadi va tanlovni tekshiradi. Model band yoki ishlamayotgan bo'lsa
// yoki yaroqli vosita tanlamasa, bo'sh ro'yxat qaytadi va qoidalar natijasi qoladi.
func (s *Service) choose(ctx context.Context, question string, prev *Query, u Understanding, f *facts, r *Reader) (out []Query, names []string, lost bool) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return nil, nil, false
	}
	calls, err := s.model.Choose(ctx, instructions(f), previous(prev, f, r)+mask(question), toolset(f))
	if err != nil {
		s.log.Warn("til modeli javob bermadi", "err", err)
		return nil, nil, false
	}
	for _, c := range calls[:min(len(calls), maxCalls)] {
		q, ok := r.query(c, u.Query, question, f)
		if !ok {
			s.log.Warn("vosita argumentlari yaroqsiz", "tool", c.Tool)
			lost = true
			continue
		}
		if slices.ContainsFunc(out, func(x Query) bool { return reflect.DeepEqual(x, q) }) {
			continue
		}
		out, names = append(out, q), append(names, c.Tool)
	}
	// Model «ma'lumot yo'q» desa-yu, qoidalar savolni aniq tushungan bo'lsa, qoidalarga ishonamiz.
	if len(out) == 1 && out[0].Topic == TopicNone && u.Sure && u.Query.Topic != TopicNone {
		return nil, nil, false
	}
	return out, names, lost
}

// check model tanlagan kodlarni reyestr bilan solishtiradi: mavjud bo'lmagan kod qabul qilinmaydi.
func (r *Reader) check(q Query, run Run) (Query, bool) {
	known := false
	for _, t := range Topics {
		known = known || t == q.Topic
	}
	if !known {
		return Query{}, false
	}
	var regions []int
	for _, c := range q.Regions {
		if _, ok := regionStems[c]; ok || c == cityCode || c == provinceCode {
			regions = append(regions, c)
		}
	}
	q.Regions = regions
	if q.Direction != "" && first([]word{{raw: q.Direction}}, directionCodes) == "" {
		q.Direction = ""
	}
	if _, ok := unequal[q.Indicator]; ok {
		return Query{Topic: TopicNational, Indicator: q.Indicator, Year: q.Year}, true // hududlar bo'yicha e'lon qilinmaydi
	}
	if q.Indicator != "" && r.orientation(q.Indicator) == "" {
		q.Indicator = ""
	}
	if q.Indicator != "" {
		q.Direction = ""
	}
	if q.Order != "high" && q.Order != "low" {
		q.Order = ""
	}
	if q.Year != 0 && (q.Year < 1990 || q.Year > 2100) {
		q.Year = 0
	}
	if q.Year > run.LastYear && (q.Topic == TopicRegion || q.Topic == TopicRanking) && q.Indicator == "" {
		q.Topic = TopicForecast
	}
	n := len(q.Regions)
	switch q.Topic {
	case TopicRegion, TopicWeak, TopicStrong:
		if n == 0 {
			return Query{}, false
		}
	case TopicValue:
		if q.Indicator == "" {
			return Query{}, false
		}
		if n == 0 {
			q.Topic, q.Order = TopicRanking, "high"
		}
	case TopicNational:
		if q.Indicator == "" {
			return Query{}, false
		}
	case TopicCompare:
		if n < 2 {
			return Query{}, false
		}
	case TopicRanking:
		if q.Order == "" {
			q.Order = "high"
		}
	case TopicAbout:
		if _, ok := about[q.Term]; !ok {
			return Query{}, false
		}
	}
	return q, true
}

var directionCodes = func() []entry {
	var out []entry
	for _, d := range directionStems {
		out = append(out, entry{d.code, "=" + d.code})
	}
	return out
}()

func itoa(i int) string { return strconv.Itoa(i) }
