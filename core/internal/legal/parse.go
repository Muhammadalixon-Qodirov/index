// Package legal normativ-huquqiy hujjatlar moduli: lex.uz dan hujjat olish, topshiriqlarni
// ajratish, mas'ullarga yetkazish va «tanishdim» nazorati.
//
// Topshiriqlar til modelisiz, hujjat tuzilishiga asoslangan qoidalar bilan ajratiladi. Shuning uchun
// natija takrorlanadi va har bir topshiriq hujjatdagi aniq bandga bog'lanadi. Operator ajratilgan
// topshiriqlarni tekshirmaguncha hech kimga xabar ketmaydi.
package legal

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Kind — kuzatiladigan hujjat turlari (TT: qonun, Prezident farmon va qarori, hukumat qarori).
type Kind string

const (
	Law        Kind = "law"
	Decree     Kind = "decree"
	Resolution Kind = "resolution"
	Government Kind = "government"
)

// Paragraph — hujjatning bitta abzasi. LexID asl hujjatdagi shu joyga havola beradi.
type Paragraph struct {
	LexID   int64  `json:"id"`
	Heading bool   `json:"heading,omitempty"`
	Text    string `json:"text"`
}

// Document — lex.uz dan o'qilgan hujjat.
type Document struct {
	LexID      int64       `json:"lex_id"`
	Kind       Kind        `json:"kind"`
	Number     string      `json:"number"`
	Title      string      `json:"title"`
	Adopted    string      `json:"adopted"`
	Effective  string      `json:"effective,omitempty"`
	Paragraphs []Paragraph `json:"paragraphs"`
}

// ErrUnsupported — kuzatilmaydigan hujjat turi (idoraviy buyruq, Senat qarori va boshqalar).
var ErrUnsupported = errors.New("bu turdagi hujjat kuzatilmaydi")

// Hash — matn xeshi. Manbada matn o'zgarsa, oldingi «tanishdim» belgisi kuchini yo'qotadi.
func (d *Document) Hash() string {
	h := sha256.New()
	for _, p := range d.Paragraphs {
		fmt.Fprintf(h, "%d:%s|", len(p.Text), p.Text)
	}
	return hex.EncodeToString(h.Sum(nil))
}

var (
	elemRe   = regexp.MustCompile(`<div class="([A-Z][A-Z0-9_]+) lx_(elem|no_select)"`)
	bodyRe   = regexp.MustCompile(`<div name="(-?\d+)" id="-?\d+">`)
	divRe    = regexp.MustCompile(`</?div\b`)
	tagRe    = regexp.MustCompile(`<[^>]*>`)
	spaceRe  = regexp.MustCompile(`\s+`)
	labelRe  = regexp.MustCompile(`docHeader__item-label"[^>]*>([^<]+)<`)
	titleRe  = regexp.MustCompile(`(?s)<title>(.*?)</title>`)
	headRe   = regexp.MustCompile(`^(.*?),?\s*(\d{2}\.\d{2}\.\d{4}) yildagi (\S+?)-son$`)
	effectRe = regexp.MustCompile(`(?s)Kuchga kirish sanasi.{0,400}?(\d{2}\.\d{2}\.\d{4})`)
	apos     = strings.NewReplacer("ʻ", "'", "ʼ", "'", "‘", "'", "’", "'", "`", "'")
)

// clean belgilarni bir xillashtiradi: o'zbekcha tutuq belgilari ' ga keltiriladi.
func clean(s string) string {
	return strings.TrimSpace(spaceRe.ReplaceAllString(apos.Replace(html.UnescapeString(s)), " "))
}

func plain(s string) string { return clean(tagRe.ReplaceAllString(s, " ")) }

// kindOf hujjat turini rekvizitdagi nomidan aniqlaydi.
func kindOf(head string) (Kind, error) {
	h := strings.ToLower(head)
	switch {
	case strings.Contains(h, "senat"), strings.Contains(h, "huzuridagi"):
		return "", ErrUnsupported
	case strings.Contains(h, "prezidentining farmoni"):
		return Decree, nil
	case strings.Contains(h, "prezidentining qarori"):
		return Resolution, nil
	case strings.Contains(h, "vazirlar mahkamasining qarori"):
		return Government, nil
	case strings.HasPrefix(h, "o'zbekiston respublikasining qonuni"):
		return Law, nil
	}
	return "", ErrUnsupported
}

func isoDate(s string) (string, error) {
	t, err := time.Parse("02.01.2006", s)
	if err != nil {
		return "", err
	}
	return t.Format(time.DateOnly), nil
}

