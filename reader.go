// Package pdfreader extracts text objects and axis-aligned strokes from PDFs.
package pdfreader

import (
	"fmt"
	"math"
	"os"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	ref "github.com/klippa-app/go-pdfium/references"
	r "github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
)

// Row uses one-based pages and PDF user coordinates. FontSize is nil for lines.
type Row struct {
	Page     int      `json:"page"`
	Type     string   `json:"type"`
	Text     string   `json:"text"`
	MinX     float64  `json:"minX"`
	MaxX     float64  `json:"maxX"`
	MinY     float64  `json:"minY"`
	MaxY     float64  `json:"maxY"`
	FontSize *float32 `json:"fontSize,omitempty"`
}

var engine = sync.OnceValues(func() (pdfium.Pool, error) {
	return webassembly.Init(webassembly.Config{MaxIdle: 1, MaxTotal: 1})
})

// ReadFile reads a PDF from disk and returns its rows in page order, lines before text.
func ReadFile(path string) ([]Row, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Extract(data)
}

// Extract accepts a complete PDF in memory. Calls share one bounded worker.
func Extract(data []byte) ([]Row, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty PDF")
	}
	pool, err := engine()
	if err != nil {
		return nil, err
	}
	p, err := pool.GetInstance(60 * time.Second)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	doc, err := p.OpenDocument(&r.OpenDocument{File: &data})
	if err != nil {
		return nil, fmt.Errorf("open PDF: %w", err)
	}
	defer p.FPDF_CloseDocument(&r.FPDF_CloseDocument{Document: doc.Document})
	n, err := p.FPDF_GetPageCount(&r.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return nil, err
	}
	s := scanner{Pdfium: p, rows: []Row{}}
	for i := 0; i < n.PageCount; i++ {
		s.page = i + 1
		if err := s.scan(r.Page{ByIndex: &r.PageByIndex{Document: doc.Document, Index: i}}); err != nil {
			return nil, fmt.Errorf("page %d: %w", s.page, err)
		}
	}
	return s.rows, nil
}

type scanner struct {
	pdfium.Pdfium
	page        int
	textPage    ref.FPDF_TEXTPAGE
	rows        []Row
	pendingText []fragment // Buffer only this page's text while strokes go directly to rows.
}

func (s *scanner) scan(page r.Page) error {
	t, err := s.FPDFText_LoadPage(&r.FPDFText_LoadPage{Page: page})
	if err != nil {
		return err
	}
	s.textPage = t.TextPage
	defer s.FPDFText_ClosePage(&r.FPDFText_ClosePage{TextPage: t.TextPage})
	n, err := s.FPDFPage_CountObjects(&r.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return err
	}
	lineStart := len(s.rows)
	for i := 0; i < n.Count; i++ {
		o, err := s.FPDFPage_GetObject(&r.FPDFPage_GetObject{Page: page, Index: i})
		if err != nil {
			return err
		}
		if err = s.object(o.PageObject, identity, 0); err != nil {
			return fmt.Errorf("object %d: %w", i, err)
		}
	}
	s.rows = append(s.rows, groupText(s.pendingText, s.rows[lineStart:])...)
	clear(s.pendingText)
	s.pendingText = s.pendingText[:0]
	return nil
}

type point struct{ x, y float64 }
type transform func(float64, float64) point

func identity(x, y float64) point { return point{x, y} }

