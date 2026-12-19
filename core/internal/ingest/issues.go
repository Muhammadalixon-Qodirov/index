package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/audit"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/quality"
)

// ScanResult — to'liq skanerlash natijasi.
type ScanResult struct {
	Indicators int            `json:"indicators"`
	Found      int            `json:"found"`
	New        int            `json:"new"`
	ByRule     map[string]int `json:"by_rule"`
}

// Scan bazadagi barcha faol indikatorlarni qayta tekshiradi. Qiymatlar o'zgartirilmaydi.
func (s *Service) Scan(ctx context.Context, actor *Actor) (ScanResult, error) {
	res := ScanResult{ByRule: map[string]int{}}
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		sc, err := scope(ctx, tx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT i.code, i.name_uz, coalesce(i.unit_uz, ''),
			       coalesce(array_agg(o.region ORDER BY o.year, o.region) FILTER (WHERE o.region IS NOT NULL), '{}'),
			       coalesce(array_agg(o.year::int ORDER BY o.year, o.region) FILTER (WHERE o.region IS NOT NULL), '{}'),
			       coalesce(array_agg(o.value ORDER BY o.year, o.region) FILTER (WHERE o.region IS NOT NULL), '{}')
			FROM ref.indicator i LEFT JOIN obs.observation o ON o.indicator = i.code
			WHERE i.status = 'active' GROUP BY i.code ORDER BY i.code`)
		if err != nil {
			return err
		}
		var findings []quality.Finding
		for rows.Next() {
			var ind quality.Indicator
			var regions, years []int
			var values []float64
			if err := rows.Scan(&ind.Code, &ind.Name, &ind.Unit, &regions, &years, &values); err != nil {
				return err
			}
			m := make(map[quality.Key]float64, len(values))
			for i, v := range values {
				m[quality.Key{Region: regions[i], Year: years[i]}] = v
			}
			for _, is := range quality.Check(ind, m, sc) {
				findings = append(findings, quality.Finding{Issue: is})
			}
			res.Indicators++
		}
		if err := rows.Err(); err != nil {
			return err
		}
		low, err := lowVariation(ctx, tx)
		if err != nil {
			return err
		}
		for _, f := range append(findings, low...) {
			isNew, err := saveFinding(ctx, tx, f, nil)
			if err != nil {
				return err
			}
			res.Found++
			res.ByRule[f.Rule]++
			if isNew {
				res.New++
			}
		}
		return audit.Record(ctx, tx, event(actor, "quality.scan", "panel", "", map[string]any{"found": res.Found, "new": res.New}))
	})
	return res, err
}

// lowVariation — VR-15: oxirgi hisob sikllarida hududlarni deyarli farqlamaydigan yo'nalishlar.
func lowVariation(ctx context.Context, tx pgx.Tx) ([]quality.Finding, error) {
	rows, err := tx.Query(ctx, `
		SELECT r.methodology, d.direction, d.year::int, stddev_samp(d.score) / avg(d.score) AS cv
		FROM (SELECT DISTINCT ON (methodology) id, methodology FROM calc.run
		      WHERE status IN ('succeeded', 'published') ORDER BY methodology, id DESC) r
		JOIN calc.direction_score d ON d.run_id = r.id
		JOIN ref.methodology_version m ON m.version = r.methodology AND m.last_year = d.year
		GROUP BY r.methodology, d.direction, d.year
		HAVING avg(d.score) > 0 AND stddev_samp(d.score) / avg(d.score) < $1
		ORDER BY 1, 2`, quality.MinVariation)
	if err != nil {
		return nil, err
	}
	var out []quality.Finding
	for rows.Next() {
		var methodology, direction string
		var year int
		var cv float64
		if err := rows.Scan(&methodology, &direction, &year, &cv); err != nil {
			return nil, err
		}
		y := year
		out = append(out, quality.Finding{Issue: quality.Issue{
			Rule: quality.RuleVariation, Severity: quality.Warning, Year: &y,
			Message: fmt.Sprintf("%s yo'nalishi (metodologiya %s, %d): hududlararo variatsiya %.2f%%", direction, methodology, year, cv*100),
			Details: map[string]any{"direction": direction, "methodology": methodology, "cv": cv},
			Fingerprint: strings.Join([]string{quality.RuleVariation, methodology, direction, strconv.Itoa(year),
				strconv.FormatFloat(cv, 'f', 4, 64)}, "|"),
		}})
	}
	return out, rows.Err()
}

const minComment = 5

// Resolve muammoni operator izohi bilan yopadi. Karantindagi qiymat uchun accept (yozish) yoki
// reject (yozmaslik), boshqa muammolar uchun dismiss.
func (s *Service) Resolve(ctx context.Context, id int64, action, comment string, actor *Actor) error {
	comment = strings.TrimSpace(comment)
	if len([]rune(comment)) < minComment {
		return fmt.Errorf("%w: izoh kamida %d belgi bo'lishi kerak", ErrInvalid, minComment)
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var rule string
		var code *string
		var detected time.Time
		var resolved *time.Time
		var raw []byte
		err := tx.QueryRow(ctx, `
			SELECT rule, indicator, detected_at, resolved_at, pending FROM obs.validation_issue WHERE id = $1 FOR UPDATE`, id).
			Scan(&rule, &code, &detected, &resolved, &raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: muammo %d", ErrNotFound, id)
		}
		if err != nil {
			return err
		}
		if resolved != nil {
			return fmt.Errorf("%w: muammo allaqachon yopilgan", ErrConflict)
		}
		written := 0
		switch {
		case raw == nil && action != "dismiss":
			return fmt.Errorf("%w: karantinda qiymat yo'q, faqat dismiss mumkin", ErrInvalid)
		case raw != nil && action != "accept" && action != "reject":
			return fmt.Errorf("%w: karantindagi qiymat uchun accept yoki reject tanlang", ErrInvalid)
		case action == "accept":
			var p pendingCells
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			if err := lockIndicator(ctx, tx, *code); err != nil {
				return err
			}
			// Karantindan keyin yangi qiymat yozilgan bo'lsa, eski karantin uni bosib ketmasligi kerak.
			for _, c := range p.Cells {
				var newer bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM obs.observation
					WHERE indicator = $1 AND region = $2 AND year = $3 AND updated_at > $4)`,
					*code, c.Region, c.Year, detected).Scan(&newer); err != nil {
					return err
				}
				if newer {
					return fmt.Errorf("%w: %d hududining %d-yil qiymati karantindan keyin yangilangan, reject tanlang",
						ErrConflict, c.Region, c.Year)
				}
			}
			if err := writeCells(ctx, tx, *code, p.origin, p.Cells); err != nil {
				return err
			}
			written = len(p.Cells)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE obs.validation_issue SET resolved_at = now(), resolved_by = $2, resolution = $3, action = $4 WHERE id = $1`,
			id, actor.id(), comment, action); err != nil {
			return err
		}
		return audit.Record(ctx, tx, event(actor, "quality.resolve", "validation_issue", strconv.FormatInt(id, 10),
			map[string]any{"rule": rule, "action": action, "comment": comment, "written": written}))
	})
}
