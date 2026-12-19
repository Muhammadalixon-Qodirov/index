package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/quality"
)

const (
	nationalCode    = "1700"
	maxDatasetBytes = 20 << 20
	fetchAttempts   = 3
)

// ErrDatasetNotFound — SIAT da bunday raqamli to'plam yo'q.
var ErrDatasetNotFound = errors.New("SIAT to'plami topilmadi")

// ErrUpstream — manba javob bermadi yoki javobi kutilgan shaklda emas.
var ErrUpstream = errors.New("SIAT manbasidan olib bo'lmadi")

// Dataset — SIAT to'plamining INDEX uchun zarur qismi.
type Dataset struct {
	ID        int
	Name      string
	Unit      string
	Period    string
	Modified  string
	ETag      string
	SHA256    string
	Rows      []quality.Row // viloyat kesimi
	National  map[int]float64
	Districts int // tuman qatorlari (hozircha ishlatilmaydi)
	body      []byte
}

// SIAT — Milliy statistika qo'mitasining ochiq to'plamlari mijozi.
type SIAT struct {
	base  string
	http  *http.Client
	delay time.Duration // qayta urinishlar orasidagi boshlang'ich kutish
}

func NewSIAT(baseURL string) *SIAT {
	return &SIAT{
		base: strings.TrimRight(baseURL, "/"),
		http: &http.Client{
			Timeout: 45 * time.Second,
			CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if len(via) > 3 || r.URL.Host != via[0].URL.Host {
					return errors.New("boshqa manzilga yo'naltirish rad etildi")
				}
				return nil
			},
		},
		delay: time.Second,
	}
}

// URL to'plamning ochiq manzili.
func (s *SIAT) URL(dataset int) string {
	return fmt.Sprintf("%s/media/uploads/sdmx/sdmx_data_%d.json", s.base, dataset)
}

// Fetch to'plamni yuklaydi. etag berilsa va manba yangilanmagan bo'lsa — (nil, nil).
func (s *SIAT) Fetch(ctx context.Context, dataset int, etag string) (*Dataset, error) {
	var last error
	for attempt := range fetchAttempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(s.delay << (attempt - 1)):
			}
		}
		d, retry, err := s.fetchOnce(ctx, dataset, etag)
		switch {
		case err == nil || errors.Is(err, ErrDatasetNotFound) || ctx.Err() != nil:
			return d, err
		case !retry:
			return nil, fmt.Errorf("%w: %w", ErrUpstream, err)
		}
		last = err
	}
	return nil, fmt.Errorf("%w: %d urinish: %w", ErrUpstream, fetchAttempts, last)
}

func (s *SIAT) fetchOnce(ctx context.Context, dataset int, etag string) (_ *Dataset, retry bool, _ error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL(dataset), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "open-data-client/1.0")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	res, err := s.http.Do(req)
	if err != nil {
		return nil, ctx.Err() == nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotModified:
		return nil, false, nil
	case res.StatusCode == http.StatusNotFound:
		return nil, false, fmt.Errorf("%w: %d", ErrDatasetNotFound, dataset)
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return nil, true, fmt.Errorf("HTTP %d", res.StatusCode)
	case res.StatusCode != http.StatusOK:
		return nil, false, fmt.Errorf("kutilmagan javob: HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxDatasetBytes+1))
	if err != nil {
		return nil, true, err
	}
	if len(body) > maxDatasetBytes {
		return nil, false, fmt.Errorf("to'plam hajmi %d MiB dan katta", maxDatasetBytes>>20)
	}
	d, err := parseSIAT(body)
	if err != nil {
		return nil, false, err
	}
	d.ID, d.ETag = dataset, res.Header.Get("ETag")
	return d, false, nil
}

var (
	yearKey      = regexp.MustCompile(`^\d{4}$`)
	districtCode = regexp.MustCompile(`^17\d{5}(\d{3})?$`) // tuman yoki undan quyi birlik
)

// privateMeta — mas'ul xodimga oid maydonlar saqlanmaydi.
var privateMeta = regexp.MustCompile(`(?i)mas.?ul|telefon|pochta`)

func parseSIAT(body []byte) (*Dataset, error) {
	var doc []struct {
		Metadata []struct {
			Name  string `json:"name_uz"`
			Value any    `json:"value_uz"`
		} `json:"metadata"`
		Data []map[string]any `json:"data"`
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("SIAT javobi kutilgan JSON emas: %w", err)
	}
	if len(doc) != 1 || len(doc[0].Data) == 0 {
		return nil, errors.New("SIAT javobi tuzilishi o'zgargan: bitta to'plam va uning qatorlari kutilgan")
	}
	sum := sha256.Sum256(body)
	d := &Dataset{National: map[int]float64{}, SHA256: hex.EncodeToString(sum[:])}
	meta := map[string]string{}
	for _, m := range doc[0].Metadata {
		if m.Value == nil || privateMeta.MatchString(m.Name) {
			continue
		}
		meta[m.Name] = strings.TrimSpace(fmt.Sprint(m.Value))
	}
	for name, v := range meta {
		switch n := strings.ToLower(name); {
		case strings.Contains(n, "plami nomi"):
			d.Name = v
		case strings.Contains(n, "birligi"):
			d.Unit = v
		case strings.HasPrefix(n, "davriylig"):
			d.Period = v
		case strings.Contains(n, "zgartirilgan sana"):
			d.Modified = v
		}
	}
	for _, row := range doc[0].Data {
		code := strings.TrimSpace(fmt.Sprint(row["Code"]))
		if districtCode.MatchString(code) {
			d.Districts++
			continue
		}
		for key, v := range row {
			if !yearKey.MatchString(key) || v == nil {
				continue
			}
			text := strings.TrimSpace(fmt.Sprint(v))
			if blank(text) {
				continue
			}
			year, _ := strconv.Atoi(key)
			if code == nationalCode {
				if n, ok := quality.ParseNumber(text); ok {
					d.National[year] = n
				}
				continue
			}
			d.Rows = append(d.Rows, quality.Row{Region: code, Year: year, Value: text})
		}
	}
	if len(d.Rows) == 0 {
		return nil, errors.New("SIAT javobida viloyat kesimidagi yillik qiymat topilmadi")
	}
	var err error
	d.body, err = json.Marshal(map[string]any{"metadata": meta, "data": doc[0].Data})
	return d, err
}

// blank — statistik jadvallarda "ma'lumot yo'q" belgisi.
func blank(s string) bool {
	switch s {
	case "", "-", "–", "—", "…", "...", "x", "X":
		return true
	}
	return false
}
