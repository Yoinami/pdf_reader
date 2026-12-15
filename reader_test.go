package pdfreader

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSample(t *testing.T) {
	rows, err := ReadFile("testdata/sample.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 8 {
		t.Fatalf("expected 8 objects, got %+v", rows)
	}
	for i, row := range rows {
		page := 1
		if i >= 5 {
			page = 2
		}
		if row.Page != page || row.MinX > row.MaxX || row.MinY > row.MaxY {
			t.Fatalf("invalid geometry or page: %+v", row)
		}
		if i == 4 || i == 7 {
			if row.Type != "text" || row.FontSize == nil || *row.FontSize != float32(6+6*page) || row.MinX == row.MaxX || row.MinY == row.MaxY {
				t.Fatalf("bad text: %+v", row)
			}
		} else if row.Type != "line" || row.FontSize != nil || (row.MinX == row.MaxX) == (row.MinY == row.MaxY) {
			t.Fatalf("bad line: %+v", row)
		}
	}
	if rows[5] != (Row{Page: 2, Type: "line", MinX: 20, MaxX: 110, MinY: 40, MaxY: 40}) || rows[6].MaxY != 140 {
		t.Fatal("form transform", rows[5:])
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, rows); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(records) != 9 || records[0][0] != "page" || records[5][2] != `Hello, "Go"` || records[1][7] != "" {
		t.Fatal(records, err)
	}
	b, err := json.Marshal(rows[1])
	if err != nil || bytes.Contains(b, []byte("fontSize")) {
		t.Fatal(string(b), err)
	}
	if err := WriteTable(&buf, rows); err != nil || !bytes.Contains(buf.Bytes(), []byte("Page two")) {
		t.Fatal("table", err)
	}
}

func TestBadInput(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("bad PDF")} {
		if _, err := Extract(data); err == nil {
			t.Fatal("expected error")
		}
	}
}

func TestJapaneseDocument(t *testing.T) {
	if testing.Short() {
		t.Skip("full 177-page document")
	}
	const path = "testdata/r06_mitoosi_miyakonojyou-26.pdf"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("optional Japanese fixture unavailable")
	}
	rows, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 16 || rows[14].Type != "line" || rows[15].Type != "text" || rows[15].Page != 1 {
		t.Fatal("expected 15 filled table borders before the first page text")
	}
	var first strings.Builder
	var top float64
	var groupedDate, decimal bool
	page := 0
	seenText := false
	for _, row := range rows {
		if row.Page < page {
			t.Fatal("pages out of order")
		}
		if row.Page != page {
			page = row.Page
			seenText = false
		}
		if row.Type == "line" && seenText {
			t.Fatalf("line after text on page %d", page)
		}
		if row.Type == "text" {
			if seenText && row.MaxY > top {
				t.Fatalf("out of order text on page %d", page)
			}
			top = row.MaxY
			seenText = true
			if page == 1 && row.Text == "令和7年3月3日" {
				groupedDate = true
			}
			if page == 38 && row.Text == "13.49" {
				decimal = true
			}
			if !utf8.ValidString(row.Text) || strings.ContainsRune(row.Text, utf8.RuneError) {
				t.Fatalf("invalid Japanese text on page %d", page)
			}
			if page == 1 {
				first.WriteString(row.Text)
			}
		}
	}
	if !groupedDate || !decimal {
		t.Errorf("grouped date=%v decimal=%v", groupedDate, decimal)
	}
	if page != 177 {
		t.Fatalf("last page %d", page)
	}
	for _, want := range []string{"令和7年3月3日", "宮崎森林管理署都城支署長", "予定価格（税抜き）", "令和６年度"} {
		if !strings.Contains(first.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
}
