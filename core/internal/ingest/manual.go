package ingest

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/quality"
)

// Document — qo'lda kiritilgan qiymatning asosi. Barcha maydonlar majburiy.
type Document struct {
	Title  string `json:"title"`
	Number string `json:"number"`
	Date   string `json:"date"` // YYYY-MM-DD
}

// Ref qiymat yonida saqlanadigan qisqa rekvizit.
func (d Document) Ref() string {
	return fmt.Sprintf("%s, №%s, %s", d.Title, d.Number, d.Date)
}

// Entry — bitta indikator va yil uchun hududlar jadvali.
type Entry struct {
	Indicator string   `json:"indicator"`
	Year      int      `json:"year"`
	Source    string   `json:"source"` // ref.data_source kodi
	Document  Document `json:"document"`
	Values    []struct {
		Region int      `json:"region"`
		Value  *float64 `json:"value"`
	} `json:"values"`
	// DryRun — faqat tekshirish.
	DryRun bool `json:"dry_run"`
	// Quarantine — kritik topilma bo'lsa rad etish o'rniga karantinga qo'yish.
	Quarantine bool `json:"quarantine"`
}

// EntryResult — tekshiruv va yozuv natijasi.
type EntryResult struct {
	IngestID int64           `json:"ingest_id,omitempty"`
	Saved    bool            `json:"saved"`
	Counts   quality.Counts  `json:"counts"`
	Findings []EntryFindings `json:"findings"`
}

type EntryFindings struct {
	Rule     string           `json:"rule"`
	Severity quality.Severity `json:"severity"`
	Region   *int             `json:"region"`
	Message  string           `json:"message"`
}

func (e *Entry) validate(today time.Time) error {
	d := &e.Document
	d.Title, d.Number = strings.TrimSpace(d.Title), strings.TrimSpace(d.Number)
	if d.Title == "" || d.Number == "" || len([]rune(d.Title)) > 500 || len([]rune(d.Number)) > 100 {
		return fmt.Errorf("%w: asos hujjatning nomi va raqami majburiy", ErrInvalid)
	}
	date, err := time.Parse(time.DateOnly, d.Date)
	if err != nil || date.After(today) {
		return fmt.Errorf("%w: hujjat sanasi YYYY-MM-DD ko'rinishida va bugundan kech bo'lmasligi kerak", ErrInvalid)
	}
	if len(e.Values) == 0 {
		return fmt.Errorf("%w: kamida bitta hudud qiymati kiritilishi kerak", ErrInvalid)
	}
	if e.Source == "" {
		return fmt.Errorf("%w: ma'lumot manbasi ko'rsatilishi kerak", ErrInvalid)
	}
	return nil
}

// Manual operator kiritgan jadvalni tekshiradi va yozadi. Kritik topilma bo'lsa, hech narsa
// yozilmaydi (Saved = false) — operator qiymatni shu zahoti tuzatadi yoki karantinga yuboradi.
func (s *Service) Manual(ctx context.Context, e Entry, actor *Actor) (EntryResult, error) {
	var out EntryResult
	started := s.now()
	if err := e.validate(started); err != nil {
		return out, err
	}
	b := quality.Batch{Manual: true, MaxYear: started.Year()}
	for _, v := range e.Values {
		if v.Value != nil {
			b.Rows = append(b.Rows, quality.Row{Region: strconv.Itoa(v.Region), Year: e.Year,
				Value: strconv.FormatFloat(*v.Value, 'g', -1, 64)})
		}
	}
	if len(b.Rows) == 0 {
		return out, fmt.Errorf("%w: kamida bitta hudud qiymati kiritilishi kerak", ErrInvalid)
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockIndicator(ctx, tx, e.Indicator); err != nil {
			return err
		}
		ind, err := indicator(ctx, tx, e.Indicator)
		if err != nil {
			return err
		}
		var known bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ref.data_source WHERE code = $1)`, e.Source).Scan(&known); err != nil {
			return err
		}
		if !known {
			return fmt.Errorf("%w: manba %q reyestrda yo'q", ErrInvalid, e.Source)
		}
		sc, err := scope(ctx, tx)
		if err != nil {
			return err
		}
		cur, err := current(ctx, tx, e.Indicator)
		if err != nil {
			return err
		}
		p := quality.PlanBatch(ind, cur, b, sc)
		out.Counts = p.Counts
		out.Findings = make([]EntryFindings, 0, len(p.Findings))
		for _, f := range p.Findings {
			out.Findings = append(out.Findings, EntryFindings{f.Rule, f.Severity, f.Region, f.Message})
		}
		// Noto'g'ri qator operatorning xatosi: qisman yozish o'rniga butun jadval qaytariladi.
		if e.DryRun || p.Counts.Rejected > 0 || (p.Critical() && !e.Quarantine) {
			return nil
		}
		out.IngestID, err = s.apply(ctx, tx, source{code: e.Source, kind: "manual", document: &e.Document,
			actor: actor, started: started}, e.Indicator, p)
		if err != nil {
			return err
		}
		out.Saved = true
		return audit.Record(ctx, tx, event(actor, "ingest.manual", "indicator", e.Indicator, map[string]any{
			"year": e.Year, "ingest": out.IngestID, "written": len(p.Write), "quarantined": p.Counts.Quarantined,
			"document": e.Document.Ref()}))
	})
	return out, err
}
