package pdfreader

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"
)

var columns = []string{"page", "type", "text", "minX", "maxX", "minY", "maxY", "fontSize"}

func (r Row) fields(precision int) []string {
	f := func(n float64) string { return strconv.FormatFloat(n, 'f', precision, 64) }
	size := ""
	if r.FontSize != nil {
		size = strconv.FormatFloat(float64(*r.FontSize), 'f', -1, 32)
	}
	return []string{strconv.Itoa(r.Page), r.Type, r.Text, f(r.MinX), f(r.MaxX), f(r.MinY), f(r.MaxY), size}
}

// WriteCSV writes a UTF-8 CSV with a header and empty font sizes for lines.
func WriteCSV(w io.Writer, rows []Row) error {
	c := csv.NewWriter(w)
	if err := c.Write(columns); err != nil {
		return err
	}
	for _, row := range rows {
		if err := c.Write(row.fields(-1)); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

// WriteTable displays rows with quoted text to escape terminal controls.
func WriteTable(w io.Writer, rows []Row) error {
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	write := func(fields []string) error {
		for i, v := range fields {
			sep := "\t"
			if i == len(fields)-1 {
				sep = "\n"
			}
			if _, err := fmt.Fprint(t, v, sep); err != nil {
				return err
			}
		}
		return nil
	}
	if err := write(columns); err != nil {
		return err
	}
	for _, row := range rows {
		fields := row.fields(3)
		if row.Type == "text" {
			fields[2] = strconv.Quote(row.Text)
		}
		if err := write(fields); err != nil {
			return err
		}
	}
	return t.Flush()
}
