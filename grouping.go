package pdfreader

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/width"
)

// fragment retains the original drawing position until grouping is complete.
// em is the horizontal size in page units, or zero for unsupported directions.
type fragment struct {
	Row
	origin point
	em     float64
}

// groupText works on a single page. Keep each baseline anchored to its
// highest origin so small differences cannot chain across successive lines.
func groupText(parts []fragment, lines []Row) []Row {
	slices.SortStableFunc(parts, func(a, b fragment) int { return cmp.Compare(b.origin.y, a.origin.y) })
	var groups []Row
	for len(parts) > 0 {
		first := parts[0]
		n := 1
		for n < len(parts) && first.origin.y-parts[n].origin.y <= 0.15*min(first.em, parts[n].em) {
			n++
		}
		band := parts[:n]
		parts = parts[n:]
		slices.SortStableFunc(band, func(a, b fragment) int { return cmp.Compare(a.origin.x, b.origin.x) })
		for len(band) > 0 {
			row := band[0].Row
			var text strings.Builder
			text.WriteString(row.Text)
			j := 1
			for j < len(band) && canJoin(band[j-1], band[j], lines) {
				next := band[j]
				text.WriteString(next.Text)
				row.MinX = min(row.MinX, next.MinX)
				row.MaxX = max(row.MaxX, next.MaxX)
				row.MinY = min(row.MinY, next.MinY)
				row.MaxY = max(row.MaxY, next.MaxY)
				j++
			}
			row.Text = text.String()
			groups = append(groups, row)
			band = band[j:]
		}
	}
	// PDF Y increases upwards. Use the actual top of the combined bounds.
	slices.SortStableFunc(groups, func(a, b Row) int {
		if a.MaxY != b.MaxY {
			return cmp.Compare(b.MaxY, a.MaxY)
		}
		return cmp.Compare(a.MinX, b.MinX)
	})
	return groups
}

func canJoin(a, b fragment, lines []Row) bool {
	if a.em <= 0 || b.em <= 0 || *a.FontSize != *b.FontSize || math.Abs(a.em-b.em) > 0.05*a.em {
		return false
	}
	if b.origin.x <= a.origin.x || b.MinX < a.MaxX-0.25*a.em {
		return false
	}
	// Ink bounds underestimate the advance of narrow kana and punctuation.
	// For a single glyph, estimate its cell from its East Asian width.
	right := a.MaxX
	glyph := strings.TrimSpace(a.Text)
	if r, n := utf8.DecodeRuneInString(glyph); n > 0 && n == len(glyph) {
		advance := 0.5 * a.em
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			advance = a.em
		}
		right = max(right, a.origin.x+advance)
	}
	if b.origin.x-right > 0.6*a.em {
		return false
	}
	// Accounting tables sometimes draw a rule at the decimal point.
	// Only bridge it when the point immediately follows a digit.
	if strings.TrimSpace(b.Text) == "." && b.MinX-a.MaxX < 0.25*a.em {
		last, _ := utf8.DecodeLastRuneInString(a.Text)
		if last >= '0' && last <= '9' {
			return true
		}
	}
	for _, line := range lines {
		if line.MinX != line.MaxX || line.MinX <= (a.MinX+a.MaxX)/2 || line.MinX >= (b.MinX+b.MaxX)/2 {
			continue
		}
		mid := (a.MinY + a.MaxY) / 2
		if line.MinY <= mid && mid <= line.MaxY {
			return false
		}
	}
	return true
}