// ParseDocument lex.uz sahifasini o'qiydi. Yangi hujjat avval PDF ko'rinishida chiqadi: bunda
// rekvizitlar bor, Paragraphs esa bo'sh bo'ladi va matn keyingi tekshiruvda olinadi.
// Ilovalar saqlanmaydi: ular jadval va nizomlardan iborat, asl manbada qoladi.
func ParseDocument(lexID int64, page string) (*Document, error) {
	m := labelRe.FindStringSubmatch(page)
	if m == nil {
		return nil, errors.New("hujjat rekvizitlari topilmadi")
	}
	h := headRe.FindStringSubmatch(clean(m[1]))
	if h == nil {
		return nil, fmt.Errorf("hujjat rekvizitlari tushunarsiz: %q", clean(m[1]))
	}
	kind, err := kindOf(h[1])
	if err != nil {
		return nil, err
	}
	d := &Document{LexID: lexID, Kind: kind, Number: h[3]}
	if d.Adopted, err = isoDate(h[2]); err != nil {
		return nil, err
	}
	if e := effectRe.FindStringSubmatch(page); e != nil {
		d.Effective, _ = isoDate(e[1])
	}
	if t := titleRe.FindStringSubmatch(page); t != nil {
		// «PQ-220-сон 11.06.2026. Nomi»
		full := clean(t[1])
		if _, rest, ok := strings.Cut(full, h[2]); ok {
			full = rest
		}
		d.Title = strings.Trim(full, " .")
	}
	marks := elemRe.FindAllStringSubmatchIndex(page, -1)
	for i, at := range marks {
		class, role := page[at[2]:at[3]], page[at[4]:at[5]]
		if class == "SIGNATURE" || strings.HasPrefix(class, "APPL_BANNER") {
			break
		}
		if role != "elem" {
			continue
		}
		end := len(page)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		id, text := paragraphBody(page[at[0]:end])
		if text == "" {
			continue
		}
		switch {
		case class == "ACT_TITLE":
			d.Title = text
		case class == "ACT_TEXT":
			d.Paragraphs = append(d.Paragraphs, Paragraph{LexID: id, Text: text})
		case strings.HasPrefix(class, "TEXT_HEADER"):
			d.Paragraphs = append(d.Paragraphs, Paragraph{LexID: id, Heading: true, Text: text})
		}
	}
	if d.Title == "" {
		return nil, errors.New("hujjat nomi topilmadi")
	}
	return d, nil
}

// paragraphBody abzasning o'z matnini ajratadi (yonidagi tugma va izohlarsiz).
func paragraphBody(chunk string) (int64, string) {
	m := bodyRe.FindStringSubmatchIndex(chunk)
	if m == nil {
		return 0, ""
	}
	id, _ := strconv.ParseInt(chunk[m[2]:m[3]], 10, 64)
	body := chunk[m[1]:]
	depth := 1
	for _, at := range divRe.FindAllStringIndex(body, -1) {
		if body[at[0]+1] == '/' {
			depth--
		} else {
			depth++
		}
		if depth == 0 {
			body = body[:at[0]]
			break
		}
	}
	return id, plain(body)
}

// Announcement — RSS lentasidagi yangi hujjat.
type Announcement struct {
	LexID     int64
	Kind      Kind
	Number    string
	Title     string
	Adopted   string
	Effective string
}

var (
	itemRe    = regexp.MustCompile(`(?s)<item>(.*?)</item>`)
	rssLinkRe = regexp.MustCompile(`<link>[^<]*/docs/(-?\d+)</link>`)
	rssNameRe = regexp.MustCompile(`(?s)<title>(.*?)</title>`)
	rssDescRe = regexp.MustCompile(`(?s)<description><!\[CDATA\[(.*?)\]\]></description>`)
	rssMetaRe = regexp.MustCompile(`^(.*?)\s*№\s*(.+?)\.\s*Qabul qilingan sana (\d{2}\.\d{2}\.\d{4})(?:\.\s*Kuchga kirish sanasi (\d{2}\.\d{2}\.\d{4}))?`)
)

// ParseFeed RSS lentasidan kuzatiladigan turdagi hujjatlarni ajratadi.
func ParseFeed(body string) ([]Announcement, error) {
	items := itemRe.FindAllStringSubmatch(body, -1)
	if len(items) == 0 {
		return nil, errors.New("RSS lentasida hujjat yo'q")
	}
	var out []Announcement
	for _, it := range items {
		link, name, desc := rssLinkRe.FindStringSubmatch(it[1]), rssNameRe.FindStringSubmatch(it[1]), rssDescRe.FindStringSubmatch(it[1])
		if link == nil || name == nil || desc == nil {
			continue
		}
		m := rssMetaRe.FindStringSubmatch(clean(desc[1]))
		if m == nil {
			continue
		}
		kind, err := kindOf(m[1])
		if err != nil {
			continue
		}
		a := Announcement{Kind: kind, Number: m[2], Title: clean(name[1])}
		if a.LexID, err = strconv.ParseInt(link[1], 10, 64); err != nil {
			continue
		}
		if a.Adopted, err = isoDate(m[3]); err != nil {
			continue
		}
		if m[4] != "" {
			a.Effective, _ = isoDate(m[4])
		}
		out = append(out, a)
	}
	return out, nil
}
