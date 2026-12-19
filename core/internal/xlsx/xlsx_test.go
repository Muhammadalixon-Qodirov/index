package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestColumn(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 27: "AB", 701: "ZZ", 702: "AAA"} {
		if got := column(i); got != want {
			t.Errorf("column(%d) = %s, kutilgan %s", i, got, want)
		}
	}
}

func TestWriteProducesWellFormedPackage(t *testing.T) {
	var buf bytes.Buffer
	err := Write(&buf, Sheet{
		Name:    "HITHI: 2024/natija",
		Columns: []string{"Hudud", "Qiymat", "Faol"},
		Rows:    [][]any{{"Qoraqalpog'iston <R>", 42.56, true}, {"Toshkent & sh.", nil, false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"[Content_Types].xml": false, "xl/workbook.xml": false, "xl/worksheets/sheet1.xml": false}
	for _, f := range zr.File {
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		rc.Close()
		d := xml.NewDecoder(bytes.NewReader(body))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s: XML buzilgan: %v", f.Name, err)
			}
		}
		if _, ok := want[f.Name]; ok {
			want[f.Name] = true
		}
		if f.Name == "xl/worksheets/sheet1.xml" && !strings.Contains(string(body), "Qoraqalpog&#39;iston &lt;R&gt;") {
			t.Errorf("matn ekranlanmagan: %s", body)
		}
		if f.Name == "xl/workbook.xml" && strings.ContainsAny(strings.Split(string(body), "name=\"")[1][:20], ":/") {
			t.Errorf("varaq nomi tozalanmagan: %s", body)
		}
	}
	for name, ok := range want {
		if !ok {
			t.Errorf("%s yo'q", name)
		}
	}
}
