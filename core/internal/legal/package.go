package legal

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// PackageExecutor — data/legal/executors.csv qatori.
type PackageExecutor struct {
	Code, Kind, NameUz, NameRu, NameEn string
	Aliases                            []string
}

func table(path string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s bo'sh", path)
	}
	var out []map[string]string
	for _, r := range rows[1:] {
		m := make(map[string]string, len(r))
		for i, h := range rows[0] {
			m[h] = r[i]
		}
		out = append(out, m)
	}
	return out, nil
}

func splitBar(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "|")
}

// ReadExecutors ijrochilar reyestrini o'qiydi.
func ReadExecutors(dir string) ([]PackageExecutor, error) {
	rows, err := table(filepath.Join(dir, "legal", "executors.csv"))
	if err != nil {
		return nil, err
	}
	out := make([]PackageExecutor, len(rows))
	for i, r := range rows {
		out[i] = PackageExecutor{r["code"], r["kind"], r["name_uz"], r["name_ru"], r["name_en"], splitBar(r["aliases"])}
	}
	return out, nil
}

// ReadKeywords yo'nalishlarning kalit so'zlarini o'qiydi.
func ReadKeywords(dir string) ([]RegistryDirection, error) {
	rows, err := table(filepath.Join(dir, "legal", "direction_keywords.csv"))
	if err != nil {
		return nil, err
	}
	out := make([]RegistryDirection, len(rows))
	for i, r := range rows {
		out[i] = RegistryDirection{r["direction"], splitBar(r["keywords"])}
	}
	return out, nil
}

// ReadRegistry ajratgich ma'lumotnomalarini to'liq paketdan yig'adi (bazasiz ishlash uchun).
func ReadRegistry(dir string) (Registry, error) {
	var r Registry
	execs, err := ReadExecutors(dir)
	if err != nil {
		return r, err
	}
	for _, e := range execs {
		r.Executors = append(r.Executors, RegistryExecutor{e.Code, e.NameUz, e.Aliases})
	}
	if r.Directions, err = ReadKeywords(dir); err != nil {
		return r, err
	}
	for _, t := range []struct {
		file, id string
		dst      *[]RegistryRegion
	}{{"regions.csv", "soato", &r.Regions}, {"districts.csv", "region", &r.Districts}} {
		rows, err := table(filepath.Join(dir, t.file))
		if err != nil {
			return r, err
		}
		for _, row := range rows {
			n, err := strconv.Atoi(row[t.id])
			if err != nil {
				return r, fmt.Errorf("%s: %w", t.file, err)
			}
			*t.dst = append(*t.dst, RegistryRegion{n, row["name_uz"]})
		}
	}
	return r, nil
}

// ReadDocuments boshlang'ich paketdagi hujjatlarni o'qiydi.
func ReadDocuments(dir string) ([]*Document, error) {
	files, err := filepath.Glob(filepath.Join(dir, "legal", "documents", "*.json"))
	if err != nil {
		return nil, err
	}
	out := make([]*Document, 0, len(files))
	for _, f := range files {
		d, err := ReadDocument(f)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func ReadDocument(path string) (*Document, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d := &Document{}
	if err := json.Unmarshal(raw, d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return d, nil
}