func (s *scanner) object(o ref.FPDF_PAGEOBJECT, parent transform, depth int) error {
	if depth > 64 {
		return fmt.Errorf("form nesting exceeds 64")
	}
	kind, err := s.FPDFPageObj_GetType(&r.FPDFPageObj_GetType{PageObject: o})
	if err != nil {
		return err
	}
	switch kind.Type {
	case enums.FPDF_PAGEOBJ_TEXT:
		return s.text(o, parent)
	case enums.FPDF_PAGEOBJ_PATH, enums.FPDF_PAGEOBJ_FORM:
	default:
		return nil
	}
	m, err := s.FPDFPageObj_GetMatrix(&r.FPDFPageObj_GetMatrix{PageObject: o})
	if err != nil {
		return err
	}
	a := m.Matrix
	apply := func(x, y float64) point {
		return parent(float64(a.A)*x+float64(a.C)*y+float64(a.E), float64(a.B)*x+float64(a.D)*y+float64(a.F))
	}
	if kind.Type == enums.FPDF_PAGEOBJ_PATH {
		return s.path(o, apply)
	}
	n, err := s.FPDFFormObj_CountObjects(&r.FPDFFormObj_CountObjects{PageObject: o})
	if err != nil {
		return err
	}
	for i := 0; i < n.Count; i++ {
		child, err := s.FPDFFormObj_GetObject(&r.FPDFFormObj_GetObject{PageObject: o, Index: uint64(i)})
		if err != nil {
			return err
		}
		if err = s.object(child.PageObject, apply, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (s *scanner) text(o ref.FPDF_PAGEOBJECT, parent transform) error {
	t, err := s.FPDFTextObj_GetText(&r.FPDFTextObj_GetText{PageObject: o, TextPage: s.textPage})
	if err != nil {
		return err
	}
	if t.Text == "" {
		return nil
	}
	f, err := s.FPDFTextObj_GetFontSize(&r.FPDFTextObj_GetFontSize{PageObject: o})
	if err != nil {
		return err
	}
	b, err := s.FPDFPageObj_GetBounds(&r.FPDFPageObj_GetBounds{PageObject: o})
	if err != nil {
		return err
	}
	// PDFium already applied the text object's matrix. Transform all four
	// corners to account for rotations and reflections in enclosing forms.
	row := Row{Page: s.page, Type: "text", Text: t.Text, FontSize: &f.FontSize, MinX: math.Inf(1), MinY: math.Inf(1), MaxX: math.Inf(-1), MaxY: math.Inf(-1)}
	for _, x := range []float32{b.Left, b.Right} {
		for _, y := range []float32{b.Bottom, b.Top} {
			p := parent(float64(x), float64(y))
			row.MinX = min(row.MinX, p.x)
			row.MaxX = max(row.MaxX, p.x)
			row.MinY = min(row.MinY, p.y)
			row.MaxY = max(row.MaxY, p.y)
		}
	}
	// The baseline is stable even for short glyphs such as punctuation.
	m, err := s.FPDFPageObj_GetMatrix(&r.FPDFPageObj_GetMatrix{PageObject: o})
	if err != nil {
		return err
	}
	a := m.Matrix
	origin := parent(float64(a.E), float64(a.F))
	unit := parent(float64(a.E)+float64(a.A), float64(a.F)+float64(a.B))
	em := (unit.x - origin.x) * float64(f.FontSize)
	if math.Abs(unit.y-origin.y) > 0.001 || em <= 0 {
		em = 0
	}
	s.pendingText = append(s.pendingText, fragment{row, origin, em})
	return nil
}

func (s *scanner) path(o ref.FPDF_PAGEOBJECT, apply transform) error {
	mode, err := s.FPDFPath_GetDrawMode(&r.FPDFPath_GetDrawMode{PageObject: o})
	if err != nil || (!mode.Stroke && mode.FillMode == 0) {
		return err
	}
	n, err := s.FPDFPath_CountSegments(&r.FPDFPath_CountSegments{PageObject: o})
	if err != nil {
		return err
	}
	var corners [4]point
	if !mode.Stroke && n.Count != 4 && n.Count != 5 {
		return nil
	}
	var start, prev point
	for i := 0; i < n.Count; i++ {
		seg, err := s.FPDFPath_GetPathSegment(&r.FPDFPath_GetPathSegment{PageObject: o, Index: i})
		if err != nil {
			return err
		}
		id := seg.PathSegment
		p, err := s.FPDFPathSegment_GetPoint(&r.FPDFPathSegment_GetPoint{PathSegment: id})
		if err != nil {
			return err
		}
		k, err := s.FPDFPathSegment_GetType(&r.FPDFPathSegment_GetType{PathSegment: id})
		if err != nil {
			return err
		}
		c, err := s.FPDFPathSegment_GetClose(&r.FPDFPathSegment_GetClose{PathSegment: id})
		if err != nil {
			return err
		}
		next := apply(float64(p.X), float64(p.Y))
		if !mode.Stroke {
			if (i == 0 && k.Type != enums.FPDF_SEGMENT_MOVETO) || (i > 0 && k.Type != enums.FPDF_SEGMENT_LINETO) {
				return nil
			}
			if i < 4 {
				corners[i] = next
			} else if next != corners[0] {
				return nil
			}
			continue
		}
		switch k.Type {
		case enums.FPDF_SEGMENT_MOVETO:
			start = next
		case enums.FPDF_SEGMENT_LINETO:
			s.line(prev, next)
		}
		prev = next
		if c.IsClose {
			s.line(prev, start)
			prev = start
		}
	}
	if !mode.Stroke {
		s.filledRule(corners)
	}
	return nil
}

// Some Japanese tables use narrow filled rectangles for borders.
// Require four axis-aligned sides and emit a single centerline.
func (s *scanner) filledRule(c [4]point) {
	a, b, d, e := c[0], c[1], c[2], c[3]
	if !(a.x == b.x && b.y == d.y && d.x == e.x && e.y == a.y || a.y == b.y && b.x == d.x && d.y == e.y && e.x == a.x) {
		return
	}
	w, h := math.Abs(a.x-d.x), math.Abs(a.y-d.y)
	if min(w, h) == 0 || min(w, h) > 2 || max(w, h) < 5*min(w, h) {
		return
	}
	if w < h {
		a.x = (a.x + d.x) / 2
		d.x = a.x
	} else {
		a.y = (a.y + d.y) / 2
		d.y = a.y
	}
	s.line(a, d)
}

func (s *scanner) line(a, b point) {
	// Allow small roundoff from PDF transformation matrices.
	const epsilon = 0.0001
	vertical := math.Abs(a.x-b.x) <= epsilon
	horizontal := math.Abs(a.y-b.y) <= epsilon
	if vertical == horizontal {
		return
	}
	if vertical {
		b.x = a.x
	} else {
		b.y = a.y
	}
	s.rows = append(s.rows, Row{Page: s.page, Type: "line", MinX: min(a.x, b.x), MaxX: max(a.x, b.x), MinY: min(a.y, b.y), MaxY: max(a.y, b.y)})
}
